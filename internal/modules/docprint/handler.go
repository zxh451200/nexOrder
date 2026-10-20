package docprint

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"nextorder--git/core/auth"
	"nextorder--git/core/config"
	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// Handler 是打印的 HTTP 层：解析参数、调服务、写留痕、出 PDF。
type Handler struct {
	svc *Service
	ds  *DataSource
	art *Artifacts
	cfg *config.Config
	log *zap.Logger
}

func NewHandler(svc *Service, ds *DataSource, art *Artifacts, cfg *config.Config, log *zap.Logger) *Handler {
	return &Handler{svc: svc, ds: ds, art: art, cfg: cfg, log: log}
}

func paramID(c *gin.Context) (idgen.ID, bool) {
	id, err := idgen.Parse(c.Param("id"))
	if err != nil || id == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return 0, false
	}
	return id, true
}

func operator(c *gin.Context) (idgen.ID, string) {
	if cl := auth.ClaimsFrom(c); cl != nil {
		return cl.UserID, cl.Username
	}
	return 0, ""
}

// ListTemplates GET /docprint/templates
func (h *Handler) ListTemplates(c *gin.Context) {
	page, size := response.ParsePage(c)
	filters := map[string]any{}
	if v := strings.TrimSpace(c.Query("docType")); v != "" {
		filters["doc_type"] = v
	}
	if v := c.Query("enabled"); v != "" {
		filters["enabled"] = v == "1" || strings.EqualFold(v, "true")
	}
	q := TemplateQuery{Keyword: strings.TrimSpace(c.Query("keyword")), Filters: filters, Page: page, PageSize: size}
	list, total, err := h.svc.ListTemplates(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// GetTemplate GET /docprint/templates/:id
func (h *Handler) GetTemplate(c *gin.Context) {
	if id, ok := paramID(c); ok {
		v, err := h.svc.GetTemplate(c.Request.Context(), id)
		if err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, v)
	}
}

func (h *Handler) saveTemplate(c *gin.Context, id idgen.ID) {
	var f TemplateForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.SaveTemplate(c.Request.Context(), id, f)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, v)
}

// CreateTemplate POST /docprint/templates
func (h *Handler) CreateTemplate(c *gin.Context) { h.saveTemplate(c, 0) }

// UpdateTemplate PUT /docprint/templates/:id
func (h *Handler) UpdateTemplate(c *gin.Context) {
	if id, ok := paramID(c); ok {
		h.saveTemplate(c, id)
	}
}

// DeleteTemplate DELETE /docprint/templates/:id
func (h *Handler) DeleteTemplate(c *gin.Context) {
	if id, ok := paramID(c); ok {
		if err := h.svc.DeleteTemplates(c.Request.Context(), []idgen.ID{id}); err != nil {
			response.Fail(c, err)
			return
		}
		response.OK(c, nil)
	}
}

// DocTypes GET /docprint/doc-types —— 可打印单据与其字段（设计器用）。
func (h *Handler) DocTypes(c *gin.Context) { response.OK(c, DocTypes()) }

// Render POST /docprint/render —— 同步出一张 PDF。
//
// 返回体是 PDF 本身（不是 JSON 包一层 base64）：浏览器打印框、curl 落盘都能直接吃。
// preview=true 时只出文件、不写留痕，给设计器当实时预览用。
func (h *Handler) Render(c *gin.Context) {
	var req RenderRequest
	if !response.BindJSON(c, &req) {
		return
	}
	if req.Copies <= 0 {
		req.Copies = 1
	}
	if req.Copies > 20 {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("单次打印份数不超过 20"))
		return
	}
	t, err := h.svc.FindTemplate(c.Request.Context(), req.TemplateID, "")
	if err != nil {
		response.Fail(c, err)
		return
	}
	if strings.TrimSpace(req.DocType) != "" && req.DocType != t.DocType {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg(
			fmt.Sprintf("模板 %s 绑定的是 %s，不能拿去打印 %s", t.Code, t.DocType, req.DocType)))
		return
	}
	if req.DocID == 0 {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("要打印必须给出单据 ID"))
		return
	}
	spec, err := t.Spec()
	if err != nil {
		response.Fail(c, err)
		return
	}
	spec.Copies = req.Copies
	doc, err := h.ds.Load(c.Request.Context(), spec.DocType, int64(req.DocID))
	if err != nil {
		response.Fail(c, err)
		return
	}
	body, err := h.renderPDF(spec, doc)
	if err != nil {
		h.failRender(c, err)
		return
	}

	userID, username := operator(c)
	var fileID idgen.ID
	if !req.Preview {
		name := fmt.Sprintf("%s-%s.pdf", t.DocType, doc.Main["code"].Text())
		fileID, err = h.art.PutPDF(c.Request.Context(), name, body, username)
		if err != nil {
			response.Fail(c, err)
			return
		}
		if err := h.svc.AddLog(c.Request.Context(), &PrintLog{
			DocType: t.DocType, DocID: req.DocID, DocCode: doc.Main["code"].Text(),
			TemplateCode: t.Code, OperatorID: userID, Copies: req.Copies,
			FileID: fileID, PrintedAt: time.Now(),
			Remark: fmt.Sprintf("同步打印，产物文件 %s", fileID),
		}); err != nil {
			h.log.Error("docprint: 写打印留痕失败", zap.Error(err))
			response.Fail(c, err)
			return
		}
	}
	servePDF(c, body, fmt.Sprintf("%s-%s.pdf", t.DocType, sanitizeName(doc.Main["code"].Text())))
}

// servePDF 输出二进制。框架的统一响应是 JSON，这一条是刻意的例外：打印件的消费者是打印机与人。
func servePDF(c *gin.Context, body []byte, name string) {
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", `inline; filename="`+name+`"`)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/pdf", body)
}

// renderPDF 解析字体并渲染。字体缺失的错误一路原样抛出，让调用方看到「该设哪个环境变量」。
func (h *Handler) renderPDF(spec *Spec, doc *Doc) ([]byte, error) {
	path, err := FontPath(h.cfg)
	if err != nil {
		return nil, err
	}
	return NewRenderer(path).Render(spec, doc)
}

func (h *Handler) failRender(c *gin.Context, err error) {
	if isNoFont(err) {
		// 503：这是部署缺配置，不是用户请求写错了，重试的语义也不同
		response.Fail(c, response.Unavailable("error.unavailable").WithMsg(err.Error()))
		return
	}
	response.Fail(c, err)
}

// Logs GET /docprint/logs —— 打印留痕。
func (h *Handler) Logs(c *gin.Context) {
	page, size := response.ParsePage(c)
	q := LogQuery{Page: page, PageSize: size, TemplateCode: strings.TrimSpace(c.Query("templateCode")), DocType: strings.TrimSpace(c.Query("docType"))}
	if v := c.Query("docId"); v != "" {
		id, err := idOf(v)
		if err != nil {
			response.Fail(c, response.BadRequest("error.bad_request"))
			return
		}
		q.DocID = id
	}
	if v := c.Query("from"); v != "" {
		t, err := parseAPITime(v)
		if err != nil {
			response.Fail(c, response.BadRequest("error.bad_request"))
			return
		}
		q.From = t
	}
	if v := c.Query("to"); v != "" {
		t, err := parseAPITime(v)
		if err != nil {
			response.Fail(c, response.BadRequest("error.bad_request"))
			return
		}
		q.To = t
	}
	list, total, err := h.svc.ListLogs(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// LogFile GET /docprint/logs/:id/file —— 按留痕取回当次打印的 PDF（重印必须能拿出原件）。
func (h *Handler) LogFile(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	l, err := h.svc.GetLog(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if l.FileID == 0 {
		response.Fail(c, response.NotFound("error.not_found").WithMsg("这条打印记录没有保存产物文件"))
		return
	}
	rc, name, _, err := h.art.Open(c.Request.Context(), l.FileID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	defer rc.Close()
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", `inline; filename="`+sanitizeName(name)+`"`)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, rc)
}

// validateTemplate POST /docprint/validate —— 设计器保存前的元素校验（不落库）。
func (h *Handler) validateTemplate(c *gin.Context) {
	var f TemplateForm
	if !response.BindJSON(c, &f) {
		return
	}
	if err := ValidateForm(f); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"valid": true})
}
