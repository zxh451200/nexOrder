package docprint

import (
	"encoding/json"
	"fmt"

	"gorm.io/gorm"

	"nextorder--git/pkg/idgen"
)

// defaultTemplates 是出厂打印模板：销售订单与送货单。
// 送货单不单独做「三联」模板：份数由打印请求的 Copies 控制（渲染器按份完整分页并标注第 X 联）。
func defaultTemplates(tenantID int64) []PrintTemplate {
	mk := func(code, name, docType, header, partnerKey, remark string) PrintTemplate {
		els := []Element{
			{Key: "code", X: 15, Y: 36, W: 90, H: 8, FontSize: 12, Bold: true, Source: "main.code"},
			{Key: "partner", X: 15, Y: 46, W: 120, H: 8, Source: "main." + partnerKey},
			{Key: "date", X: 140, Y: 46, W: 55, H: 8, Source: "main.doc_date", Format: FmtDate},
			{Key: "warehouse", X: 15, Y: 54, W: 90, H: 8, Source: "main.warehouse_name"},
			{Key: "amount", X: 140, Y: 54, W: 55, H: 8, Source: "main.total_amount", Format: FmtMoney, Align: "right"},
			{Key: "upper", X: 15, Y: 62, W: 120, H: 8, Source: "agg.amount_upper", Format: FmtMoneyCN},
			{Key: "lines", X: 15, Y: 72, W: 180, H: 190, Format: FmtTableRows,
				Source: "line_no,goods_name,sku_spec,uom,qty,unit_price,amount"},
		}
		raw, _ := json.Marshal(els)
		t := PrintTemplate{
			Code: code, Name: name, DocType: docType, PageSize: "A4", Orientation: "portrait",
			MarginTopMM: 10, MarginBottomMM: 10, MarginLeftMM: 10, MarginRightMM: 10,
			HeaderText: header, FooterText: "NexOrder 进销存", Enabled: true, Remark: remark,
			Elements: string(raw),
		}
		t.TenantID = idgen.ID(tenantID)
		return t
	}
	labelEls := []Element{
		{Key: "barcode", X: 4, Y: 4, W: 55, H: 18, Source: "main.code", Format: FmtBarcode},
		{Key: "code", X: 4, Y: 23, W: 55, H: 6, FontSize: 9, Bold: true, Source: "main.code"},
		{Key: "partner", X: 4, Y: 30, W: 55, H: 6, FontSize: 8, Source: "main.partner_name"},
		{Key: "qty", X: 62, Y: 4, W: 34, H: 6, Source: "main.total_qty", Format: FmtNumber, Align: "right"},
		{Key: "amount", X: 62, Y: 12, W: 34, H: 6, Source: "main.total_amount", Format: FmtMoney, Align: "right"},
		{Key: "date", X: 62, Y: 20, W: 34, H: 6, Source: "main.doc_date", Format: FmtDate, Align: "right"},
		{Key: "warehouse", X: 62, Y: 28, W: 34, H: 5, FontSize: 7, Source: "main.warehouse_name", Align: "right"},
		{Key: "qr", X: 4, Y: 37, W: 18, H: 18, Source: "main.code", Format: FmtQRCode},
	}
	labelRaw, _ := json.Marshal(labelEls)
	label := PrintTemplate{
		Code: "default-delivery-label", Name: "送货标签", DocType: "sales_out",
		PageSize: "100x60", Orientation: "portrait",
		MarginTopMM: 3, MarginBottomMM: 3, MarginLeftMM: 3, MarginRightMM: 3,
		Enabled: true, Remark: "出厂模板：送货标签（100x60mm，条码+二维码）", Elements: string(labelRaw),
	}
	label.TenantID = idgen.ID(tenantID)

	mkRaw := func(code, name, docType, header string, els []Element, remark string) PrintTemplate {
		raw, _ := json.Marshal(els)
		t := PrintTemplate{
			Code: code, Name: name, DocType: docType, PageSize: "A4", Orientation: "portrait",
			MarginTopMM: 10, MarginBottomMM: 10, MarginLeftMM: 10, MarginRightMM: 10,
			HeaderText: header, FooterText: "NexOrder 进销存", Enabled: true, Remark: remark, Elements: string(raw),
		}
		t.TenantID = idgen.ID(tenantID)
		return t
	}
	invoiceEls := []Element{
		{Key: "code", X: 15, Y: 36, W: 90, H: 8, FontSize: 12, Bold: true, Source: "main.code"},
		{Key: "partner", X: 15, Y: 46, W: 120, H: 8, Source: "main.partner_name"},
		{Key: "invoice_no", X: 15, Y: 54, W: 120, H: 8, Source: "main.invoice_no"},
		{Key: "date", X: 140, Y: 46, W: 55, H: 8, Source: "main.doc_date", Format: FmtDate},
		{Key: "amount", X: 140, Y: 54, W: 55, H: 8, Source: "main.total_amount", Format: FmtMoney, Align: "right"},
		{Key: "upper", X: 15, Y: 62, W: 120, H: 8, Source: "agg.amount_upper", Format: FmtMoneyCN},
	}
	assemblyEls := []Element{
		{Key: "code", X: 15, Y: 36, W: 90, H: 8, FontSize: 12, Bold: true, Source: "main.code"},
		{Key: "product", X: 15, Y: 46, W: 120, H: 8, Source: "main.product_name"},
		{Key: "date", X: 140, Y: 46, W: 55, H: 8, Source: "main.doc_date", Format: FmtDate},
		{Key: "warehouse", X: 15, Y: 54, W: 90, H: 8, Source: "main.warehouse_name"},
		{Key: "qty", X: 110, Y: 54, W: 25, H: 8, Source: "main.qty", Format: FmtNumber, Align: "right"},
		{Key: "amount", X: 140, Y: 54, W: 55, H: 8, Source: "main.total_amount", Format: FmtMoney, Align: "right"},
		{Key: "upper", X: 15, Y: 62, W: 120, H: 8, Source: "agg.amount_upper", Format: FmtMoneyCN},
		{Key: "lines", X: 15, Y: 72, W: 180, H: 190, Format: FmtTableRows,
			Source: "line_no,direction,goods_name,goods_spec,uom,qty,unit_cost,amount"},
	}
	costEls := []Element{
		{Key: "code", X: 15, Y: 36, W: 90, H: 8, FontSize: 12, Bold: true, Source: "main.code"},
		{Key: "reason", X: 15, Y: 46, W: 120, H: 8, Source: "main.reason"},
		{Key: "date", X: 140, Y: 46, W: 55, H: 8, Source: "main.doc_date", Format: FmtDate},
		{Key: "warehouse", X: 15, Y: 54, W: 90, H: 8, Source: "main.warehouse_name"},
		{Key: "amount", X: 140, Y: 54, W: 55, H: 8, Source: "main.total_amount", Format: FmtMoney, Align: "right"},
		{Key: "upper", X: 15, Y: 62, W: 120, H: 8, Source: "agg.amount_upper", Format: FmtMoneyCN},
		{Key: "lines", X: 15, Y: 72, W: 180, H: 190, Format: FmtTableRows,
			Source: "line_no,goods_name,goods_spec,uom,qty,old_cost,new_cost,amount"},
	}
	return []PrintTemplate{
		mk("default-sales-order", "销售订单", "sales_order", "销售订单", "customer_name", "出厂模板：销售订单（A4）"),
		mk("default-delivery-note", "送货单", "sales_out", "送货单", "partner_name", "出厂模板：送货单；三联请在打印份数里选 3"),
		label,
		mkRaw("default-invoice", "发票", "invoice", "发票", invoiceEls, "出厂模板：发票（A4）"),
		mkRaw("default-assembly", "组装单", "assembly", "组装单", assemblyEls, "出厂模板：组装单（A4）"),
		mkRaw("default-disassembly", "拆装单", "disassembly", "拆装单", assemblyEls, "出厂模板：拆装单（A4）"),
		mkRaw("default-cost-adjust", "成本调价单", "cost_adjust", "成本调价单", costEls, "出厂模板：成本调价单（A4）"),
	}
}

// seedDefaultTemplates 给每个启用租户补齐出厂模板；已存在（含软删）的 code 一律不动，
// 用户删掉的模板不会在重启后又冒出来。
func seedDefaultTemplates(db *gorm.DB) error {
	// 租户来源取并集：sys_tenant 只登记套餐式租户，初始化出来的主租户（tenant_id=1）
	// 往往没有 sys_tenant 行，只能从 sys_user 反查；少了这一半，主租户永远拿不到出厂模板。
	tenantSet := map[int64]bool{}
	if tableExists(db, "sys_tenant") {
		var rows []struct{ ID int64 }
		if err := db.Table("sys_tenant").Select("id").Where("status IN ?", []string{"active", "1"}).Scan(&rows).Error; err != nil {
			return fmt.Errorf("docprint: 读租户列表失败: %w", err)
		}
		for _, r := range rows {
			tenantSet[r.ID] = true
		}
	}
	if tableExists(db, "sys_user") {
		var rows []struct{ TenantID int64 }
		if err := db.Table("sys_user").Distinct("tenant_id").Where("tenant_id <> 0").Scan(&rows).Error; err != nil {
			return fmt.Errorf("docprint: 读用户所属租户失败: %w", err)
		}
		for _, r := range rows {
			tenantSet[r.TenantID] = true
		}
	}
	for tenantID := range tenantSet {
		for _, tpl := range defaultTemplates(tenantID) {
			if _, err := tpl.Spec(); err != nil {
				return fmt.Errorf("docprint: 出厂模板 %s 不合法: %w", tpl.Code, err)
			}
			var n int64
			if err := db.Unscoped().Model(&PrintTemplate{}).
				Where("tenant_id = ? AND code = ?", tenantID, tpl.Code).Count(&n).Error; err != nil {
				return err
			}
			if n > 0 {
				continue
			}
			if err := db.Create(&tpl).Error; err != nil {
				return fmt.Errorf("docprint: 种入出厂模板 %s 失败: %w", tpl.Code, err)
			}
		}
	}
	return nil
}

// tableExists 按引擎查 information_schema：MySQL/MariaDB 用 DATABASE()，PostgreSQL 用 current_schema()。
func tableExists(db *gorm.DB, name string) bool {
	var n int
	if err := db.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_name = ? AND table_schema = DATABASE()", name).Scan(&n).Error; err == nil && n > 0 {
		return true
	}
	if err := db.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_name = ? AND table_schema = current_schema()", name).Scan(&n).Error; err == nil {
		return n > 0
	}
	return false
}
