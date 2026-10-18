package partner

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// Service 是 Partner 的业务层：只经 gorm 参数化查询，租户隔离由 TenantModel 自动追加。
type Service struct{ db *gorm.DB }

func NewService(db *gorm.DB) *Service { return &Service{db: db} }

func badReq(msg string) error { return response.BadRequest("error.bad_request").WithMsg(msg) }

func ids64(ids []idgen.ID) []int64 {
	out := make([]int64, len(ids))
	for i, v := range ids {
		out[i] = int64(v)
	}
	return out
}

func toView(m *Partner) View {
	return View{
		ID:         m.ID,
		Code:       m.Code,
		Name:       m.Name,
		Roles:      m.Roles,
		Contact:    m.Contact,
		Phone:      m.Phone,
		TaxNo:      m.TaxNo,
		CreditCode: m.CreditCode,
		TermDays:   m.TermDays,
		Status:     m.Status,
		CreatedAt:  m.CreatedAt,
		UpdatedAt:  m.UpdatedAt,
	}
}

// apply 把请求体写到模型上。
func (f Form) apply(m *Partner) error {
	m.Code = strings.TrimSpace(f.Code)
	m.Name = strings.TrimSpace(f.Name)
	m.Roles = f.Roles
	m.Contact = strings.TrimSpace(f.Contact)
	m.Phone = strings.TrimSpace(f.Phone)
	m.TaxNo = strings.TrimSpace(f.TaxNo)
	m.CreditCode = strings.TrimSpace(f.CreditCode)
	m.TermDays = f.TermDays
	m.Status = f.Status
	return nil
}

func (s *Service) get(ctx context.Context, id idgen.ID) (*Partner, error) {
	var m Partner
	err := s.db.WithContext(ctx).First(&m, "id = ?", int64(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	return &m, err
}

// List 分页列表，支持关键字与筛选；按 id 倒序（新的在前）。
func (s *Service) List(ctx context.Context, q ListQuery) ([]View, int64, error) {
	base := s.db.WithContext(ctx).Model(&Partner{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		base = base.Where("(code LIKE ? OR name LIKE ? OR contact LIKE ? OR phone LIKE ? OR tax_no LIKE ? OR credit_code LIKE ?)", like, like, like, like, like, like)
	}
	for col, v := range q.Filters {
		base = base.Where(col+" = ?", v)
	}
	base = base.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Partner
	err := base.Order("id DESC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	out := make([]View, len(rows))
	for i := range rows {
		out[i] = toView(&rows[i])
	}
	return out, total, nil
}

// Get 返回详情。
func (s *Service) Get(ctx context.Context, id idgen.ID) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

// Save 新增（id 为 0）或修改。
func (s *Service) Save(ctx context.Context, id idgen.ID, f Form) (*View, error) {
	var m Partner
	if id != 0 {
		cur, err := s.get(ctx, id)
		if err != nil {
			return nil, err
		}
		m = *cur
	}
	if err := f.apply(&m); err != nil {
		return nil, err
	}
	// biz_partner 带软删除，DB 层不建唯一索引，编码重复在此拦截。
	var dup int64
	if err := s.db.WithContext(ctx).Model(&Partner{}).Where("code = ? AND id <> ?", m.Code, int64(id)).Count(&dup).Error; err != nil {
		return nil, err
	}
	if dup > 0 {
		return nil, response.Conflict("error.conflict").WithMsg("往来单位编码已存在：" + m.Code)
	}
	db := s.db.WithContext(ctx)
	if id == 0 {
		if err := db.Create(&m).Error; err != nil {
			return nil, err
		}
	} else if err := db.Save(&m).Error; err != nil {
		return nil, err
	}
	v := toView(&m)
	return &v, nil
}

// Delete 删除（不存在的 ID 忽略）。
func (s *Service) Delete(ctx context.Context, ids []idgen.ID) error {
	return s.db.WithContext(ctx).Where("id IN ?", ids64(ids)).Delete(&Partner{}).Error
}
