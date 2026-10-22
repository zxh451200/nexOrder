package invoice

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/internal/pkg/port"
	"nextorder--git/pkg/idgen"
)

// Issue 把销项发票送到开票端口（mock 或部署方配置的 HTTP 适配器）。
//
// 只允许销项、已审核且未开过票的发票；OutBizNo 用本系统发票单号，
// 厂商侧按它幂等，重复点击不会开出两张票。
func (s *Service) Issue(ctx context.Context, id idgen.ID, sc *datascope.Scope) (*View, error) {
	tid := contextTenantID(ctx)
	var inv Invoice
	q := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", int64(id), int64(tid))
	q = scopedInvoices(q, sc)
	if err := q.First(&inv).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("error.not_found")
		}
		return nil, err
	}
	if inv.Direction != DirectionOutput {
		return nil, conflict("只有销项发票可以开票")
	}
	if !docflow.IsEffective(inv.Status) {
		return nil, conflict("只有已审核的发票可以开票，当前状态 " + inv.Status)
	}
	if inv.IssueStatus == "issued" && inv.IssuedNo != "" {
		return s.Get(ctx, id, sc)
	}
	var partner struct {
		Name  string
		TaxNo string
	}
	if err := s.db.WithContext(ctx).Table("biz_partner").Select("name, tax_no").
		Where("tenant_id = ? AND id = ? AND deleted_at IS NULL", int64(tid), int64(inv.PartnerID)).
		Scan(&partner).Error; err != nil {
		return nil, fmt.Errorf("invoice: 查往来单位失败: %w", err)
	}
	if strings.TrimSpace(partner.TaxNo) == "" {
		return nil, badReq("往来单位缺少税号，无法开具数电票；请先在往来单位档案补充税号")
	}
	bps := int64(0)
	if inv.AmountCent > 0 {
		bps = inv.TaxCent * 10000 / inv.AmountCent
	}
	res, err := port.Invoice().Issue(ctx, port.InvoiceRequest{
		OutBizNo:   inv.Code,
		Title:      partner.Name,
		TaxNo:      partner.TaxNo,
		AmountCent: inv.AmountCent,
		Items: []port.InvoiceItem{{
			Name: "货物销售", AmountCent: inv.AmountCent, TaxRateBPS: bps,
		}},
	})
	now := time.Now().UTC()
	if err != nil {
		msg := err.Error()
		if len(msg) > 255 {
			msg = msg[:255]
		}
		_ = s.db.WithContext(ctx).Model(&Invoice{}).Where("id = ? AND tenant_id = ?", int64(id), int64(tid)).
			Updates(map[string]any{"issue_status": "failed", "issue_message": msg, "updated_at": now}).Error
		return nil, conflict("开票失败：" + msg)
	}
	status := res.Status
	if status == "" {
		status = "issued"
	}
	msg := res.Message
	if len(msg) > 255 {
		msg = msg[:255]
	}
	if err := s.db.WithContext(ctx).Model(&Invoice{}).Where("id = ? AND tenant_id = ?", int64(id), int64(tid)).
		Updates(map[string]any{
			"issue_status": status, "issued_no": res.InvoiceNo,
			"issued_at": res.IssuedAt, "issue_message": msg, "updated_at": now,
		}).Error; err != nil {
		return nil, fmt.Errorf("invoice: 保存开票结果失败: %w", err)
	}
	if status != "issued" {
		return nil, conflict("开票未成功：" + msg)
	}
	return s.Get(ctx, id, sc)
}
