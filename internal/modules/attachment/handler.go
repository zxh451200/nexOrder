package attachment

import (
	"github.com/gin-gonic/gin"

	"nextorder--git/core/auth"
	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) scope(c *gin.Context) (*datascope.Scope, bool) {
	sc, err := datascope.FromClaims(c.Request.Context(), h.svc.db, auth.ClaimsFrom(c))
	if err != nil {
		response.Fail(c, err)
		return nil, false
	}
	return sc, true
}

// List GET /attachments?docType=&docId=
func (h *Handler) List(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	docID, err := idgen.Parse(c.Query("docId"))
	if err != nil || docID == 0 {
		response.Fail(c, response.BadRequest("attachment.docRequired"))
		return
	}
	list, err := h.svc.List(c.Request.Context(), ListQuery{DocType: c.Query("docType"), DocID: docID}, sc)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, list)
}

// Create POST /attachments
func (h *Handler) Create(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	var f Form
	if !response.BindJSON(c, &f) {
		return
	}
	var uploader idgen.ID
	if cl := auth.ClaimsFrom(c); cl != nil {
		uploader = cl.UserID
	}
	v, err := h.svc.Create(c.Request.Context(), uploader, sc, f)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, v)
}

// Delete DELETE /attachments/:id
func (h *Handler) Delete(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	id, err := idgen.Parse(c.Param("id"))
	if err != nil || id == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id, sc); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true})
}
