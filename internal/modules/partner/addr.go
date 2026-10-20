package partner

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// ListAddrs 返回一个往来单位的地址：默认地址排最前。
func (s *Service) ListAddrs(ctx context.Context, partnerID idgen.ID) ([]AddrView, error) {
	if partnerID == 0 {
		return nil, badReq("缺少往来单位")
	}
	var rows []PartnerAddr
	if err := s.db.WithContext(ctx).Where("partner_id = ?", int64(partnerID)).
		Order("is_default DESC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]AddrView, 0, len(rows))
	for _, r := range rows {
		out = append(out, addrView(r))
	}
	return out, nil
}

// SaveAddr 新增或修改地址；设为默认时在同一事务里清掉同伙伴的旧默认。
func (s *Service) SaveAddr(ctx context.Context, id idgen.ID, f AddrForm) (*AddrView, error) {
	if f.PartnerID == 0 {
		return nil, badReq("缺少往来单位")
	}
	if _, err := s.get(ctx, f.PartnerID); err != nil {
		return nil, err
	}
	label := strings.TrimSpace(f.Label)
	detail := strings.TrimSpace(f.Detail)
	if label == "" {
		return nil, badReq("请填写地址标签（如 收货地址）")
	}
	if detail == "" {
		return nil, badReq("请填写详细地址")
	}
	if len(label) > 64 || len(detail) > 255 || len(strings.TrimSpace(f.Contact)) > 64 ||
		len(strings.TrimSpace(f.Phone)) > 64 || len(strings.TrimSpace(f.Province)) > 64 ||
		len(strings.TrimSpace(f.City)) > 64 || len(strings.TrimSpace(f.District)) > 64 {
		return nil, badReq("地址字段超过长度限制")
	}

	var row PartnerAddr
	if id != 0 {
		if err := s.db.WithContext(ctx).Where("id = ? AND partner_id = ?", int64(id), int64(f.PartnerID)).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, response.NotFound("error.not_found")
			}
			return nil, err
		}
	} else {
		row.PartnerID = f.PartnerID
	}
	row.Label, row.Contact, row.Phone = label, strings.TrimSpace(f.Contact), strings.TrimSpace(f.Phone)
	row.Province, row.City, row.District = strings.TrimSpace(f.Province), strings.TrimSpace(f.City), strings.TrimSpace(f.District)
	row.Detail, row.IsDefault = detail, f.IsDefault

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if f.IsDefault {
			if err := tx.Model(&PartnerAddr{}).
				Where("partner_id = ? AND id <> ?", int64(f.PartnerID), int64(row.ID)).
				Update("is_default", false).Error; err != nil {
				return err
			}
		}
		if row.ID == 0 {
			return tx.Create(&row).Error
		}
		return tx.Model(&row).Select("label", "contact", "phone", "province", "city", "district", "detail", "is_default").Updates(&row).Error
	})
	if err != nil {
		return nil, err
	}
	v := addrView(row)
	return &v, nil
}

// DeleteAddr 软删一条地址。
func (s *Service) DeleteAddr(ctx context.Context, id idgen.ID) error {
	var row PartnerAddr
	if err := s.db.WithContext(ctx).First(&row, "id = ?", int64(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return response.NotFound("error.not_found")
		}
		return err
	}
	return s.db.WithContext(ctx).Delete(&row).Error
}

func addrView(r PartnerAddr) AddrView {
	return AddrView{
		ID: r.ID, PartnerID: r.PartnerID, Label: r.Label, Contact: r.Contact, Phone: r.Phone,
		Province: r.Province, City: r.City, District: r.District, Detail: r.Detail,
		IsDefault: r.IsDefault, UpdatedAt: r.UpdatedAt,
	}
}
