package goods

import (
	"strings"

	"github.com/gin-gonic/gin"

	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// Handler 是 HTTP 层，只做参数解析和响应。
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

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

// List GET /goodses
func (h *Handler) List(c *gin.Context) {
	page, size := response.ParsePage(c)
	filters := map[string]any{}
	if v := c.Query("unit"); v != "" {
		filters["unit"] = v
	}
	if v := c.Query("categoryId"); v != "" {
		id, err := idgen.Parse(v)
		if err != nil {
			response.Fail(c, response.BadRequest("error.bad_request"))
			return
		}
		filters["category_id"] = int64(id)
	}
	if v := c.Query("costMethod"); v != "" {
		filters["cost_method"] = v
	}
	if v := c.Query("status"); v != "" {
		filters["status"] = v
	}
	q := ListQuery{Keyword: strings.TrimSpace(c.Query("keyword")), Filters: filters, Page: page, PageSize: size}
	list, total, err := h.svc.List(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// Get GET /goodses/:id
func (h *Handler) Get(c *gin.Context) {
	if id, ok := paramID(c); ok {
		v, err := h.svc.Get(c.Request.Context(), id)
		respond(c, v, err)
	}
}

func (h *Handler) save(c *gin.Context, id idgen.ID) {
	var f Form
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.Save(c.Request.Context(), id, f)
	respond(c, v, err)
}

// Create POST /goodses
func (h *Handler) Create(c *gin.Context) { h.save(c, 0) }

// Update PUT /goodses/:id
func (h *Handler) Update(c *gin.Context) {
	if id, ok := paramID(c); ok {
		h.save(c, id)
	}
}

// Delete DELETE /goodses/:id
func (h *Handler) Delete(c *gin.Context) {
	if id, ok := paramID(c); ok {
		respond(c, nil, h.svc.Delete(c.Request.Context(), []idgen.ID{id}))
	}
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

// DeleteBatch DELETE /goodses?ids=1,2,3
func (h *Handler) DeleteBatch(c *gin.Context) {
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	respond(c, nil, h.svc.Delete(c.Request.Context(), ids))
}

// ---- 规格 ----

// ListSKUs GET /goods-skus?goodsId=&keyword=&enabled=1
func (h *Handler) ListSKUs(c *gin.Context) {
	goodsID, _ := idgen.Parse(c.Query("goodsId"))
	enabled := c.Query("enabled") == "1"
	list, err := h.svc.ListSKUs(c.Request.Context(), goodsID, strings.TrimSpace(c.Query("keyword")), enabled)
	respond(c, list, err)
}

func (h *Handler) saveSKU(c *gin.Context, id idgen.ID) {
	var f SKUForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.SaveSKU(c.Request.Context(), id, f)
	respond(c, v, err)
}

// CreateSKU POST /goods-skus
func (h *Handler) CreateSKU(c *gin.Context) { h.saveSKU(c, 0) }

// UpdateSKU PUT /goods-skus/:id
func (h *Handler) UpdateSKU(c *gin.Context) {
	if id, ok := paramID(c); ok {
		h.saveSKU(c, id)
	}
}

// DeleteSKU DELETE /goods-skus/:id
func (h *Handler) DeleteSKU(c *gin.Context) {
	if id, ok := paramID(c); ok {
		respond(c, gin.H{"deleted": true}, h.svc.DeleteSKU(c.Request.Context(), id))
	}
}
