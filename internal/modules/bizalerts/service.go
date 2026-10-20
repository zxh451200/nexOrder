package bizalerts

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// 提醒窗口：批次在 30 天内到期算临期；账单过了到期日且还有余额算逾期。
const expiryWindowDays = 30

type scanPayload struct {
	TenantID int64 `json:"tenantId"`
}

type Service struct{ db *gorm.DB }

func NewService(db *gorm.DB) *Service { return &Service{db: db} }

// Tenants 返回有业务数据的租户。提醒是租户级产物，没有业务数据就没有可提醒的东西；
// 不读 sys_tenant：租户模块属框架区，这里的取数只依赖业务表的 tenant_id。
func (s *Service) Tenants(ctx context.Context) ([]int64, error) {
	var ids []int64
	err := s.db.WithContext(ctx).Raw(
		`SELECT tenant_id FROM biz_batch WHERE qty_milli > 0
		 UNION SELECT tenant_id FROM biz_bill WHERE amount_cent <> settled_cent
		 UNION SELECT tenant_id FROM biz_goods WHERE safety_stock_milli > 0 AND deleted_at IS NULL`).Scan(&ids).Error
	return ids, err
}

// ScanExpiry 是队列处理器：payload 只带 tenantId，查什么由服务端写死，不接受 SQL 或列名。
func (s *Service) ScanExpiry(ctx context.Context, raw json.RawMessage) error {
	tid, err := tenantOf(raw)
	if err != nil {
		return err
	}
	_, err = s.scanExpiry(ctx, tid, time.Now().UTC())
	return err
}

func (s *Service) ScanAging(ctx context.Context, raw json.RawMessage) error {
	tid, err := tenantOf(raw)
	if err != nil {
		return err
	}
	_, err = s.scanAging(ctx, tid, time.Now().UTC())
	return err
}

// ScanStock 是队列处理器：安全库存下限预警。
func (s *Service) ScanStock(ctx context.Context, raw json.RawMessage) error {
	tid, err := tenantOf(raw)
	if err != nil {
		return err
	}
	_, err = s.scanStock(ctx, tid, time.Now().UTC())
	return err
}

// scanStock 统计「实际库存低于安全库存下限」的商品数。
//
// 口径按商品汇总所有仓库：业务上「安全库存」通常是对这个商品的总要求；
// 按仓下限等真出现需求再加表，不在这一版里猜。
// 没有任何库存行的商品同样要算——它比谁都缺货，LEFT JOIN 就是为了这个。
func (s *Service) scanStock(ctx context.Context, tid int64, now time.Time) (bool, error) {
	day := dayStart(now)
	var n int64
	err := s.db.WithContext(ctx).Raw(
		`SELECT COUNT(*) FROM (
		   SELECT g.id FROM biz_goods g
		   LEFT JOIN biz_stock s ON s.goods_id = g.id AND s.tenant_id = g.tenant_id
		   WHERE g.tenant_id = ? AND g.deleted_at IS NULL AND g.safety_stock_milli > 0
		   GROUP BY g.id, g.safety_stock_milli
		   HAVING COALESCE(SUM(s.qty_milli), 0) < g.safety_stock_milli
		 ) AS low`, tid).Scan(&n).Error
	if err != nil {
		return false, fmt.Errorf("bizalerts: 查安全库存失败: %w", err)
	}
	if n == 0 {
		return false, nil
	}
	title := "安全库存预警 " + day.Format("2006-01-02") + " / Low stock " + day.Format("2006-01-02")
	content := fmt.Sprintf(
		"有 %d 个商品的库存低于安全库存下限，请及时补货。\n%d products are below their safety stock.",
		n, n)
	return s.ensureNotice(ctx, tid, title, content)
}

// scanExpiry 统计临期批次并写一条当日通知。返回「是否新写了一条」，便于测试断言去重。
func (s *Service) scanExpiry(ctx context.Context, tid int64, now time.Time) (bool, error) {
	day := dayStart(now)
	var row struct {
		N    int64
		Soon *time.Time
	}
	err := s.db.WithContext(ctx).Raw(
		`SELECT COUNT(*) AS n, MIN(expire_date) AS soon FROM biz_batch
		 WHERE tenant_id = ? AND qty_milli > 0 AND expire_date IS NOT NULL
		   AND expire_date <= ? AND expire_date >= ?`,
		tid, day.AddDate(0, 0, expiryWindowDays).Format("2006-01-02"), day.Format("2006-01-02")).Scan(&row).Error
	if err != nil {
		return false, fmt.Errorf("bizalerts: 查临期批次失败: %w", err)
	}
	if row.N == 0 || row.Soon == nil {
		return false, nil
	}
	ssoon := row.Soon.Format("2006-01-02")
	title := "库存批次到期提醒 " + day.Format("2006-01-02") + " / Expiring batches " + day.Format("2006-01-02")
	content := fmt.Sprintf(
		"共 %d 个批次将在 %d 天内到期（最早到期日 %s），请及时处理。\n%d batches expire within %d days (earliest %s).",
		row.N, expiryWindowDays, ssoon, row.N, expiryWindowDays, ssoon)
	return s.ensureNotice(ctx, tid, title, content)
}

// scanAging 统计逾期未结清的账单并写一条当日通知。
func (s *Service) scanAging(ctx context.Context, tid int64, now time.Time) (bool, error) {
	day := dayStart(now)
	var row struct {
		N     int64
		OpenC int64
	}
	err := s.db.WithContext(ctx).Raw(
		`SELECT COUNT(*) AS n, COALESCE(SUM(amount_cent - settled_cent), 0) AS open_c FROM biz_bill
		 WHERE tenant_id = ? AND deleted_at IS NULL AND status IN ?
		   AND amount_cent <> settled_cent AND due_date IS NOT NULL AND due_date < ?`,
		tid, docflow.EffectiveStatuses, day.Format("2006-01-02")).Scan(&row).Error
	if err != nil {
		return false, fmt.Errorf("bizalerts: 查逾期账单失败: %w", err)
	}
	if row.N == 0 {
		return false, nil
	}
	title := "账单逾期提醒 " + day.Format("2006-01-02") + " / Overdue bills " + day.Format("2006-01-02")
	open := yuan(row.OpenC)
	content := fmt.Sprintf(
		"共 %d 张账单已逾期，未结清余额合计 %s 元。\n%d bills are overdue with %s CNY outstanding.",
		row.N, open, row.N, open)
	return s.ensureNotice(ctx, tid, title, content)
}

// ensureNotice 写一条通知；同租户同标题当天已存在就不再写（调度每 6 小时一次，需要这层去重）。
func (s *Service) ensureNotice(ctx context.Context, tid int64, title, content string) (bool, error) {
	var n int64
	err := s.db.WithContext(ctx).Raw(
		`SELECT COUNT(*) FROM sys_notice WHERE tenant_id = ? AND title = ? AND deleted_at IS NULL`,
		tid, title).Scan(&n).Error
	if err != nil {
		return false, fmt.Errorf("bizalerts: 查通知失败: %w", err)
	}
	if n > 0 {
		return false, nil
	}
	id, err := idgen.Next()
	if err != nil {
		return false, fmt.Errorf("bizalerts: 取主键失败: %w", err)
	}
	now := time.Now().UTC()
	// sys_notice 属框架表；这里只写业务提醒需要的列，取值与框架种子的通知保持一致
	// （status=published、scope=all、platform=0 即租户内可见），不引入自己的通知表。
	err = s.db.WithContext(ctx).Exec(
		`INSERT INTO sys_notice (id, tenant_id, title, type, level, status, content, scope,
		   pinned, popup, platform, publish_at, expire_at, published_at, attachments, total_count,
		   created_by, created_at, updated_at, deleted_at)
		 VALUES (?, ?, ?, 'notice', 'important', 'published', ?, 'all', FALSE, FALSE, FALSE, NULL, NULL, ?, NULL, 0, 0, ?, ?, NULL)`,
		int64(id), tid, title, content, now, now, now).Error
	if err != nil {
		return false, fmt.Errorf("bizalerts: 写通知失败: %w", err)
	}
	return true, nil
}

func tenantOf(raw json.RawMessage) (int64, error) {
	var p scanPayload
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &p); err != nil {
			return 0, fmt.Errorf("bizalerts: 载荷不是合法 JSON: %w", err)
		}
	}
	if p.TenantID <= 0 {
		return 0, fmt.Errorf("bizalerts: 载荷缺少 tenantId")
	}
	return p.TenantID, nil
}

func tenantCtx(ctx context.Context, tid int64) context.Context {
	return tenant.With(ctx, idgen.ID(tid))
}

func dayStart(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// yuan 把「分」格式化成两位小数的元（整数运算，不经过浮点）。
func yuan(cent int64) string {
	sign := ""
	if cent < 0 {
		sign, cent = "-", -cent
	}
	return sign + strconv.FormatInt(cent/100, 10) + "." + fmt.Sprintf("%02d", cent%100)
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }
