package goods

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// Service 是 Goods 的业务层：只经 gorm 参数化查询，租户隔离由 TenantModel 自动追加。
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

func toView(m *Goods) View {
	return View{
		ID:            m.ID,
		Code:          m.Code,
		Name:          m.Name,
		Spec:          m.Spec,
		BarCode:       m.BarCode,
		Unit:          m.Unit,
		CategoryID:    m.CategoryID,
		CostMethod:    m.CostMethod,
		ShelfLifeDays: m.ShelfLifeDays, SafetyStockMilli: m.SafetyStockMilli,
		Status:    m.Status,
		Remark:    m.Remark,
		Image:     rawJSON(m.Image),
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}
}

// apply 把请求体写到模型上。
func (f Form) apply(m *Goods) error {
	m.Code = strings.TrimSpace(f.Code)
	m.Name = strings.TrimSpace(f.Name)
	m.Spec = strings.TrimSpace(f.Spec)
	m.BarCode = strings.TrimSpace(f.BarCode)
	m.Unit = f.Unit
	m.CategoryID = f.CategoryID
	m.CostMethod = f.CostMethod
	m.ShelfLifeDays = f.ShelfLifeDays
	m.SafetyStockMilli = f.SafetyStockMilli
	m.Status = f.Status
	m.Remark = f.Remark
	m.Image = jsonText(f.Image)
	return nil
}

func (s *Service) get(ctx context.Context, id idgen.ID) (*Goods, error) {
	var m Goods
	err := s.db.WithContext(ctx).First(&m, "id = ?", int64(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	return &m, err
}

// List 分页列表，支持关键字与筛选；按 id 倒序（新的在前）。
func (s *Service) List(ctx context.Context, q ListQuery) ([]View, int64, error) {
	base := s.db.WithContext(ctx).Model(&Goods{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		base = base.Where("(code LIKE ? OR name LIKE ? OR spec LIKE ? OR bar_code LIKE ?)", like, like, like, like)
	}
	for col, v := range q.Filters {
		base = base.Where(col+" = ?", v)
	}
	base = base.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Goods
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
	var m Goods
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
	// biz_goods 带软删除，DB 层不建唯一索引（与内置 sys_user 同规格），编码重复在此拦截。
	var dup int64
	if err := s.db.WithContext(ctx).Model(&Goods{}).Where("code = ? AND id <> ?", m.Code, int64(id)).Count(&dup).Error; err != nil {
		return nil, err
	}
	if dup > 0 {
		return nil, response.Conflict("error.conflict").WithMsg("商品编码已存在：" + m.Code)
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
	return s.db.WithContext(ctx).Where("id IN ?", ids64(ids)).Delete(&Goods{}).Error
}
