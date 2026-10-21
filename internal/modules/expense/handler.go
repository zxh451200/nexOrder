package expense

import (
	"strings"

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
	sc, err := datascope.FromClaims(c.Request.Context(), h.svc.db, auth.ClaimsFrom(c))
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

// List GET /expenses
func (h *Handler) List(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	page, size := response.ParsePage(c)
	list, total, err := h.svc.List(c.Request.Context(), ListQuery{
		Keyword: strings.TrimSpace(c.Query("keyword")),
		Kind:    strings.TrimSpace(c.Query("kind")),
		Status:  strings.TrimSpace(c.Query("status")),
		Page:    page, PageSize: size,
	}, sc)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// Get GET /expenses/:id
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

// Create POST /expenses
func (h *Handler) Create(c *gin.Context) { h.save(c, 0) }

// Update PUT /expenses/:id
func (h *Handler) Update(c *gin.Context) {
	if id, ok := paramID(c); ok {
		h.save(c, id)
	}
}

// Delete DELETE /expenses/:id
func (h *Handler) Delete(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	if id, ok := paramID(c); ok {
		respond(c, gin.H{"deleted": true}, h.svc.Delete(c.Request.Context(), id, sc))
	}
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
