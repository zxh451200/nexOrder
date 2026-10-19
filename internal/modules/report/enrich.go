package report

import (
	"context"
	"fmt"
	"strings"

	"nextorder--git/internal/pkg/reportset"
)

// 名称解析：把聚合结果里的裸雪花 ID 换成主数据名称。
//
// 两件事要说清楚：
//   - 主数据是软删除的（biz_partner / biz_warehouse / biz_goods 有 deleted_at），
//     这里**不过滤 deleted_at**：历史单据引用的客户被停用之后，报表上仍要显示名字，
//     否则整张报表会出现一堆查不到主人的 ID。
//   - 查询一律走 ? 占位符 + 显式 tenant_id：Table() 不带模型，框架的租户插件不会介入，
//     少写一个条件就是跨租户泄漏。

// lookupHasCode 是「名称之外还要给编码」的种类。
var lookupHasCode = map[string]bool{"partner": true, "warehouse": true, "goods": true}

type lookupSpec struct {
	table  string
	name   string // 作为名称的列
	code   string // 作为编码的列（空表示没有）
	tenant bool   // 表是否有 tenant_id 列
}

var lookupTables = map[string]lookupSpec{
	"partner":   {table: "biz_partner", name: "name", code: "code", tenant: true},
	"warehouse": {table: "biz_warehouse", name: "name", code: "code", tenant: true},
	"goods":     {table: "biz_goods", name: "name", code: "code", tenant: true},
	"batch":     {table: "biz_batch", name: "batch_no", code: "", tenant: true},
	"user":      {table: "sys_user", name: "nickname", code: "username", tenant: true},
	"dept":      {table: "sys_dept", name: "name", code: "", tenant: true},
}

const lookupChunk = 500

// enrich 就地把每行的 ID 维度补上 _name（以及 _code）。
func (s *Service) enrich(ctx context.Context, tenantID int64, cols []reportset.Column, rows []Row) error {
	if len(rows) == 0 {
		return nil
	}
	for _, c := range cols {
		if c.Role != "dimension" || c.Lookup == "" {
			continue
		}
		spec, ok := lookupTables[c.Lookup]
		if !ok {
			// 注册表写了个本包不认识的种类：这是编程错误，直接报错而不是默默显示 ID。
			return fmt.Errorf("report: 未登记的名称解析种类 %q", c.Lookup)
		}
		ids := make([]int64, 0, len(rows))
		seen := map[int64]bool{}
		for _, r := range rows {
			n, err := asInt64(r[c.Key])
			if err != nil || n == 0 {
				continue // NULL / 0（未指定客户）没有名字可解析
			}
			if !seen[n] {
				seen[n] = true
				ids = append(ids, n)
			}
		}
		if len(ids) == 0 {
			continue
		}
		names, codes, err := s.lookup(ctx, spec, tenantID, ids)
		if err != nil {
			return err
		}
		for _, r := range rows {
			n, err := asInt64(r[c.Key])
			if err != nil {
				return err
			}
			name := names[n]
			if name == "" {
				// 查不到（数据被物理清理或本就为 0）时保留一个可辨识的占位，
				// 不能留空：空列看起来像「名称是空串」，会让人以为主数据脏了。
				if n != 0 {
					name = "#" + fmt.Sprintf("%d", n)
				}
			}
			r[c.Key+"_name"] = name
			if spec.code != "" {
				r[c.Key+"_code"] = codes[n]
			}
		}
	}
	return nil
}

// lookup 批量取名称与编码。
func (s *Service) lookup(ctx context.Context, spec lookupSpec, tenantID int64, ids []int64) (map[int64]string, map[int64]string, error) {
	names := make(map[int64]string, len(ids))
	codes := make(map[int64]string, len(ids))
	selectCols := "id, " + spec.name
	if spec.code != "" {
		selectCols = "id, " + spec.name + ", " + spec.code
	}
	for start := 0; start < len(ids); start += lookupChunk {
		end := min(start+lookupChunk, len(ids))
		batch := ids[start:end]
		tx := s.db.WithContext(ctx).Table(spec.table).Select(selectCols)
		if spec.tenant {
			tx = tx.Where("tenant_id = ?", tenantID)
		}
		// sys_user 的昵称可能是空串，退化到账号；这一条只在种类为 user 时成立。
		var rows []map[string]any
		if err := tx.Where("id IN ?", batch).Find(&rows).Error; err != nil {
			return nil, nil, err
		}
		for _, r := range rows {
			id, _ := asInt64(r["id"])
			name := cellText(r[spec.name])
			code := ""
			if spec.code != "" {
				code = cellText(r[spec.code])
			}
			if name == "" && spec.code != "" {
				name = code
			}
			names[id] = name
			codes[id] = code
		}
	}
	return names, codes, nil
}

// cellText 把 GORM 扫进 map 的原始值读成字符串（[]byte 与 *string 都要认）。
func cellText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case []byte:
		return strings.TrimSpace(string(x))
	case *string:
		if x == nil {
			return ""
		}
		return strings.TrimSpace(*x)
	case int64:
		return fmt.Sprintf("%d", x)
	}
	return fmt.Sprintf("%v", v)
}

// userNames 取账号昵称（报表定义的所有者列展示用）。
func (s *Service) userNames(ctx context.Context, ids []int64) (map[int64]string, error) {
	if len(ids) == 0 {
		return map[int64]string{}, nil
	}
	var rows []struct {
		ID       int64
		Nickname string
		Username string
	}
	q := s.db.WithContext(ctx).Table("sys_user").Select("id, nickname, username")
	q = q.Where("id IN ? AND deleted_at IS NULL", ids)
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(rows))
	for _, r := range rows {
		name := strings.TrimSpace(r.Nickname)
		if name == "" {
			name = r.Username
		}
		out[r.ID] = name
	}
	return out, nil
}
