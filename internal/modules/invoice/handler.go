package invoice

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"nextorder--git/core/auth"
	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) actor(c *gin.Context) (Actor, bool) {
	cl := auth.ClaimsFrom(c)
	if cl == nil {
		response.Fail(c, response.Unauthorized("error.unauthorized"))
		return Actor{}, false
	}
	return Actor{UserID: cl.UserID, TenantID: int64(cl.TenantID)}, true
}

func (h *Handler) scope(c *gin.Context) (*datascope.Scope, bool) {
	sc, err := datascope.FromClaims(c.Request.Context(), h.svc.DB(), auth.ClaimsFrom(c))
	if err != nil {
		response.Fail(c, err)
		return nil, false
	}
	return sc, true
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

func parseIDs(list []string) ([]idgen.ID, bool) {
	var ids []idgen.ID
	for _, s := range list {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		id, err := idgen.Parse(s)
		if err != nil {
			return nil, false
		}
		ids = append(ids, id)
	}
	return ids, true
}

func queryDate(c *gin.Context, name string) *time.Time {
	v := strings.TrimSpace(c.Query(name))
	if v == "" {
		return nil
	}
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		return nil
	}
	return &t
}

func queryID(c *gin.Context, name string) (idgen.ID, bool) {
	v := strings.TrimSpace(c.Query(name))
	if v == "" {
		return 0, true
	}
	id, err := idgen.Parse(v)
	if err != nil {
		return 0, false
	}
	return id, true
}

// List GET /invoices
func (h *Handler) List(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	partnerID, ok := queryID(c, "partnerId")
	if !ok {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("partnerId 格式不正确"))
		return
	}
	page, size := response.ParsePage(c)
	list, total, err := h.svc.List(c.Request.Context(), ListQuery{
		Keyword:   strings.TrimSpace(c.Query("keyword")),
		Direction: strings.TrimSpace(c.Query("direction")),
		PartnerID: partnerID,
		Status:    strings.TrimSpace(c.Query("status")),
		From:      queryDate(c, "from"),
		To:        queryDate(c, "to"),
		Page:      page,
		PageSize:  size,
	}, sc)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// Get GET /invoices/:id
func (h *Handler) Get(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	if id, ok := paramID(c); ok {
		v, err := h.svc.Get(c.Request.Context(), id, sc)
		respond(c, v, err)
	}
}

// Issue POST /invoices/:id/issue —— 调用开票端口，结果落库后返回最新详情。
func (h *Handler) Issue(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	if id, ok := paramID(c); ok {
		v, err := h.svc.Issue(c.Request.Context(), id, sc)
		respond(c, v, err)
	}
}

// AvailableDocs GET /invoices/available-docs —— 固定路径必须先于 /:id 注册。
func (h *Handler) AvailableDocs(c *gin.Context) {
	partnerID, ok := queryID(c, "partnerId")
	if !ok {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("partnerId 格式不正确"))
		return
	}
	page, size := response.ParsePage(c)
	list, total, err := h.svc.AvailableDocs(c.Request.Context(),
		c.Query("direction"), partnerID, c.Query("keyword"), page, size)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

func (h *Handler) save(c *gin.Context, id idgen.ID) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	var f Form
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.Save(c.Request.Context(), id, f, ac, sc)
	respond(c, v, err)
}

// Create POST /invoices
func (h *Handler) Create(c *gin.Context) { h.save(c, 0) }

// Update PUT /invoices/:id
func (h *Handler) Update(c *gin.Context) {
	if id, ok := paramID(c); ok {
		h.save(c, id)
	}
}

// Delete DELETE /invoices/:id
func (h *Handler) Delete(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	if id, ok := paramID(c); ok {
		respond(c, gin.H{"deleted": true}, h.svc.Delete(c.Request.Context(), []idgen.ID{id}, sc))
	}
}

// BatchDelete DELETE /invoices?ids=a,b
func (h *Handler) BatchDelete(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	respond(c, gin.H{"deleted": true}, h.svc.Delete(c.Request.Context(), ids, sc))
}

// Act 是状态动作，动作名在路由上写死。
func (h *Handler) Act(action docflow.Action) gin.HandlerFunc {
	return func(c *gin.Context) {
		sc, ok := h.scope(c)
		if !ok {
			return
		}
		id, ok := paramID(c)
		if !ok {
			return
		}
		v, err := h.svc.Act(c.Request.Context(), id, action, sc)
		respond(c, v, err)
	}
}

// AddLink POST /invoices/:id/links
func (h *Handler) AddLink(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	id, ok := paramID(c)
	if !ok {
		return
	}
	var f LinkForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.AddLink(c.Request.Context(), id, f, sc)
	respond(c, v, err)
}

// RemoveLink DELETE /invoices/:id/links/:linkId
func (h *Handler) RemoveLink(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	id, ok := paramID(c)
	if !ok {
		return
	}
	linkID, err := idgen.Parse(c.Param("linkId"))
	if err != nil || linkID == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	v, err := h.svc.RemoveLink(c.Request.Context(), id, linkID, sc)
	respond(c, v, err)
}
