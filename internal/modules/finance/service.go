package finance

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/bizdoc"
	"nextorder--git/internal/pkg/bizperiod"
	"nextorder--git/pkg/idgen"
)

// Service 是财务业务层。
//
// 三件事收在这一个结构上，是为了让它们只能被同一条路径调用：
//   - period（bizperiod）：期间闸，任何写入前先问「这一天结了吗」；
//   - seq（bizdoc）：单号；
//   - db：唯一句柄，核销与账单已核销额必须同事务，否则 Σsettle 与 settled_cent 会永久分叉。
type Service struct {
	db     *gorm.DB
	period *bizperiod.Service
	seq    *bizdoc.Sequencer
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db, period: bizperiod.New(db), seq: bizdoc.New(db)}
}

// DB 暴露句柄给同包的其它文件使用（本包的写入一律仍走 s.db / s.db.Transaction）。
func (s *Service) DB() *gorm.DB { return s.db }

func badReq(msg string) error { return response.BadRequest("error.bad_request").WithMsg(msg) }

func conflict(msg string) error { return response.Conflict("error.conflict").WithMsg(msg) }

// ctxTenant 取当前请求的租户。业务表都带 tenant_id，取不到就绝不放行——
// 否则一个不带租户的后台调用会把别家的账单读出来。
func ctxTenant(ctx context.Context) (int64, error) {
	id, ok := tenant.From(ctx)
	if !ok || id == 0 {
		return 0, response.Unauthorized("error.unauthorized").WithMsg("缺少租户上下文")
	}
	return int64(id), nil
}

// ensureOpen 是期间闸的统一入口：docDate 为空按参数错误处理，不猜今天。
func (s *Service) ensureOpen(ctx context.Context, docDate time.Time) error {
	tid, err := ctxTenant(ctx)
	if err != nil {
		return err
	}
	if docDate.IsZero() {
		return badReq("单据日期不能为空")
	}
	return s.period.EnsureOpen(ctx, tid, docDate)
}

// scoped 给查询挂上数据范围条件（按单据归属人 owner_id 裁剪）。
// 注意：账龄与对账单必须在聚合之前调用它，否则合计里会混进无权单据。
func scoped(tx *gorm.DB, sc *datascope.Scope, col string) *gorm.DB {
	if cond, args, ok := sc.UserIDCond(col); ok {
		return tx.Where(cond, args...)
	}
	return tx
}

// ---- 小工具 ----

const dayLayout = "2006-01-02"

func fmtDay(t time.Time) string { return t.Format(dayLayout) }

func fmtDayPtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := fmtDay(*t)
	return &s
}

// dayStart 把日期归一到 UTC 零点：DATE 列在两个引擎里回读时区不同，
// 全部按 UTC 零点比较，账龄分档才不会因驱动差异偏移一天。
func dayStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func daysBetween(from, to time.Time) int64 {
	return int64(dayStart(to).Sub(dayStart(from)).Hours() / 24)
}

func ids64(ids []idgen.ID) []int64 {
	out := make([]int64, len(ids))
	for i, v := range ids {
		out[i] = int64(v)
	}
	return out
}

func uniqIDs(in []idgen.ID) []int64 {
	seen := map[int64]bool{}
	out := make([]int64, 0, len(in))
	for _, v := range in {
		if v == 0 || seen[int64(v)] {
			continue
		}
		seen[int64(v)] = true
		out = append(out, int64(v))
	}
	return out
}

// ---- 名称回带（列表/详情不许把裸雪花 ID 丢给前端）----

func (s *Service) partnerNames(ctx context.Context, ids []idgen.ID) map[int64]string {
	out := map[int64]string{}
	key := uniqIDs(ids)
	if len(key) == 0 {
		return out
	}
	var rows []struct {
		ID   int64
		Name string
	}
	if err := s.db.WithContext(ctx).Table("biz_partner").Select("id, name").
		Where("id IN ? AND deleted_at IS NULL", key).Scan(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out
}

func (s *Service) userNames(ctx context.Context, ids []idgen.ID) map[int64]string {
	out := map[int64]string{}
	key := uniqIDs(ids)
	if len(key) == 0 {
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
		name := strings.TrimSpace(r.Nickname)
		if name == "" {
			name = r.Username
		}
		out[r.ID] = name
	}
	return out
}

// originCodes 按「来源单据类型 -> id 集合」批量回查源单号，让账单列表能显示它是从哪张单生成的。
func (s *Service) originCodes(ctx context.Context, pairs map[string][]int64) map[string]string {
	out := map[string]string{}
	for table, ids := range pairs {
		if table == "" || len(ids) == 0 {
			continue
		}
		var rows []struct {
			ID   int64
			Code string
		}
		if err := s.db.WithContext(ctx).Table(table).Select("id, code").
			Where("id IN ? AND deleted_at IS NULL", ids).Scan(&rows).Error; err != nil {
			continue
		}
		for _, r := range rows {
			out[table+":"+fmt.Sprint(r.ID)] = r.Code
		}
	}
	return out
}

// originTable 把账单的来源类型映射到真实表名（本包自己维护的常量表，不接受请求传入）。
func originTable(docType string) string {
	switch docType {
	case "sales_out":
		return "biz_stock_doc"
	case "purchase_in":
		return "biz_stock_doc"
	case "sales_return":
		return "biz_sales_return"
	case "purchase_return":
		return "biz_purchase_return"
	}
	return ""
}

// ---- 已核销额：唯一的改动入口在 settle.go（increaseSettled / decreaseSettled）----

// settleSum 返回触达某张账单的全部核销额合计（含反冲负数行）——不变式测试与视图都用它。
func (s *Service) settleSum(ctx context.Context, billID idgen.ID) (int64, error) {
	var sum int64
	err := s.db.WithContext(ctx).Model(&Settle{}).
		Where("bill_a_id = ? OR bill_b_id = ?", int64(billID), int64(billID)).
		Select("COALESCE(SUM(amount_cent), 0)").Scan(&sum).Error
	return sum, err
}

func (s *Service) paymentSettled(ctx context.Context, paymentID idgen.ID) (int64, error) {
	var sum int64
	err := s.db.WithContext(ctx).Model(&Settle{}).
		Where("payment_id = ?", int64(paymentID)).
		Select("COALESCE(SUM(amount_cent), 0)").Scan(&sum).Error
	return sum, err
}

func (s *Service) hasSettles(ctx context.Context, billID idgen.ID) (bool, error) {
	var n int64
	err := s.db.WithContext(ctx).Model(&Settle{}).
		Where("(bill_a_id = ? OR bill_b_id = ?) AND amount_cent <> 0", int64(billID), int64(billID)).
		Count(&n).Error
	return n > 0, err
}

// ---- 通用列表条件 ----

func between(tx *gorm.DB, col string, from, to *time.Time) *gorm.DB {
	if from != nil {
		tx = tx.Where(col+" >= ?", dayStart(*from))
	}
	if to != nil {
		tx = tx.Where(col+" <= ?", dayStart(*to).AddDate(0, 0, 1))
	}
	return tx
}
