package purchase

import (
	"context"
	"fmt"

	"nextorder--git/pkg/idgen"
)

// 关联名称的批量反查。
//
// 为什么要这一层：主数据在别的泳道模块里（partner / warehouse / goods），项目规则不许业务模块
// 互相 import，所以只能直接读它们的 biz_ 表；而读表不能走模型的自动租户过滤
// （Table() 查询没有 Schema，core/database 的 tenantScope 不生效），tenant_id 必须显式带上。
//
// 为什么不逐行查：列表一页 10 单、每单 1 供应商 + 1 仓库 + 1 负责人，逐行查就是 30 次往返；
// 明细再多就是几十次。这里收成一页最多 4 次查询（每类主数据一次 IN）。
//
// 已软删的主数据也要带出名称：单据是历史凭证，供应商被删了不能让历史单据显示成空白，
// 所以这些查询故意不过滤 deleted_at。

// codeName 是一条主数据的可显示信息。
type codeName struct {
	Code string
	Name string
}

// idPool 收集一页里需要反查的主数据 id，顺带去重（同一个供应商开了 8 行明细只查一次）。
type idPool struct {
	partners   map[int64]bool
	warehouses map[int64]bool
	users      map[int64]bool
	goods      map[int64]bool
	skus       map[int64]bool
}

func newIDPool() *idPool {
	return &idPool{
		partners:   map[int64]bool{},
		warehouses: map[int64]bool{},
		users:      map[int64]bool{},
		goods:      map[int64]bool{},
		skus:       map[int64]bool{},
	}
}

func (p *idPool) addPartner(id idgen.ID)   { addID(p.partners, id) }
func (p *idPool) addWarehouse(id idgen.ID) { addID(p.warehouses, id) }
func (p *idPool) addUser(id idgen.ID)      { addID(p.users, id) }
func (p *idPool) addGoods(id idgen.ID)     { addID(p.goods, id) }
func (p *idPool) addSku(id idgen.ID)       { addID(p.skus, id) }

func addID(set map[int64]bool, id idgen.ID) {
	if id != 0 {
		set[int64(id)] = true
	}
}

func keys(set map[int64]bool) []int64 {
	if len(set) == 0 {
		return nil
	}
	out := make([]int64, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	return out
}

// nameBook 是反查结果。查不到的 id 留空字符串，前端显示成 '-'。
type nameBook struct {
	partners   map[int64]codeName
	warehouses map[int64]string
	users      map[int64]string
	goods      map[int64]codeName
	skus       map[int64]skuName
}

// skuName 是规格的显示信息（编码 + 规格说明）。
type skuName struct{ Code, Spec string }

func (b *nameBook) partner(id idgen.ID) codeName { return b.partners[int64(id)] }
func (b *nameBook) warehouse(id idgen.ID) string { return b.warehouses[int64(id)] }
func (b *nameBook) user(id idgen.ID) string      { return b.users[int64(id)] }
func (b *nameBook) good(id idgen.ID) codeName    { return b.goods[int64(id)] }
func (b *nameBook) sku(id idgen.ID) skuName      { return b.skus[int64(id)] }

// loadNames 按池子反查四类主数据。空池子不发查询。
func (s *Service) loadNames(ctx context.Context, tenantID int64, pool *idPool) (*nameBook, error) {
	book := &nameBook{
		partners:   map[int64]codeName{},
		warehouses: map[int64]string{},
		users:      map[int64]string{},
		goods:      map[int64]codeName{},
		skus:       map[int64]skuName{},
	}
	if ids := keys(pool.partners); len(ids) > 0 {
		var rows []struct {
			ID   int64
			Code string
			Name string
		}
		err := s.db.WithContext(ctx).Table("biz_partner").
			Select("id, code, name").Where("tenant_id = ? AND id IN ?", tenantID, ids).Scan(&rows).Error
		if err != nil {
			return nil, fmt.Errorf("purchase: 反查往来单位失败: %w", err)
		}
		for _, r := range rows {
			book.partners[r.ID] = codeName{Code: r.Code, Name: r.Name}
		}
	}
	if ids := keys(pool.warehouses); len(ids) > 0 {
		var rows []struct {
			ID   int64
			Name string
		}
		err := s.db.WithContext(ctx).Table("biz_warehouse").
			Select("id, name").Where("tenant_id = ? AND id IN ?", tenantID, ids).Scan(&rows).Error
		if err != nil {
			return nil, fmt.Errorf("purchase: 反查仓库失败: %w", err)
		}
		for _, r := range rows {
			book.warehouses[r.ID] = r.Name
		}
	}
	if ids := keys(pool.users); len(ids) > 0 {
		var rows []struct {
			ID       int64
			Nickname string
		}
		err := s.db.WithContext(ctx).Table("sys_user").
			Select("id, nickname").Where("tenant_id = ? AND id IN ?", tenantID, ids).Scan(&rows).Error
		if err != nil {
			return nil, fmt.Errorf("purchase: 反查负责人失败: %w", err)
		}
		for _, r := range rows {
			book.users[r.ID] = r.Nickname
		}
	}
	if ids := keys(pool.goods); len(ids) > 0 {
		var rows []struct {
			ID   int64
			Code string
			Name string
		}
		err := s.db.WithContext(ctx).Table("biz_goods").
			Select("id, code, name").Where("tenant_id = ? AND id IN ?", tenantID, ids).Scan(&rows).Error
		if err != nil {
			return nil, fmt.Errorf("purchase: 反查商品失败: %w", err)
		}
		for _, r := range rows {
			book.goods[r.ID] = codeName{Code: r.Code, Name: r.Name}
		}
	}
	if ids := keys(pool.skus); len(ids) > 0 {
		var rows []struct {
			ID   int64
			Code string
			Spec string
		}
		err := s.db.WithContext(ctx).Table("biz_goods_sku").
			Select("id, code, spec").Where("tenant_id = ? AND id IN ?", tenantID, ids).Scan(&rows).Error
		if err != nil {
			return nil, fmt.Errorf("purchase: 反查商品规格失败: %w", err)
		}
		for _, r := range rows {
			book.skus[r.ID] = skuName{Code: r.Code, Spec: r.Spec}
		}
	}
	return book, nil
}
