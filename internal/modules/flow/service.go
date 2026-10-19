package flow

import (
	"context"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/bizperiod"
	"nextorder--git/pkg/idgen"
)

// Service 是审批流业务层。
//
// 本包不 import sales/purchase/stock/finance：单据的事实（金额、日期、状态、归属）
// 直接读已经冻结的 biz_ 表；状态推进走 docflow.ApplyOnTable。
// 于是「审批通过」这件事仍然只有转移矩阵一个主人。
type Service struct {
	db     *gorm.DB
	period *bizperiod.Service
}

func NewService(db *gorm.DB) *Service { return &Service{db: db, period: bizperiod.New(db)} }

func (s *Service) DB() *gorm.DB { return s.db }

func badReq(msg string) error   { return response.BadRequest("error.bad_request").WithMsg(msg) }
func conflict(msg string) error { return response.Conflict("error.conflict").WithMsg(msg) }

// Actor 是操作者：身份 + 租户 + 数据范围。范围必须在 handler 里解析出来，
// 待办与「我发起的」都靠它裁剪，否则一个人能看到全公司的单据流。
type Actor struct {
	UserID   idgen.ID
	Username string
	TenantID int64
	Scope    *datascope.Scope
}

func ctxTenant(ctx context.Context) (int64, error) {
	id, ok := tenant.From(ctx)
	if !ok || id == 0 {
		return 0, response.Unauthorized("error.unauthorized").WithMsg("缺少租户上下文")
	}
	return int64(id), nil
}

// docMeta 描述一类可被审批的单据落在哪张表、金额与日期取哪些列。
type docMeta struct {
	Table        string
	AmountColumn string
	StockType    string // biz_stock_doc 是多类型共用表，必须再加 doc_type 条件
}

var docMetas = map[string]docMeta{
	"sales_order":     {Table: "biz_sales", AmountColumn: "total_amount_cent"},
	"sales_return":    {Table: "biz_sales_return", AmountColumn: "total_amount_cent"},
	"purchase_order":  {Table: "biz_purchase", AmountColumn: "total_amount_cent"},
	"purchase_return": {Table: "biz_purchase_return", AmountColumn: "total_amount_cent"},
	"sales_out":       {Table: "biz_stock_doc", AmountColumn: "total_amount_cent", StockType: "sales_out"},
	"purchase_in":     {Table: "biz_stock_doc", AmountColumn: "total_amount_cent", StockType: "purchase_in"},
	"bill":            {Table: "biz_bill", AmountColumn: "amount_cent"},
	"payment":         {Table: "biz_payment", AmountColumn: "amount_cent"},
}

// DocTypes 是本模块认识的单据类型（供前端下拉与测试用；取值与字典 biz_doc_type / biz_stock_doc_type 一致）。
func DocTypes() []string {
	out := make([]string, 0, len(docMetas))
	for k := range docMetas {
		out = append(out, k)
	}
	return out
}

// docRow 是从单据主表读回来的最小事实集合。
type docRow struct {
	ID         int64
	Code       string
	DocDate    time.Time
	Status     string
	OwnerID    int64
	DeptID     int64
	AmountCent int64
}

// loadDoc 按类型读单据。列名来自上面的常量表，不接受请求拼接。
func (s *Service) loadDoc(ctx context.Context, tenantID int64, docType string, docID int64) (*docRow, error) {
	meta, ok := docMetas[docType]
	if !ok {
		return nil, badReq("审批流不认识这种单据：" + docType + "（可选 " + strings.Join(DocTypes(), ", ") + "）")
	}
	q := s.db.WithContext(ctx).Table(meta.Table).
		Select("id, code, doc_date, status, owner_id, dept_id, "+meta.AmountColumn+" AS amount_cent").
		Where("id = ? AND tenant_id = ? AND deleted_at IS NULL", docID, tenantID)
	if meta.StockType != "" {
		q = q.Where("doc_type = ?", meta.StockType)
	}
	var row docRow
	err := q.Scan(&row).Error
	if err != nil {
		if isNotFound(err) {
			return nil, response.NotFound("error.not_found")
		}
		return nil, err
	}
	if row.ID == 0 {
		return nil, response.NotFound("error.not_found")
	}
	return &row, nil
}

func isNotFound(err error) bool {
	return err != nil && strings.Contains(err.Error(), "record not found")
}

// ---- 名称回带 ----

func (s *Service) userNames(ctx context.Context, ids []int64) map[int64]string {
	out := map[int64]string{}
	key := uniqInt(ids)
	if len(key) == 0 || !s.tableExists(ctx, "sys_user") {
		return out
	}
	var rows []struct {
		ID       int64
		Nickname string
		Username string
	}
	if err := s.db.WithContext(ctx).Table("sys_user").Select("id, nickname, username").
		Where("id IN ? AND deleted_at IS NULL", key).Scan(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		n := strings.TrimSpace(r.Nickname)
		if n == "" {
			n = r.Username
		}
		out[r.ID] = n
	}
	return out
}

func (s *Service) deptNames(ctx context.Context, ids []int64) map[int64]string {
	out := map[int64]string{}
	key := uniqInt(ids)
	if len(key) == 0 || !s.tableExists(ctx, "sys_dept") {
		return out
	}
	var rows []struct {
		ID   int64
		Name string
	}
	if err := s.db.WithContext(ctx).Table("sys_dept").Select("id, name").
		Where("id IN ?", key).Scan(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out
}

func (s *Service) roleNames(ctx context.Context, ids []int64) map[int64]string {
	out := map[int64]string{}
	key := uniqInt(ids)
	if len(key) == 0 || !s.tableExists(ctx, "sys_role") {
		return out
	}
	var rows []struct {
		ID   int64
		Name string
	}
	if err := s.db.WithContext(ctx).Table("sys_role").Select("id, name").
		Where("id IN ?", key).Scan(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out
}

// tableExists 用于「框架表在不在」的探测：真库测试的临时库只建了业务表，
// 名称回带属于展示层增强，缺表时应当静默跳过而不是把业务判成失败。
func (s *Service) tableExists(ctx context.Context, name string) bool {
	var n int
	err := s.db.WithContext(ctx).Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_name = ? AND table_schema = DATABASE()", name).Scan(&n).Error
	if err == nil {
		return n > 0
	}
	// PostgreSQL：DATABASE() 不存在，改用 current_schema()
	err = s.db.WithContext(ctx).Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_name = ? AND table_schema = current_schema()", name).Scan(&n).Error
	return err == nil && n > 0
}

func uniqInt(in []int64) []int64 {
	seen := map[int64]bool{}
	out := make([]int64, 0, len(in))
	for _, v := range in {
		if v == 0 || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func parseIDList(raw []string) ([]int64, error) {
	out := make([]int64, 0, len(raw))
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil || v == 0 {
			return nil, badReq("审批人引用不是合法 ID：" + s)
		}
		out = append(out, v)
	}
	return out, nil
}

func fmtDay(t time.Time) string { return t.Format("2006-01-02") }

func truncate(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n])
}
