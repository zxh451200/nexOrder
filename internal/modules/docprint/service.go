package docprint

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// Service 是模板与打印留痕的业务层。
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

// Spec 把模板变成渲染要用的版式（含纸张与边距换算）。
func (t *PrintTemplate) Spec() (*Spec, error) {
	els, err := ParseElements(t.Elements)
	if err != nil {
		return nil, badReq(err.Error())
	}
	meta, ok := Meta(t.DocType)
	if !ok {
		return nil, badReq("模板绑定的单据类型 " + t.DocType + " 不支持打印")
	}
	pageW, pageH := PageSize(t.PageSize, t.Orientation)
	m := Margins{Top: float64(t.MarginTopMM), Bottom: float64(t.MarginBottomMM), Left: float64(t.MarginLeftMM), Right: float64(t.MarginRightMM)}.clamp(pageW, pageH)
	if err := ValidateElements(els, meta, pageW, pageH, m); err != nil {
		return nil, badReq(err.Error())
	}
	return &Spec{
		DocType: t.DocType, Title: t.Name,
		PageW: pageW, PageH: pageH, Margins: m,
		HeaderText: t.HeaderText, FooterText: t.FooterText,
		Elements: els,
	}, nil
}

func (t *PrintTemplate) toView() TemplateView {
	v := TemplateView{
		ID: t.ID, Code: t.Code, Name: t.Name, DocType: t.DocType,
		PageSize: t.PageSize, Orientation: t.Orientation,
		MarginTopMM: t.MarginTopMM, MarginBottomMM: t.MarginBottomMM,
		MarginLeftMM: t.MarginLeftMM, MarginRightMM: t.MarginRightMM,
		HeaderText: t.HeaderText, FooterText: t.FooterText, ShowLogo: t.ShowLogo,
		Enabled: t.Enabled, Remark: t.Remark,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
	if meta, ok := Meta(t.DocType); ok {
		v.DocTitle = meta.Title
	}
	if s := strings.TrimSpace(t.Elements); s != "" && json.Valid([]byte(s)) {
		v.Elements = json.RawMessage(s)
	} else {
		v.Elements = json.RawMessage("[]")
	}
	return v
}

// normalize 收口默认值并校验模板本身（不含元素级校验，元素要有 docType 才能查）。
func (f TemplateForm) apply(t *PrintTemplate) error {
	t.Code = strings.TrimSpace(f.Code)
	t.Name = strings.TrimSpace(f.Name)
	t.DocType = strings.TrimSpace(f.DocType)
	t.PageSize = strings.ToUpper(strings.TrimSpace(f.PageSize))
	if t.PageSize == "" {
		t.PageSize = "A4"
	}
	t.Orientation = strings.ToLower(strings.TrimSpace(f.Orientation))
	if t.Orientation == "" {
		t.Orientation = "portrait"
	}
	if t.Orientation != "portrait" && t.Orientation != "landscape" {
		return badReq("方向只支持 portrait 或 landscape")
	}
	switch t.PageSize {
	case "A3", "A4", "A5", "LETTER":
	default:
		if _, _, ok := customPageSize(t.PageSize); !ok {
			return badReq("纸张只支持 A3 / A4 / A5 / LETTER，或宽x高（毫米，如 100x60）")
		}
	}
	t.MarginTopMM = clampMM(f.MarginTopMM, 10)
	t.MarginBottomMM = clampMM(f.MarginBottomMM, 10)
	t.MarginLeftMM = clampMM(f.MarginLeftMM, 10)
	t.MarginRightMM = clampMM(f.MarginRightMM, 10)
	t.HeaderText = f.HeaderText
	t.FooterText = f.FooterText
	t.ShowLogo = f.ShowLogo
	t.Remark = f.Remark
	if f.Enabled != nil {
		t.Enabled = *f.Enabled
	}
	els := strings.TrimSpace(string(f.Elements))
	if els == "" || els == "null" {
		els = "[]"
	}
	if !json.Valid([]byte(els)) {
		return badReq("elements 必须是合法的 JSON 数组")
	}
	var probe []Element
	if err := json.Unmarshal([]byte(els), &probe); err != nil {
		return badReq("elements 必须是元素对象组成的数组：" + err.Error())
	}
	t.Elements = els
	if len(probe) > maxElements {
		return badReq(fmt.Sprintf("元素数量 %d 超过上限 %d", len(probe), maxElements))
	}
	return nil
}

// clampMM 把页边距限制在 0~50mm：负数会让坐标算出纸外，过大则版心为 0。
func clampMM(v, def int) int {
	if v < 0 {
		return 0
	}
	if v == 0 {
		return def
	}
	if v > 50 {
		return 50
	}
	return v
}

// ValidateForm 在落库前把元素与单据字段注册表对一遍：
// 存一个引用了不存在字段的模板，等到打印那天才报错，等于把故障留到客户面前。
func ValidateForm(f TemplateForm) error {
	var t PrintTemplate
	if err := f.apply(&t); err != nil {
		return err
	}
	_, err := t.Spec()
	return err
}

func (s *Service) getTemplate(ctx context.Context, id idgen.ID) (*PrintTemplate, error) {
	var m PrintTemplate
	err := s.db.WithContext(ctx).First(&m, "id = ?", int64(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found").WithMsg("打印模板不存在")
	}
	return &m, err
}

// ListTemplates 分页列模板。
func (s *Service) ListTemplates(ctx context.Context, q TemplateQuery) ([]TemplateView, int64, error) {
	base := s.db.WithContext(ctx).Model(&PrintTemplate{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		base = base.Where("(code LIKE ? OR name LIKE ?)", like, like)
	}
	for col, v := range q.Filters {
		base = base.Where(col+" = ?", v)
	}
	base = base.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []PrintTemplate
	if err := base.Order("id DESC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]TemplateView, len(rows))
	for i := range rows {
		out[i] = rows[i].toView()
	}
	return out, total, nil
}

// GetTemplate 取模板详情。
func (s *Service) GetTemplate(ctx context.Context, id idgen.ID) (*TemplateView, error) {
	m, err := s.getTemplate(ctx, id)
	if err != nil {
		return nil, err
	}
	v := m.toView()
	return &v, nil
}

// SaveTemplate 新增（id 为 0）或修改模板。
func (s *Service) SaveTemplate(ctx context.Context, id idgen.ID, f TemplateForm) (*TemplateView, error) {
	var cur PrintTemplate
	if id != 0 {
		m, err := s.getTemplate(ctx, id)
		if err != nil {
			return nil, err
		}
		cur = *m
	}
	if err := f.apply(&cur); err != nil {
		return nil, err
	}
	if id == 0 {
		cur.Enabled = true
		if f.Enabled != nil {
			cur.Enabled = *f.Enabled
		}
	}
	if _, ok := Meta(cur.DocType); !ok {
		return nil, badReq("不支持打印的单据类型：" + cur.DocType)
	}
	if _, err := cur.Spec(); err != nil { // 元素与字段注册表对齐后才允许入库
		return nil, err
	}
	var dup int64
	if err := s.db.WithContext(ctx).Model(&PrintTemplate{}).
		Where("code = ? AND id <> ?", cur.Code, int64(id)).Count(&dup).Error; err != nil {
		return nil, err
	}
	if dup > 0 {
		return nil, response.Conflict("error.conflict").WithMsg("模板编码已存在：" + cur.Code)
	}
	db := s.db.WithContext(ctx)
	if id == 0 {
		if err := db.Create(&cur).Error; err != nil {
			return nil, err
		}
	} else if err := db.Save(&cur).Error; err != nil {
		return nil, err
	}
	v := cur.toView()
	return &v, nil
}

// DeleteTemplates 软删模板（已打过的单据靠 biz_print_log 留痕，不靠模板活着）。
func (s *Service) DeleteTemplates(ctx context.Context, ids []idgen.ID) error {
	if len(ids) == 0 {
		return nil
	}
	return s.db.WithContext(ctx).Where("id IN ?", ids64(ids)).Delete(&PrintTemplate{}).Error
}

// FindTemplate 按 id 或编码取启用模板：打印时两者都允许，前端只选一个时另一个留空。
func (s *Service) FindTemplate(ctx context.Context, id idgen.ID, code string) (*PrintTemplate, error) {
	var t PrintTemplate
	q := s.db.WithContext(ctx)
	switch {
	case id != 0:
		q = q.Where("id = ?", int64(id))
	case strings.TrimSpace(code) != "":
		q = q.Where("code = ?", strings.TrimSpace(code))
	default:
		return nil, badReq("要打印必须给出模板（templateId 或 templateCode）")
	}
	if err := q.First(&t).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, response.NotFound("error.not_found").WithMsg("打印模板不存在或已停用")
		}
		return nil, err
	}
	if !t.Enabled {
		return nil, badReq("模板 " + t.Code + " 已停用，请先启用或换一个")
	}
	return &t, nil
}

// AddLog 写一条打印留痕。fileID 为 0 表示产物没进文件库（例如只出流不落盘的试印）。
func (s *Service) AddLog(ctx context.Context, l *PrintLog) error {
	if l.PrintedAt.IsZero() {
		l.PrintedAt = time.Now()
	}
	if l.Copies <= 0 {
		l.Copies = 1
	}
	return s.db.WithContext(ctx).Create(l).Error
}

// ListLogs 分页查打印留痕。
func (s *Service) ListLogs(ctx context.Context, q LogQuery) ([]LogView, int64, error) {
	base := s.db.WithContext(ctx).Model(&PrintLog{})
	if q.DocType != "" {
		base = base.Where("doc_type = ?", q.DocType)
	}
	if q.DocID != 0 {
		base = base.Where("doc_id = ?", q.DocID)
	}
	if q.TemplateCode != "" {
		base = base.Where("template_code = ?", q.TemplateCode)
	}
	if !q.From.IsZero() {
		base = base.Where("printed_at >= ?", q.From)
	}
	if !q.To.IsZero() {
		base = base.Where("printed_at <= ?", q.To)
	}
	base = base.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []PrintLog
	if err := base.Order("printed_at DESC, id DESC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]LogView, len(rows))
	for i, r := range rows {
		out[i] = LogView{
			ID: r.ID, DocType: r.DocType, DocID: r.DocID, DocCode: r.DocCode,
			TemplateCode: r.TemplateCode, OperatorID: r.OperatorID, Copies: r.Copies,
			FileID: r.FileID, PrintedAt: r.PrintedAt, Remark: r.Remark,
		}
	}
	return out, total, nil
}

// GetLog 取一条留痕（下载产物时要按它找回文件）。
func (s *Service) GetLog(ctx context.Context, id idgen.ID) (*PrintLog, error) {
	var l PrintLog
	err := s.db.WithContext(ctx).First(&l, "id = ?", int64(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found").WithMsg("打印记录不存在")
	}
	return &l, err
}

// likeArg 转义 LIKE 通配符（和主数据模块同一口径）。
func likeArg(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(s) + "%"
}

// DocTypesView 是设计器要的「可打印单据 + 每类单据的字段」。
type DocTypesView struct {
	DocType string      `json:"docType"`
	Title   string      `json:"title"`
	Fields  []FieldView `json:"fields"`
	Formats []string    `json:"formats"`
}

// DocTypes 列出可打印单据（供前端填坐标前选字段）。
func DocTypes() []DocTypesView {
	metas := Metas()
	out := make([]DocTypesView, 0, len(metas))
	for _, m := range metas {
		out = append(out, DocTypesView{DocType: m.DocType, Title: m.Title, Fields: m.Fields, Formats: FormatNames()})
	}
	return out
}
