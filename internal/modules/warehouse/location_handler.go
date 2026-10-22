package warehouse

import (
	"strings"

	"github.com/gin-gonic/gin"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// 本文件是库位的 HTTP 层；复用 handler.go 的 paramID / respond / parseIDs。

// ListLocations GET /warehouse-locations?warehouseId=&keyword=&status=&page=&pageSize=
func (h *Handler) ListLocations(c *gin.Context) {
	page, size := response.ParsePage(c)
	q := LocationQuery{
		Keyword:  strings.TrimSpace(c.Query("keyword")),
		Status:   strings.TrimSpace(c.Query("status")),
		Page:     page,
		PageSize: size,
	}
	if v := strings.TrimSpace(c.Query("warehouseId")); v != "" {
		id, err := idgen.Parse(v)
		if err != nil {
			response.Fail(c, response.BadRequest("error.bad_request"))
			return
		}
		q.WarehouseID = id
	}
	list, total, err := h.svc.ListLocations(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// GetLocation GET /warehouse-locations/:id
func (h *Handler) GetLocation(c *gin.Context) {
	if id, ok := paramID(c); ok {
		v, err := h.svc.GetLocation(c.Request.Context(), id)
		respond(c, v, err)
	}
}

func (h *Handler) saveLocation(c *gin.Context, id idgen.ID) {
	var f LocationForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.SaveLocation(c.Request.Context(), id, f)
	respond(c, v, err)
}

// CreateLocation POST /warehouse-locations
func (h *Handler) CreateLocation(c *gin.Context) { h.saveLocation(c, 0) }

// UpdateLocation PUT /warehouse-locations/:id
func (h *Handler) UpdateLocation(c *gin.Context) {
	if id, ok := paramID(c); ok {
		h.saveLocation(c, id)
	}
}

// DeleteLocation DELETE /warehouse-locations/:id
func (h *Handler) DeleteLocation(c *gin.Context) {
	if id, ok := paramID(c); ok {
		respond(c, nil, h.svc.DeleteLocations(c.Request.Context(), []idgen.ID{id}))
	}
}

// DeleteLocations DELETE /warehouse-locations?ids=1,2,3
func (h *Handler) DeleteLocations(c *gin.Context) {
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	respond(c, nil, h.svc.DeleteLocations(c.Request.Context(), ids))
}
