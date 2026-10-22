package voucher

import (
	"strings"

	"github.com/gin-gonic/gin"

	"nextorder--git/core/auth"
	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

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
	out := make([]idgen.ID, 0, len(list))
	for _, s := range list {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		id, err := idgen.Parse(s)
		if err != nil {
			return nil, false
		}
		out = append(out, id)
	}
	return out, true
}

func (h *Handler) CreateManual(c *gin.Context) {
	var f ManualForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.CreateManual(c.Request.Context(), f)
	respond(c, v, err)
}

func (h *Handler) UpdateManual(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var f ManualForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.UpdateManual(c.Request.Context(), id, f)
	respond(c, v, err)
}

func (h *Handler) Act(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := paramID(c)
		if !ok {
			return
		}
		v, err := h.svc.Act(c.Request.Context(), id, action)
		respond(c, v, err)
	}
}

func (h *Handler) List(c *gin.Context) {
	page, size := response.ParsePage(c)
	list, total, err := h.svc.List(c.Request.Context(), ListQuery{
		Keyword: c.Query("keyword"), Status: c.Query("status"), SourceType: c.Query("sourceType"),
		From: c.Query("from"), To: c.Query("to"), Page: page, PageSize: size,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

func (h *Handler) Get(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.Get(c.Request.Context(), id)
	respond(c, v, err)
}

func (h *Handler) Generate(c *gin.Context) {
	var f GenerateForm
	if !response.BindJSON(c, &f) {
		return
	}
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	v, err := h.svc.Generate(c.Request.Context(), f, sc)
	respond(c, v, err)
}

func (h *Handler) Delete(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	respond(c, nil, h.svc.Delete(c.Request.Context(), []idgen.ID{id}))
}

func (h *Handler) DeleteBatch(c *gin.Context) {
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	respond(c, nil, h.svc.Delete(c.Request.Context(), ids))
}

func (h *Handler) Export(c *gin.Context) {
	var f ExportForm
	if !response.BindJSON(c, &f) {
		return
	}
	data, name, err := h.svc.ExportCSV(c.Request.Context(), f.IDs)
	if err != nil {
		response.Fail(c, err)
		return
	}
	c.Header("Content-Disposition", "attachment; filename="+name)
	c.Data(200, "text/csv; charset=utf-8", data)
}
