package attachment

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/pkg/idgen"
)

// docTables 是允许挂附件的单据类型 → 表名。表名只来自这张白名单，请求无法决定 SQL 里的标识符。
var docTables = map[string]string{
	"sales":           "biz_sales",
	"purchase":        "biz_purchase",
	"stock":           "biz_stock_doc",
	"bill":            "biz_bill",
	"payment":         "biz_payment",
	"settle":          "biz_settle",
	"sales_return":    "biz_sales_return",
	"purchase_return": "biz_purchase_return",
	"stocktake":       "biz_stocktake",
}

const maxFileSize = 200 << 20 // 与框架文件模块的上限同量级，挡掉明显异常的 size。

type Service struct{ db *gorm.DB }

func NewService(db *gorm.DB) *Service { return &Service{db: db} }

type ListQuery struct {
	DocType string
	DocID   idgen.ID
}

type Form struct {
	DocType string   `json:"docType"`
	DocID   idgen.ID `json:"docId"`
	FileID  string   `json:"fileId"`
	Name    string   `json:"name"`
	URL     string   `json:"url"`
	Size    int64    `json:"size"`
	Mime    string   `json:"mime"`
}

// List 返回一张单据的附件（新的在前）。数据范围按建单时快照的 owner_id/dept_id 裁剪。
func (s *Service) List(ctx context.Context, q ListQuery, sc *datascope.Scope) ([]View, error) {
	docType, err := normalizeDocType(q.DocType)
	if err != nil {
		return nil, err
	}
	if q.DocID == 0 {
		return nil, response.BadRequest("attachment.docRequired")
	}
	var rows []DocAttachment
	tx := s.db.WithContext(ctx).Where("doc_type = ? AND doc_id = ?", docType, int64(q.DocID))
	tx = scopedAttachments(tx, sc)
	if err := tx.Order("created_at DESC, id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]View, 0, len(rows))
	for _, r := range rows {
		out = append(out, viewOf(r))
	}
	return out, nil
}

// Create 挂一个已上传的文件。重复提交同一文件返回已有记录（幂等），避免双击产生重复行。
func (s *Service) Create(ctx context.Context, uploader idgen.ID, sc *datascope.Scope, f Form) (*View, error) {
	docType, err := normalizeDocType(f.DocType)
	if err != nil {
		return nil, err
	}
	if f.DocID == 0 {
		return nil, response.BadRequest("attachment.docRequired")
	}
	fileID := strings.TrimSpace(f.FileID)
	name := strings.TrimSpace(f.Name)
	fileURL := strings.TrimSpace(f.URL)
	mime := strings.TrimSpace(f.Mime)
	if fileID == "" || name == "" || fileURL == "" {
		return nil, response.BadRequest("attachment.fileRequired")
	}
	if len(fileID) > 64 || len(name) > 255 || len(fileURL) > 512 || len(mime) > 128 {
		return nil, response.BadRequest("attachment.fieldTooLong")
	}
	if f.Size < 0 || f.Size > maxFileSize {
		return nil, response.BadRequest("attachment.sizeInvalid")
	}
	if !safeFileURL(fileURL) {
		return nil, response.BadRequest("attachment.urlInvalid")
	}
	owner, dept, err := s.docOwner(ctx, docType, f.DocID, sc)
	if err != nil {
		return nil, err
	}

	var existing DocAttachment
	err = s.db.WithContext(ctx).Where("doc_type = ? AND doc_id = ? AND file_id = ?", docType, int64(f.DocID), fileID).Take(&existing).Error
	if err == nil {
		v := viewOf(existing)
		return &v, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	row := DocAttachment{
		DocType: docType, DocID: f.DocID, FileID: fileID, FileName: name, FileURL: fileURL,
		FileSize: f.Size, MimeType: mime, OwnerID: owner, DeptID: dept, UploaderID: uploader,
	}
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		// 并发双击可能同时走到这里：唯一性由服务层查询 + 事务外的重复读兜底。
		if e2 := s.db.WithContext(ctx).Where("doc_type = ? AND doc_id = ? AND file_id = ?", docType, int64(f.DocID), fileID).Take(&existing).Error; e2 == nil {
			v := viewOf(existing)
			return &v, nil
		}
		return nil, err
	}
	v := viewOf(row)
	return &v, nil
}

// Delete 软删除一条附件；范围外与不存在同样 403，避免枚举。
func (s *Service) Delete(ctx context.Context, id idgen.ID, sc *datascope.Scope) error {
	if id == 0 {
		return response.BadRequest("error.bad_request")
	}
	var row DocAttachment
	tx := scopedAttachments(s.db.WithContext(ctx).Where("id = ?", int64(id)), sc)
	if err := tx.Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return datascope.Forbidden("附件", 1)
		}
		return err
	}
	return s.db.WithContext(ctx).Delete(&DocAttachment{}, int64(id)).Error
}

// docOwner 读取单据的归属快照，并把数据范围条件套在单据表上（不可见 = 403）。
func (s *Service) docOwner(ctx context.Context, docType string, docID idgen.ID, sc *datascope.Scope) (idgen.ID, idgen.ID, error) {
	table := docTables[docType]
	tid, _ := tenant.From(ctx)
	var row struct {
		OwnerID idgen.ID `gorm:"column:owner_id"`
		DeptID  idgen.ID `gorm:"column:dept_id"`
	}
	q := s.db.WithContext(ctx).Table(table).Select("owner_id, dept_id").Where("id = ? AND deleted_at IS NULL", int64(docID))
	if tid != 0 {
		q = q.Where("tenant_id = ?", int64(tid))
	}
	q = scopedAttachments(q, sc)
	if err := q.Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, 0, datascope.Forbidden("单据", 1)
		}
		return 0, 0, err
	}
	return row.OwnerID, row.DeptID, nil
}

func normalizeDocType(v string) (string, error) {
	t := strings.ToLower(strings.TrimSpace(v))
	if _, ok := docTables[t]; !ok {
		return "", response.BadRequest("attachment.docTypeInvalid")
	}
	return t, nil
}

// safeFileURL 只放行站内绝对路径与 http(s) 外链；javascript:/data: 之类一律拒绝。
func safeFileURL(v string) bool {
	if strings.HasPrefix(v, "/") && !strings.HasPrefix(v, "//") {
		return true
	}
	u, err := url.Parse(v)
	if err != nil || u.Host == "" {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

func scopedAttachments(tx *gorm.DB, sc *datascope.Scope) *gorm.DB {
	if sc == nil || !sc.Limited() {
		return tx
	}
	if len(sc.Depts) == 0 {
		return tx.Where("owner_id = ?", int64(sc.UserID))
	}
	return tx.Where("(owner_id = ? OR dept_id IN ? OR owner_id IN (SELECT id FROM sys_user WHERE dept_id IN ?))",
		int64(sc.UserID), sc.Depts, sc.Depts)
}

func viewOf(r DocAttachment) View {
	return View{
		ID: r.ID, DocType: r.DocType, DocID: r.DocID, FileID: r.FileID,
		Name: r.FileName, URL: r.FileURL, Size: r.FileSize, MimeType: r.MimeType,
		UploaderID: r.UploaderID, CreatedAt: r.CreatedAt,
	}
}
