package docprint

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/config"
	"nextorder--git/core/database"
	"nextorder--git/core/response"
	"nextorder--git/core/storage"
	"nextorder--git/core/tenant"
	"nextorder--git/pkg/idgen"
)

// 打印产物走框架的存储抽象（core/storage：local 或 s3），不自己往磁盘上写文件。
// 同时登记一行 sys_file，产物就出现在「文件管理」里、也归框架的保留/清理策略管。
//
// 为什么不 import modules/file 调它的 Service：
// NewService 需要一个未导出的 store 类型，业务侧构造不出来；
// 而为了插一行记录去复制一份它的存储初始化逻辑更糟。这里照 core/seed 与 bizdict 的先例，
// 只声明一张 sys_file 的本地行映射（读框架表，不改它的结构）。
type fileRow struct {
	database.TenantModel
	GroupID     idgen.ID `gorm:"column:group_id"`
	Name        string   `gorm:"column:name;size:255"`
	StoragePath string   `gorm:"column:storage_path;size:500"`
	URL         string   `gorm:"column:url"`
	PosterURL   string   `gorm:"column:poster_url"`
	MimeType    string   `gorm:"column:mime_type;size:150"`
	Category    string   `gorm:"column:category;size:20"`
	Size        int64    `gorm:"column:size"`
	Hash        string   `gorm:"column:hash;size:64"`
	Visibility  string   `gorm:"column:visibility;size:10"`
	Token       string   `gorm:"column:token;size:32"`
	Uploader    string   `gorm:"column:uploader;size:100"`
}

func (fileRow) TableName() string { return "sys_file" }

// Artifacts 存放并取回 PDF。
type Artifacts struct {
	db    *gorm.DB
	blobs storage.Storage
	now   func() time.Time
}

// NewArtifacts 按 storage.* 配置建存储。本地驱动的根目录与文件模块一致（<data>/uploads/files），
// 这样框架文件模块的预览/下载能直接读到打印产物，不必两套目录。
func NewArtifacts(cfg *config.Config, db *gorm.DB) (*Artifacts, error) {
	base := filepath.Join(cfg.DataDir, "uploads", "files")
	blobs, err := storage.New(cfg.Storage, base)
	if err != nil {
		return nil, fmt.Errorf("docprint: 初始化打印产物存储失败: %w", err)
	}
	return &Artifacts{db: db, blobs: blobs, now: time.Now}, nil
}

// PutPDF 存一份 PDF 并登记 sys_file，返回文件记录 ID。
func (a *Artifacts) PutPDF(ctx context.Context, name string, body []byte, uploader string) (idgen.ID, error) {
	if len(body) < 5 || string(body[:5]) != "%PDF-" {
		return 0, errors.New("docprint: 渲染结果不是 PDF，已拒绝入库")
	}
	tid, ok := tenant.From(ctx)
	if !ok {
		return 0, errors.New("docprint: 上下文缺少租户，无法登记打印产物")
	}
	f := fileRow{
		Name:       cleanFileName(name),
		MimeType:   "application/pdf",
		Category:   "doc",
		Size:       int64(len(body)),
		Hash:       fmt.Sprintf("%x", sha256.Sum256(body)),
		Visibility: "private",
		Token:      randomToken(),
		Uploader:   uploader,
	}
	// 先落对象再登记行：键里要用到行 ID，所以第一步只生成 ID（框架的雪花，和文件模块同规则）
	id, err := idgen.Next()
	if err != nil {
		return 0, fmt.Errorf("docprint: 生成文件 ID 失败: %w", err)
	}
	f.ID = id
	f.TenantID = tid
	f.StoragePath = storage.ObjectKey(tid.String(), id.String(), ".pdf", a.now())

	if err := a.blobs.Put(ctx, f.StoragePath, bytes.NewReader(body), int64(len(body)), storage.PutOptions{
		ContentType:        "application/pdf",
		ContentDisposition: mime.FormatMediaType("inline", map[string]string{"filename": f.Name}),
		SHA256:             f.Hash,
	}); err != nil {
		return 0, fmt.Errorf("docprint: 写入 PDF 失败: %w", err)
	}
	if err := a.db.WithContext(ctx).Create(&f).Error; err != nil {
		_ = a.blobs.Delete(ctx, f.StoragePath) // 行没记上就别在存储里留孤儿文件
		return 0, fmt.Errorf("docprint: 登记文件记录失败: %w", err)
	}
	return f.ID, nil
}

// Open 按 sys_file 记录取回内容。本地驱动走 Opener（保留 Range 语义），其余驱动代理读取。
func (a *Artifacts) Open(ctx context.Context, fileID idgen.ID) (io.ReadCloser, string, int64, error) {
	var f fileRow
	err := a.db.WithContext(ctx).First(&f, "id = ?", int64(fileID)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, "", 0, response.NotFound("error.not_found").WithMsg("打印产物不存在")
	}
	if err != nil {
		return nil, "", 0, err
	}
	if op, ok := a.blobs.(storage.Opener); ok {
		rc, info, err := op.Open(ctx, f.StoragePath)
		if err != nil {
			return nil, "", 0, fmt.Errorf("docprint: 读取打印产物失败: %w", err)
		}
		return rc, f.Name, info.Size, nil
	}
	obj, err := a.blobs.Get(ctx, f.StoragePath, nil)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return nil, "", 0, response.NotFound("error.not_found").WithMsg("打印产物已从存储中丢失")
		}
		return nil, "", 0, fmt.Errorf("docprint: 读取打印产物失败: %w", err)
	}
	return obj.Body, f.Name, obj.Info.Size, nil
}

// WriteTo 把产物直接写给响应流（同步渲染时复用同一份字节）。
func (a *Artifacts) WriteTo(ctx context.Context, w io.Writer, body []byte, name string) error {
	_, err := w.Write(body)
	return err
}

// cleanFileName 只影响展示名与下载文件名，对象键由租户 + 雪花 ID 生成（storage.ObjectKey），
// 用户给的文件名永远不参与路径拼接，所以这里重点是剥掉目录部分、别让 "../x" 之类的东西进库。
func cleanFileName(n string) string {
	n = strings.TrimSpace(filepath.Base(filepath.FromSlash(n)))
	if n == "" || n == "." || n == string(filepath.Separator) {
		return "print.pdf"
	}
	if !strings.HasSuffix(strings.ToLower(n), ".pdf") {
		n += ".pdf"
	}
	r := []rune(n)
	if len(r) > 200 {
		n = string(r[len(r)-200:])
	}
	return n
}

func randomToken() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
