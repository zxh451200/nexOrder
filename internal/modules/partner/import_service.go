package partner

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// Import 逐行落库：每行一个事务，失败只影响这一行。
//
// 语义是「新建或更新」：编码已存在就更新非空单元格，不存在才新建。
// 不整批回滚是刻意的——导入 500 行客户时，因为第 37 行少个编码就全废掉，用户只能重来一遍。
func (s *Service) Import(ctx context.Context, rows []importRow, parseErrs []ImportError) *ImportResult {
	res := &ImportResult{Errors: make([]ImportError, 0, len(parseErrs))}
	res.Errors = append(res.Errors, parseErrs...)
	for _, r := range rows {
		created, err := s.importOne(ctx, r)
		if err != nil {
			res.Errors = append(res.Errors, ImportError{Row: r.row, Message: err.Error()})
			continue
		}
		if created {
			res.Created++
		} else {
			res.Updated++
		}
	}
	return res
}

func (s *Service) importOne(ctx context.Context, r importRow) (bool, error) {
	created := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var cur Partner
		err := tx.Unscoped().Where("code = ?", r.code).First(&cur).Error
		switch {
		case err == nil && cur.DeletedAt.Valid:
			return fmt.Errorf("编码 %s 已存在但处于删除状态，请先恢复或换一个编码", r.code)
		case err == nil:
			upd := map[string]any{"updated_at": time.Now().UTC()}
			if r.filled[importHeader[1]] {
				upd["name"] = r.name
			}
			if r.filled[importHeader[2]] {
				upd["roles"] = r.roles
			}
			if r.filled[importHeader[3]] {
				upd["contact"] = r.contact
			}
			if r.filled[importHeader[4]] {
				upd["phone"] = r.phone
			}
			if r.filled[importHeader[5]] {
				upd["tax_no"] = r.taxNo
			}
			if r.filled[importHeader[6]] {
				upd["credit_code"] = r.credit
			}
			if r.filled[importHeader[7]] {
				upd["term_days"] = r.termDays
			}
			if r.filled[importHeader[8]] {
				upd["status"] = r.status
			}
			return tx.Model(&Partner{}).Where("id = ?", int64(cur.ID)).Updates(upd).Error
		case errors.Is(err, gorm.ErrRecordNotFound):
			if r.roles == "" {
				return fmt.Errorf("新建往来单位必须填写角色（customer / supplier / both）")
			}
			m := Partner{Code: r.code, Name: r.name, Roles: r.roles, Contact: r.contact, Phone: r.phone,
				TaxNo: r.taxNo, CreditCode: r.credit, TermDays: r.termDays, Status: r.status}
			if err := tx.Create(&m).Error; err != nil {
				return err
			}
			created = true
			return nil
		default:
			return err
		}
	})
	return created, err
}
