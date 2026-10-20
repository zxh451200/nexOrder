package stock

import (
	"context"
	"fmt"
	"sort"
	"time"

	"nextorder--git/core/datascope"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// ImportOpening 把期初行按「仓库 + 业务日期」合并成期初建账单，导入即提交并审核。
//
// 为什么必须走单据：库存数量、流水、成本层三张表的一致性由 postDoc 保证，
// 导入要是直接写 biz_stock，成本层就缺了半边，之后的出库成本全是错的。
//
// 前置校验（重复导入）：同一 (仓库, 商品) 只要已有任何流水（含上一次期初），就拒绝该行——
// 单据层的期初闸只挡「非期初流水」，挡不住把同一份期初表导两遍。
func (s *Service) ImportOpening(ctx context.Context, rows []openingRow, scope *datascope.Scope) (*OpeningImportResult, error) {
	res := &OpeningImportResult{Docs: []OpeningImportDoc{}, Errors: []OpeningImportError{}}
	tid, err := tenantID(ctx)
	if err != nil {
		return nil, err
	}

	whCodes, goodsCodes := map[string]bool{}, map[string]bool{}
	for _, r := range rows {
		whCodes[r.warehouseCode] = true
		goodsCodes[r.goodsCode] = true
	}
	warehouses, err := s.mapWarehouses(ctx, tid, whCodes)
	if err != nil {
		return nil, err
	}
	goodsMap, err := s.mapGoods(ctx, tid, goodsCodes)
	if err != nil {
		return nil, err
	}

	type groupKey struct {
		wh   idgen.ID
		date string
	}
	type group struct {
		rows []openingRow
	}
	groups := map[groupKey]*group{}
	var keys []groupKey
	today := time.Now().UTC().Format("2006-01-02")
	for _, r := range rows {
		whID, ok := warehouses[r.warehouseCode]
		if !ok {
			res.Errors = append(res.Errors, OpeningImportError{Row: r.row, Message: "仓库编码 " + r.warehouseCode + " 不存在"})
			continue
		}
		if _, ok := goodsMap[r.goodsCode]; !ok {
			res.Errors = append(res.Errors, OpeningImportError{Row: r.row, Message: "商品编码 " + r.goodsCode + " 不存在"})
			continue
		}
		used, err := s.hasLedger(ctx, tid, whID, goodsMap[r.goodsCode].ID)
		if err != nil {
			return nil, err
		}
		if used {
			res.Errors = append(res.Errors, OpeningImportError{Row: r.row,
				Message: fmt.Sprintf("商品 %s 在仓库 %s 已有库存流水，不能再次做期初", r.goodsCode, r.warehouseCode)})
			continue
		}
		date := r.dateStr
		if date == "" {
			date = today
		}
		if _, err := ParseDate(date); err != nil {
			res.Errors = append(res.Errors, OpeningImportError{Row: r.row, Message: "业务日期格式应为 YYYY-MM-DD"})
			continue
		}
		k := groupKey{wh: whID, date: date}
		if groups[k] == nil {
			groups[k] = &group{}
			keys = append(keys, k)
		}
		groups[k].rows = append(groups[k].rows, r)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].wh != keys[j].wh {
			return keys[i].wh < keys[j].wh
		}
		return keys[i].date < keys[j].date
	})

	for _, k := range keys {
		g := groups[k]
		docDate, _ := ParseDate(k.date)
		form := DocForm{DocDate: docDate, DocType: docOpening, WarehouseID: k.wh,
			Remark: "期初库存导入 " + k.date}
		firstRow := g.rows[0].row
		for _, r := range g.rows {
			info := goodsMap[r.goodsCode]
			form.Items = append(form.Items, DocItemForm{
				GoodsID: info.ID, UOM: info.Unit, QtyMilli: r.qtyMilli,
				CostMicro: r.costMicro, UnitPriceMicro: r.costMicro, Remark: r.remark,
			})
		}
		view, err := s.SaveDoc(ctx, 0, form, scope)
		if err != nil {
			res.Errors = append(res.Errors, OpeningImportError{Row: firstRow, Message: err.Error()})
			continue
		}
		doc := OpeningImportDoc{Code: view.Code, WarehouseID: fmt.Sprint(view.WarehouseID), Lines: len(g.rows)}
		if _, err := s.DoDocAction(ctx, view.ID, docflow.ActionSubmit,
			AuditOptions{Scope: scope, IdemKey: "oi-" + itoa64(int64(view.ID))}); err != nil {
			res.Docs = append(res.Docs, doc)
			res.Errors = append(res.Errors, OpeningImportError{Row: firstRow, Message: "单据 " + view.Code + " 已建草稿，提交失败：" + err.Error()})
			continue
		}
		if _, err := s.DoDocAction(ctx, view.ID, docflow.ActionApprove,
			AuditOptions{Scope: scope, IdemKey: "oi-" + itoa64(int64(view.ID)) + "-approve"}); err != nil {
			res.Docs = append(res.Docs, doc)
			res.Errors = append(res.Errors, OpeningImportError{Row: firstRow, Message: "单据 " + view.Code + " 已提交，审核失败：" + err.Error()})
			continue
		}
		doc.Approved = true
		res.Docs = append(res.Docs, doc)
	}
	return res, nil
}

type goodsInfoShort struct {
	ID   idgen.ID
	Unit string
}

func (s *Service) mapWarehouses(ctx context.Context, tid int64, codes map[string]bool) (map[string]idgen.ID, error) {
	out := map[string]idgen.ID{}
	if len(codes) == 0 {
		return out, nil
	}
	var rows []struct {
		ID   int64
		Code string
	}
	if err := s.db.WithContext(ctx).Table("biz_warehouse").Select("id, code").
		Where("tenant_id = ? AND deleted_at IS NULL AND code IN ?", tid, keysOf(codes)).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("stock: 查仓库失败: %w", err)
	}
	for _, r := range rows {
		out[r.Code] = idgen.ID(r.ID)
	}
	return out, nil
}

func (s *Service) mapGoods(ctx context.Context, tid int64, codes map[string]bool) (map[string]goodsInfoShort, error) {
	out := map[string]goodsInfoShort{}
	if len(codes) == 0 {
		return out, nil
	}
	var rows []struct {
		ID   int64
		Code string
		Unit string
	}
	if err := s.db.WithContext(ctx).Table("biz_goods").Select("id, code, unit").
		Where("tenant_id = ? AND deleted_at IS NULL AND code IN ?", tid, keysOf(codes)).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("stock: 查商品失败: %w", err)
	}
	for _, r := range rows {
		out[r.Code] = goodsInfoShort{ID: idgen.ID(r.ID), Unit: r.Unit}
	}
	return out, nil
}

func (s *Service) hasLedger(ctx context.Context, tid int64, wh, goods idgen.ID) (bool, error) {
	var n int64
	err := s.db.WithContext(ctx).Table("biz_stock_ledger").
		Where("tenant_id = ? AND warehouse_id = ? AND goods_id = ?", tid, int64(wh), int64(goods)).
		Count(&n).Error
	if err != nil {
		return false, fmt.Errorf("stock: 查库存流水失败: %w", err)
	}
	return n > 0, nil
}

func keysOf(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func itoa64(v int64) string { return fmt.Sprintf("%d", v) }
