package partner

import (
	"strconv"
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

// List GET /partners
func (h *Handler) List(c *gin.Context) {
	page, size := response.ParsePage(c)
	filters := map[string]any{}
	if v := c.Query("roles"); v != "" {
		filters["roles"] = v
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

// Get GET /partners/:id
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

// Create POST /partners
func (h *Handler) Create(c *gin.Context) { h.save(c, 0) }

// Update PUT /partners/:id
func (h *Handler) Update(c *gin.Context) {
	if id, ok := paramID(c); ok {
		h.save(c, id)
	}
}

// Delete DELETE /partners/:id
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

// DeleteBatch DELETE /partners?ids=1,2,3
func (h *Handler) DeleteBatch(c *gin.Context) {
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	respond(c, nil, h.svc.Delete(c.Request.Context(), ids))
}

// ---- 协议价 ----

func queryID(c *gin.Context, key string) idgen.ID {
	id, err := idgen.Parse(c.Query(key))
	if err != nil {
		return 0
	}
	return id
}

// ListPrices GET /partner-prices?partnerId=&goodsId=&keyword=&qtyMilli=&onDate=
// qtyMilli / onDate 可选：给出时只返回数量达到阶梯且有效期覆盖该日期的记录，
// 按 min_qty_milli 降序，第一条即最优价。
func (h *Handler) ListPrices(c *gin.Context) {
	q := PriceQuery{
		PartnerID: queryID(c, "partnerId"),
		GoodsID:   queryID(c, "goodsId"),
		Keyword:   strings.TrimSpace(c.Query("keyword")),
	}
	if v := strings.TrimSpace(c.Query("qtyMilli")); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			response.Fail(c, response.BadRequest("error.bad_request").WithMsg("qtyMilli 应为非负整数"))
			return
		}
		q.QtyMilli = &n
	}
	if v := strings.TrimSpace(c.Query("onDate")); v != "" {
		d, err := ParsePriceDate(v)
		if err != nil {
			response.Fail(c, response.BadRequest("error.bad_request").WithMsg("onDate 格式应为 YYYY-MM-DD"))
			return
		}
		q.OnDate = d
	}
	list, err := h.svc.ListPrices(c.Request.Context(), q)
	respond(c, list, err)
}

// SavePrice POST /partner-prices
func (h *Handler) SavePrice(c *gin.Context) {
	var f PriceForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.SavePrice(c.Request.Context(), f)
	respond(c, v, err)
}

// DeletePrice DELETE /partner-prices/:id
func (h *Handler) DeletePrice(c *gin.Context) {
	if id, ok := paramID(c); ok {
		respond(c, gin.H{"deleted": true}, h.svc.DeletePrice(c.Request.Context(), id))
	}
}

// ---- 地址 ----

// ListAddrs GET /partner-addrs?partnerId=
func (h *Handler) ListAddrs(c *gin.Context) {
	list, err := h.svc.ListAddrs(c.Request.Context(), queryID(c, "partnerId"))
	respond(c, list, err)
}

func (h *Handler) saveAddr(c *gin.Context, id idgen.ID) {
	var f AddrForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.SaveAddr(c.Request.Context(), id, f)
	respond(c, v, err)
}

// CreateAddr POST /partner-addrs
func (h *Handler) CreateAddr(c *gin.Context) { h.saveAddr(c, 0) }

// UpdateAddr PUT /partner-addrs/:id
func (h *Handler) UpdateAddr(c *gin.Context) {
	if id, ok := paramID(c); ok {
		h.saveAddr(c, id)
	}
}

// DeleteAddr DELETE /partner-addrs/:id
func (h *Handler) DeleteAddr(c *gin.Context) {
	if id, ok := paramID(c); ok {
		respond(c, gin.H{"deleted": true}, h.svc.DeleteAddr(c.Request.Context(), id))
	}
}
