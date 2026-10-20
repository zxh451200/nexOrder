package flow

import (
	"strings"

	"github.com/gin-gonic/gin"

	"nextorder--git/core/auth"
	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// Handler 是 HTTP 层：解析身份与数据范围，然后交给 Service。
// 审批的合法性（任务属不属于我、这一级能不能批、状态能不能推进）全在 Service 里，
// 因为定时提醒、异步任务也会调用同一套逻辑。
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) actor(c *gin.Context) (Actor, bool) {
	cl := auth.ClaimsFrom(c)
	if cl == nil {
		response.Fail(c, response.Unauthorized("error.unauthorized"))
		return Actor{}, false
	}
	tid, err := ctxTenant(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return Actor{}, false
	}
	sc, err := datascope.FromClaims(c.Request.Context(), h.svc.DB(), cl)
	if err != nil {
		response.Fail(c, err)
		return Actor{}, false
	}
	return Actor{UserID: cl.UserID, Username: cl.Username, TenantID: tid, Scope: sc}, true
}

func paramID(c *gin.Context) (idgen.ID, bool) {
	id, err := idgen.Parse(c.Param("id"))
	if err != nil || id == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return 0, false
	}
	return id, true
}

func respond(c *gin.Context, data any, err error) {
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, data)
}

func (h *Handler) listQuery(c *gin.Context) ListQuery {
	page, size := response.ParsePage(c)
	q := ListQuery{Keyword: strings.TrimSpace(c.Query("keyword")), Status: strings.TrimSpace(c.Query("status")),
		DocType: strings.TrimSpace(c.Query("docType")), Page: page, Size: size}
	if v := strings.TrimSpace(c.Query("docId")); v != "" {
		if id, err := idgen.Parse(v); err == nil {
			q.DocID = id
		}
	}
	// mine / all：默认只看自己的；all 需要 flow:all 权限（路由上已卡），且仍按数据范围裁剪
	q.All = strings.TrimSpace(c.Query("scope")) == "all"
	q.Mine = !q.All
	return q
}

// ---- 流程定义 ----

func (h *Handler) FlowList(c *gin.Context) {
	list, total, err := h.svc.ListFlows(c.Request.Context(), h.listQuery(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	page, size := response.ParsePage(c)
	response.Page(c, list, total, page, size)
}

func (h *Handler) FlowGet(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.GetFlow(c.Request.Context(), id)
	respond(c, v, err)
}

func (h *Handler) FlowCreate(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	var f FlowForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.SaveFlow(c.Request.Context(), ac, 0, f)
	respond(c, v, err)
}

func (h *Handler) FlowUpdate(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	id, ok := paramID(c)
	if !ok {
		return
	}
	var f FlowForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.SaveFlow(c.Request.Context(), ac, id, f)
	respond(c, v, err)
}

func (h *Handler) FlowDelete(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	respond(c, nil, h.svc.DeleteFlow(c.Request.Context(), id))
}

// FlowDocTypes GET /flow/doc-types：本模块认识的单据类型（前端下拉用，取值来自代码常量表）。
func (h *Handler) FlowDocTypes(c *gin.Context) {
	response.OK(c, gin.H{"docTypes": DocTypes()})
}

// ---- 提交与裁决 ----

func (h *Handler) Submit(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	var f SubmitForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.Submit(c.Request.Context(), ac, strings.TrimSpace(f.DocType), f.DocID)
	respond(c, v, err)
}

func (h *Handler) Decide(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	id, ok := paramID(c)
	if !ok {
		return
	}
	var f DecideForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.Decide(c.Request.Context(), ac, id, f.Approve, f.Comment)
	respond(c, v, err)
}

// ---- 查询 ----

func (h *Handler) MyTasks(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	list, total, err := h.svc.ListTasks(c.Request.Context(), ac, h.listQuery(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	page, size := response.ParsePage(c)
	response.Page(c, list, total, page, size)
}

func (h *Handler) MyDocs(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	q := h.listQuery(c)
	list, total, err := h.svc.ListMyDocs(c.Request.Context(), ac, q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, q.Page, q.Size)
}

func (h *Handler) Trace(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.Trace(c.Request.Context(), ac, strings.TrimSpace(c.Query("docType")), id)
	respond(c, v, err)
}

// Required 只读接口：给 sales/purchase 那边判断「这张单要不要走审批」。
// 它是无副作用的，所以不需要 flow:submit 之类的权限，登录 + flow:list 即可。
func (h *Handler) Required(c *gin.Context) {
	amount := int64(0)
	if v := strings.TrimSpace(c.Query("amountCent")); v != "" {
		n, err := parseInt64(v)
		if err != nil {
			response.Fail(c, response.BadRequest("error.bad_request").WithMsg("amountCent 必须是整数分"))
			return
		}
		amount = n
	} else if v := strings.TrimSpace(c.Query("amount")); v != "" {
		// 允许按「元」传（两位小数），换算成整数分后才进业务，不留浮点中间量
		n, err := yuanToCent(v)
		if err != nil {
			response.Fail(c, response.BadRequest("error.bad_request").WithMsg("amount 格式不对"))
			return
		}
		amount = n
	}
	v, err := h.svc.Required(c.Request.Context(), strings.TrimSpace(c.Query("docType")), amount)
	respond(c, v, err)
}

// ---- 转签 / 加签 / 撤回 ----

// Transfer POST /flow/tasks/:id/transfer
func (h *Handler) Transfer(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	id, ok := paramID(c)
	if !ok {
		return
	}
	var f TransferForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.Transfer(c.Request.Context(), ac, id, f.ToUserID, f.Comment)
	respond(c, v, err)
}

// AddSign POST /flow/tasks/:id/add-sign
func (h *Handler) AddSign(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	id, ok := paramID(c)
	if !ok {
		return
	}
	var f AddSignForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.AddSign(c.Request.Context(), ac, id, f.UserID, f.Comment)
	respond(c, v, err)
}

// Withdraw POST /flow/docs/:docType/:docId/withdraw
func (h *Handler) Withdraw(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	docID, err := idgen.Parse(c.Param("docId"))
	if err != nil || docID == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	status, err := h.svc.Withdraw(c.Request.Context(), ac, c.Param("docType"), docID)
	respond(c, gin.H{"status": status}, err)
}
