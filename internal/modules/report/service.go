package report

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/internal/pkg/reportset"
	"nextorder--git/pkg/idgen"
)

// Service 是报表定义的业务层。
//
// 两条不可让的规矩：
//   - 写库之前先把配置跑一遍白名单（validateForm -> reportset.Build），
//     库里只可能存「运行得起来」的配置；
//   - 任何来自请求的标识符（数据集名 / 维度 / 度量 / 过滤列）都不进 SQL 文本，
//     进 SQL 的只有注册表里的字面量与 ? 占位符。
type Service struct{ db *gorm.DB }

func NewService(db *gorm.DB) *Service { return &Service{db: db} }

// DB 暴露句柄给本包的运行器与名称解析用（不对外）。
func (s *Service) DB() *gorm.DB { return s.db }

func badReq(msg string) error { return response.BadRequest("error.bad_request").WithMsg(msg) }

func notFound() error { return response.NotFound("error.not_found") }

func ids64(ids []idgen.ID) []int64 {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		out = append(out, int64(id))
	}
	return out
}

// tenantOf 取当前租户。报表运行必须有租户（所有聚合都带 tenant_id 条件），
// 拿不到就报错而不是查全库。
func tenantOf(ctx context.Context) (int64, error) {
	tid, ok := tenant.From(ctx)
	if !ok {
		return 0, response.Unauthorized("error.unauthorized")
	}
	return int64(tid), nil
}

// toView 把模型转成接口表示。
func (s *Service) toView(m *Report) View {
	title := ""
	scoped := false
	if ds, ok := reportset.Lookup(m.Dataset); ok {
		title, scoped = ds.Title, ds.Scoped()
	}
	return View{
		ID: m.ID.String(), Code: m.Code, Name: m.Name, Dataset: m.Dataset,
		DatasetTitle: title, Scoped: scoped,
		GroupBy: decodeList(m.GroupBy), Metrics: decodeList(m.Metrics), Filters: decodeConds(m.Filters),
		Chart: m.Chart, Shared: m.Shared, Enabled: m.Enabled,
		OwnerID: m.OwnerID, Remark: strings.TrimSpace(m.Remark),
		CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}

// validateForm 校验配置本身（数据集是否注册、标识符是否在白名单内、条件是否可编译）。
// 返回解析出来的注册表条目，供调用方继续用。
func (s *Service) validateForm(f Form) (*reportset.Dataset, error) {
	ds, ok := reportset.Lookup(strings.TrimSpace(f.Dataset))
	if !ok {
		return nil, badReq("未注册的数据集：" + f.Dataset)
	}
	q := reportset.Query{Dataset: ds.Name, GroupBy: f.GroupBy, Metrics: f.Metrics, Conds: f.Filters}
	// 校验用的 where 只放租户条件：Build 的白名单检查与 where 内容无关，
	// 传空 where 也一样会把未注册名拒掉。
	if _, err := reportset.Build(ds, reportset.EngineMySQL, q, []string{ds.Main + ".tenant_id = ?"}, []any{int64(1)}); err != nil {
		return nil, err
	}
	// 同一份配置还得在 PostgreSQL 上编译得过：只用一份方言写注册表的话，
	// 到 PG 上才会炸，而这时的报错来自运行接口，跟用户配置看着没关系。
	if _, err := reportset.Build(ds, reportset.EnginePostgres, q, []string{ds.Main + ".tenant_id = ?"}, []any{int64(1)}); err != nil {
		return nil, err
	}
	if f.Chart != "" && !validChart(f.Chart) {
		return nil, badReq("展示方式不在字典 biz_chart_type 内：" + f.Chart)
	}
	if code := strings.TrimSpace(f.Code); code != "" && !codeRe.MatchString(code) {
		return nil, badReq("报表编码只允许字母、数字、下划线与短横线")
	}
	return ds, nil
}

// Save 新增（id 为 0）或修改。
//
// code 唯一性由服务层拦：biz_report 带软删除，DB 层不建唯一索引（与内置 sys_user 同规格）。
func (s *Service) Save(ctx context.Context, id idgen.ID, f Form, actor Actor, sc *datascope.Scope) (*View, error) {
	ds, err := s.validateForm(f)
	if err != nil {
		return nil, err
	}
	code := strings.TrimSpace(f.Code)
	if code == "" {
		// 没给编码就用雪花号尾巴生成一个可读的：数据集名 + 6 位尾数。
		// 编码是运行接口的路径参数，得是人能抄下来的样子，不能是一串 19 位雪花。
		n, err := idgen.Next()
		if err != nil {
			return nil, err
		}
		code = ds.Name + "-" + tail(n.String(), 6)
	}
	name := strings.TrimSpace(f.Name)
	if name == "" {
		return nil, badReq("报表名称不能为空")
	}

	m := Report{}
	if id != 0 {
		cur, err := s.get(ctx, id, sc)
		if err != nil {
			return nil, err
		}
		m = *cur
		if code != m.Code {
			// 编码是运行接口的路径参数，改名等于换了一条接口路径，必须查重。
			if err := s.checkCode(ctx, code, id); err != nil {
				return nil, err
			}
		}
	} else {
		if err := s.checkCode(ctx, code, 0); err != nil {
			return nil, err
		}
		m.Code = code
		m.OwnerID = actor.UserID
	}
	m.Name = name
	m.Dataset = ds.Name
	m.GroupBy = JSONList(f.GroupBy)
	m.Metrics = JSONList(f.Metrics)
	m.Filters = JSONConds(f.Filters)
	m.Chart = f.Chart
	if m.Chart == "" {
		m.Chart = ChartTable
	}
	m.Shared = f.Shared
	m.Enabled = true
	if f.Enabled != nil {
		m.Enabled = *f.Enabled
	}
	m.Remark = strings.TrimSpace(f.Remark)

	db := s.db.WithContext(ctx)
	if id == 0 {
		if err := db.Create(&m).Error; err != nil {
			return nil, err
		}
	} else if err := db.Save(&m).Error; err != nil {
		return nil, err
	}
	v := s.toView(&m)
	return &v, nil
}

// checkCode 在租户内查重（排除自己与已软删的行）。
//
// biz_report 带软删除，DB 层不建唯一索引（与内置 sys_user 同规格），所以「编码重复」
// 只能在这里拦；GORM 的 Model(&Report{}) 会自动加 deleted_at IS NULL 与租户条件。
func (s *Service) checkCode(ctx context.Context, code string, self idgen.ID) error {
	var n int64
	if err := s.db.WithContext(ctx).Model(&Report{}).
		Where("code = ? AND id <> ?", code, int64(self)).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return response.Conflict("error.conflict").WithMsg("报表编码已存在：" + code)
	}
	return nil
}

// List 分页列表（按数据范围裁剪）。
func (s *Service) List(ctx context.Context, q ListQuery, sc *datascope.Scope) ([]View, int64, error) {
	tx := scopedReports(s.db.WithContext(ctx).Model(&Report{}), sc)
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		tx = tx.Where("(name LIKE ? OR code LIKE ?)", likeArg(kw), likeArg(kw))
	}
	if v := strings.TrimSpace(q.Dataset); v != "" {
		tx = tx.Where("dataset = ?", v)
	}
	if v := strings.TrimSpace(q.Chart); v != "" {
		tx = tx.Where("chart = ?", v)
	}
	if q.Enabled != nil {
		tx = tx.Where("enabled = ?", *q.Enabled)
	}
	if q.Shared != nil {
		tx = tx.Where("shared = ?", *q.Shared)
	}
	if q.OwnerID != 0 {
		tx = tx.Where("owner_id = ?", int64(q.OwnerID))
	}
	tx = tx.Session(&gorm.Session{})

	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	size := q.PageSize
	if size <= 0 {
		size = 20
	}
	page := q.Page
	if page <= 0 {
		page = 1
	}
	var rows []Report
	if err := tx.Order("updated_at DESC, id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	views := make([]View, len(rows))
	for i := range rows {
		views[i] = s.toView(&rows[i])
	}
	s.fillOwnerNames(ctx, views)
	return views, total, nil
}

// Get 按主键取定义。
func (s *Service) Get(ctx context.Context, id idgen.ID, sc *datascope.Scope) (*View, error) {
	m, err := s.get(ctx, id, sc)
	if err != nil {
		return nil, err
	}
	v := s.toView(m)
	s.fillOwnerNames(ctx, []View{v})
	return &v, nil
}

// GetByCode 按编码取定义（运行接口的入口）。
func (s *Service) GetByCode(ctx context.Context, code string, sc *datascope.Scope) (*View, error) {
	m, err := s.byCode(ctx, code, sc)
	if err != nil {
		return nil, err
	}
	v := s.toView(m)
	s.fillOwnerNames(ctx, []View{v})
	return &v, nil
}

func (s *Service) get(ctx context.Context, id idgen.ID, sc *datascope.Scope) (*Report, error) {
	var m Report
	tx := scopedReports(s.db.WithContext(ctx).Model(&Report{}), sc)
	if err := tx.First(&m, "id = ?", int64(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, notFound()
		}
		return nil, err
	}
	return &m, nil
}

// modelByCode 给运行与导出接口用：它们要的是模型本身（里面有原始配置文本），不是 View。
func (s *Service) modelByCode(ctx context.Context, code string, sc *datascope.Scope) (*Report, error) {
	return s.byCode(ctx, code, sc)
}

func (s *Service) byCode(ctx context.Context, code string, sc *datascope.Scope) (*Report, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, notFound()
	}
	var m Report
	tx := scopedReports(s.db.WithContext(ctx).Model(&Report{}), sc)
	if err := tx.Where("code = ?", code).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, notFound()
		}
		return nil, err
	}
	return &m, nil
}

// Delete 软删（范围外与不存在同样 404，不暴露「存在但无权」）。
func (s *Service) Delete(ctx context.Context, ids []idgen.ID, sc *datascope.Scope) error {
	if len(ids) == 0 {
		return badReq("请选择要删除的报表")
	}
	tx := scopedReports(s.db.WithContext(ctx).Model(&Report{}), sc).Where("id IN ?", ids64(ids))
	var n int64
	if err := tx.Count(&n).Error; err != nil {
		return err
	}
	if int(n) != len(ids) {
		return notFound()
	}
	return tx.Session(&gorm.Session{}).Delete(&Report{}).Error
}

// Catalogs 返回数据集注册表（前端配置界面唯一的数据来源：它只能选这里列出来的名字）。
func (s *Service) Catalogs() []reportset.Catalog { return reportset.Catalogs() }

// fillOwnerNames 把定义的所有者解析成账号名，列表里不显示裸雪花 ID。
func (s *Service) fillOwnerNames(ctx context.Context, views []View) {
	ids := make([]int64, 0, len(views))
	seen := map[int64]bool{}
	for _, v := range views {
		if id := int64(v.OwnerID); id != 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	names, err := s.userNames(ctx, ids)
	if err != nil {
		return // 名称解析失败不影响主数据：宁可少一个昵称，也不因此让列表 500
	}
	for i := range views {
		views[i].OwnerName = names[int64(views[i].OwnerID)]
	}
}
