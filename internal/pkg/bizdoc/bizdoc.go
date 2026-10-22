// Package bizdoc 生成业务单号（如 SO20261019-0007）。
//
// 为什么不能只用框架的雪花 ID：雪花保证的是主键全局唯一，不是人能读的单号。
// 仓库和销售要的是「按日分段、可预期、不重号」的编号，框架没有这种工具
// （core/database 只有 pkg/idgen），所以自建 biz_doc_seq。
//
// 取号为什么是「原子 upsert + 同事务读回」而不是「读 seq → CAS 写回」：
// 后者在并发下会退化。真库测试实测：30 个请求同时读到同一个 seq，全部拿 WHERE seq=? 去抢，
// 只有一个成功，其余每轮都要重读再抢，16 次重试全部烧光。
// 改成一条 INSERT ... ON DUPLICATE KEY UPDATE / ON CONFLICT DO UPDATE 先把行锁拿到手，
// 再在同一个事务里读回自己的值：语句条数固定，与并发数无关。
package bizdoc

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// seqRow 是 biz_doc_seq 的本地映射。
// 故意不嵌 database.TenantModel：取号也发生在异步任务里，而任务上下文不保证带租户，
// 用基座反而会被「缺租户直接报错」拦住。租户条件在这里显式写死。
type seqRow struct {
	ID       int64  `gorm:"column:id"`
	TenantID int64  `gorm:"column:tenant_id"`
	DocType  string `gorm:"column:doc_type"`
	Day      string `gorm:"column:day"`
	Seq      int64  `gorm:"column:seq"`
}

func (seqRow) TableName() string { return "biz_doc_seq" }

// Prefix 把单据类型映射成人能读的字母段。取值与字典 biz_doc_prefix 一一对应，
// 由 bizdoc_test 里的 TestPrefixCoversEveryDocType 盯住两边不许分叉。
var Prefix = map[string]string{
	"sales_order":     "SO",
	"quotation":       "QT",
	"sales_return":    "SR",
	"purchase_order":  "PO",
	"purchase_return": "PR",
	"purchase_in":     "IN",
	"sales_out":       "OUT",
	"transfer":        "TR",
	"other_in":        "OI",
	"other_out":       "OO",
	"loss":            "LS",
	"gain":            "GN",
	"opening":         "OP",
	"stocktake":       "ST",
	"bill":            "BL",
	"payment":         "PM",
	"expense":         "EX",
	"assembly":        "AS",
	"disassembly":     "DS",
	"cost_adjust":     "CA",
	"invoice":         "IV",
	"voucher":         "PZ",
}

// Sequencer 按 (租户, 单据类型, 自然日) 出号。
type Sequencer struct{ db *gorm.DB }

func New(db *gorm.DB) *Sequencer { return &Sequencer{db: db} }

// validate 前置校验：类型不认识或日期为空时立刻返回，不要去开事务——
// 参数错误先碰数据库，既浪费一次连接，也会让调用方拿到一个跟真实原因无关的错。
func validate(docType string, docDate time.Time) error {
	if _, ok := Prefix[docType]; !ok {
		return response.BadRequest("error.bad_request").WithMsg("未知的单据类型：" + docType)
	}
	if docDate.IsZero() {
		return response.BadRequest("error.bad_request").WithMsg("单据日期不能为空")
	}
	return nil
}

// Next 自行开一个事务取号。
//
// 号段消耗与单据落库不在同一个事务里：调用方拿到号之后如果插单失败，这个号就跳过去了。
// 要求当期单据号不留空洞的场景用 NextInTx，把取号和插单并成一个事务。
func (s *Sequencer) Next(ctx context.Context, tenantID int64, docType string, docDate time.Time) (string, error) {
	if err := validate(docType, docDate); err != nil {
		return "", err
	}
	var code string
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var e error
		code, e = s.nextInTx(tx, ctx, tenantID, docType, docDate)
		return e
	})
	if err != nil {
		return "", err
	}
	return code, nil
}

// NextInTx 在调用方给定的事务句柄上取号。取号与插单同事务时，插单失败会连号一起回滚，
// 号段不会出现空洞。
//
// 必须传事务句柄：连接池里换一条连接就拿不到刚才那把行锁，读回的值可能是别人加过的。
func (s *Sequencer) NextInTx(tx *gorm.DB, ctx context.Context, tenantID int64, docType string, docDate time.Time) (string, error) {
	return s.nextInTx(tx, ctx, tenantID, docType, docDate)
}

func (s *Sequencer) nextInTx(tx *gorm.DB, ctx context.Context, tenantID int64, docType string, docDate time.Time) (string, error) {
	prefix, ok := Prefix[docType]
	if !ok {
		return "", response.BadRequest("error.bad_request").WithMsg("未知的单据类型：" + docType)
	}
	if docDate.IsZero() {
		return "", response.BadRequest("error.bad_request").WithMsg("单据日期不能为空")
	}
	day := docDate.Format("20060102")

	// 「没有就建、有就 +1」用一条语句完成，两个引擎分开写：
	// MySQL/MariaDB 用 ON DUPLICATE KEY UPDATE，PostgreSQL 用 ON CONFLICT DO UPDATE，
	// 两者都打在唯一键 (tenant_id, doc_type, day) 上。
	// created_at/updated_at 必须显式给：这两列 NOT NULL 且没有默认值，
	// 走 GORM 模型会自动填，走手写 Exec 就得自己带上（真库测试实测：漏了 MySQL 报 1364、PG 报 23502）。
	var upsert string
	switch tx.Dialector.Name() {
	case "postgres":
		upsert = `INSERT INTO biz_doc_seq (id, tenant_id, doc_type, day, seq, created_at, updated_at)
			VALUES (?,?,?,?,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)
			ON CONFLICT (tenant_id, doc_type, day)
			DO UPDATE SET seq = biz_doc_seq.seq + 1, updated_at = CURRENT_TIMESTAMP`
	default:
		upsert = `INSERT INTO biz_doc_seq (id, tenant_id, doc_type, day, seq, created_at, updated_at)
			VALUES (?,?,?,?,1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)
			ON DUPLICATE KEY UPDATE seq = seq + 1, updated_at = CURRENT_TIMESTAMP`
	}
	// 新建行时主键要有值：走框架同一个发号器，不自己造第二套 ID 规则。
	newID, err := idgen.Next()
	if err != nil {
		return "", fmt.Errorf("bizdoc: 取主键失败: %w", err)
	}
	if err := tx.WithContext(ctx).Exec(upsert, int64(newID), tenantID, docType, day).Error; err != nil {
		return "", fmt.Errorf("bizdoc: 取号失败: %w", err)
	}

	var seq int64
	err = tx.WithContext(ctx).Table("biz_doc_seq").
		Select("seq").
		Where("tenant_id = ? AND doc_type = ? AND day = ?", tenantID, docType, day).
		Scan(&seq).Error
	if err != nil {
		return "", fmt.Errorf("bizdoc: 读回号段失败: %w", err)
	}
	if seq <= 0 {
		return "", fmt.Errorf("bizdoc: 号段读回 %d，取号没有生效", seq)
	}
	return fmt.Sprintf("%s%s-%04d", prefix, day, seq), nil
}

// Peek 返回当前已用到的最大号（不占号），供「本日已开 N 单」这类展示用。
func (s *Sequencer) Peek(ctx context.Context, tenantID int64, docType string, day string) (int64, error) {
	var cur seqRow
	err := s.db.WithContext(ctx).
		Where("tenant_id = ? AND doc_type = ? AND day = ?", tenantID, docType, day).
		First(&cur).Error
	if err != nil {
		return 0, nil // 这个号段还没开过
	}
	return cur.Seq, nil
}

// ParseDay 把单号里的日期段取出来，便于按号反查日结单。解析不出就报错，不猜。
func ParseDay(code string) (string, error) {
	i := strings.IndexByte(code, '-')
	if i < 8 {
		return "", response.BadRequest("error.bad_request").WithMsg("单号格式不对：" + code)
	}
	return code[i-8 : i], nil
}
