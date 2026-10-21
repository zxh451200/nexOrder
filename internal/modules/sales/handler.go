package sales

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

// Handler 是 HTTP 层，只做参数解析、数据范围解析和响应。
// 业务规则（状态机、超退、金额重算）都在 service，不在这里：异步任务不走 HTTP。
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

// scope 解析操作者的数据范围；失败时已经写好响应。
// HTTP 入口必须解析，不能拿 nil：nil 的语义是「不裁剪」，只给内部调用用。
func (h *Handler) scope(c *gin.Context) (*datascope.Scope, bool) {
	sc, err := datascope.FromClaims(c.Request.Context(), h.svc.db, auth.ClaimsFrom(c))
	if err != nil {
		response.Fail(c, err)
		return nil, false
	}
	return sc, true
}

// guard 校验目标单据在操作者范围内；不通过时已写入响应。
// 与「不存在」同返回 403，避免用 404/403 的差异枚举出别人的单据。
func (h *Handler) guard(c *gin.Context, ids ...idgen.ID) bool {
	sc, ok := h.scope(c)
	if !ok {
		return false
	}
	if err := h.svc.CheckIDs(c.Request.Context(), sc, ids...); err != nil {
		response.Fail(c, err)
		return false
	}
	return true
}

func (h *Handler) actor(c *gin.Context) Actor {
	cl := auth.ClaimsFrom(c)
	if cl == nil {
		return Actor{}
	}
	return Actor{UserID: cl.UserID, TenantID: cl.TenantID, Username: cl.Username}
}

// List GET /saleses
func (h *Handler) List(c *gin.Context) {
	page, size := response.ParsePage(c)
	filters := map[string]any{}
	// 允许筛选的列名写死在这里，取值走 ? 占位符：请求不能决定 SQL 里出现哪个列。
	for q, col := range map[string]string{
		"customerId": "customer_id", "warehouseId": "warehouse_id",
		"ownerId": "owner_id", "status": "status", "period": "period",
	} {
		v := c.Query(q)
		if v == "" {
			continue
		}
		if col == "status" || col == "period" {
			filters[col] = v
			continue
		}
		id, err := idgen.Parse(v)
		if err != nil {
			response.Fail(c, response.BadRequest("error.bad_request"))
			return
		}
		filters[col] = int64(id)
	}
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	q := ListQuery{Keyword: strings.TrimSpace(c.Query("keyword")), Filters: filters,
		Scope: sc, Page: page, PageSize: size}
	list, total, err := h.svc.List(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// Get GET /saleses/:id
func (h *Handler) Get(c *gin.Context) {
	if id, ok := paramID(c); ok && h.guard(c, id) {
		v, err := h.svc.Get(c.Request.Context(), id)
		respond(c, v, err)
	}
}

func (h *Handler) save(c *gin.Context, id idgen.ID) {
	var f Form
	if !response.BindJSON(c, &f) {
		return
	}
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	v, err := h.svc.Save(c.Request.Context(), id, f, h.actor(c), sc)
	respond(c, v, err)
}

// Create POST /saleses
func (h *Handler) Create(c *gin.Context) { h.save(c, 0) }

// Update PUT /saleses/:id
func (h *Handler) Update(c *gin.Context) {
	if id, ok := paramID(c); ok && h.guard(c, id) {
		h.save(c, id)
	}
}

// Delete DELETE /saleses/:id
func (h *Handler) Delete(c *gin.Context) {
	if id, ok := paramID(c); ok && h.guard(c, id) {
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

// DeleteBatch DELETE /saleses?ids=1,2,3
func (h *Handler) DeleteBatch(c *gin.Context) {
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	if !h.guard(c, ids...) {
		return
	}
	respond(c, nil, h.svc.Delete(c.Request.Context(), ids))
}

// actionMap 把路由里的动作名映射到 docflow 的动作常量。
// 写死成表：请求里出现的字符串只能是这几个键，非法值直接 400，
// 不允许把路径片段当成状态机输入。
var actionMap = map[string]docflow.Action{
	"submit":    docflow.ActionSubmit,
	"approve":   docflow.ActionApprove,
	"reject":    docflow.ActionReject,
	"unapprove": docflow.ActionUnapprove,
	"void":      docflow.ActionVoid,
	"reverse":   docflow.ActionReverse,
	"finish":    docflow.ActionFinish,
}

// Action POST /saleses/:id/<action>
func (h *Handler) Action(action string) gin.HandlerFunc {
	act, known := actionMap[action]
	return func(c *gin.Context) {
		if !known {
			response.Fail(c, response.BadRequest("error.bad_request"))
			return
		}
		id, ok := paramID(c)
		if !ok || !h.guard(c, id) {
			return
		}
		v, err := h.svc.Action(c.Request.Context(), id, act)
		respond(c, v, err)
	}
}

// PriceHint GET /sales/price-hint?customerId=&goodsId= —— 最近成交价（录单参考）。
func (h *Handler) PriceHint(c *gin.Context) {
	cid, err1 := idgen.Parse(c.Query("customerId"))
	gid, err2 := idgen.Parse(c.Query("goodsId"))
	if err1 != nil || err2 != nil || cid == 0 || gid == 0 {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("需要 customerId 与 goodsId"))
		return
	}
	v, err := h.svc.PriceHint(c.Request.Context(), cid, gid)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, v)
}

// ListReturns GET /sales-returns —— 退货单全局列表（数据范围裁剪）。
func (h *Handler) ListReturns(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	page, size := response.ParsePage(c)
	q := ReturnListQuery{Keyword: c.Query("keyword"), Status: c.Query("status"), Page: page, PageSize: size}
	if v := c.Query("partnerId"); v != "" {
		if id, err := idgen.Parse(v); err == nil {
			q.Partner = id
		}
	}
	if t, err := time.Parse("2006-01-02", c.Query("from")); err == nil {
		q.From = &t
	}
	if t, err := time.Parse("2006-01-02", c.Query("to")); err == nil {
		q.To = &t
	}
	list, total, err := h.svc.ListReturns(c.Request.Context(), q, sc)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// ReturnAction POST /sales-returns/:id/<action>
// 退货单的状态推进。权限码沿用订单那一组（sales:approve 等）：
// 「谁能审核退货」与「谁能审核订单」在企业的角色划分里本来就是同一个人。
func (h *Handler) ReturnAction(action string) gin.HandlerFunc {
	act, known := actionMap[action]
	return func(c *gin.Context) {
		if !known {
			response.Fail(c, response.BadRequest("error.bad_request"))
			return
		}
		id, ok := paramID(c)
		if !ok {
			return
		}
		sc, ok := h.scope(c)
		if !ok {
			return
		}
		v, err := h.svc.ReturnAction(c.Request.Context(), sc, id, act)
		respond(c, v, err)
	}
}

// CreateReturn POST /saleses/:id/returns
func (h *Handler) CreateReturn(c *gin.Context) {
	id, ok := paramID(c)
	if !ok || !h.guard(c, id) {
		return
	}
	var f ReturnForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.CreateReturn(c.Request.Context(), id, f, h.actor(c))
	respond(c, v, err)
}

// Returns GET /saleses/:id/returns
func (h *Handler) Returns(c *gin.Context) {
	id, ok := paramID(c)
	if !ok || !h.guard(c, id) {
		return
	}
	list, err := h.svc.returnsOf(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	// 名称补齐：退货单不在主 View 链上，借一次 fill 走同样的批量反查。
	probe := make([]*View, 0, len(list))
	for i := range list {
		p := &View{WarehouseID: list[i].WarehouseID}
		for _, it := range list[i].Items {
			p.Items = append(p.Items, ItemView{GoodsID: it.GoodsID})
		}
		probe = append(probe, p)
	}
	if err := h.svc.fill(c.Request.Context(), probe...); err != nil {
		response.Fail(c, err)
		return
	}
	for i := range list {
		list[i].WarehouseName = probe[i].WarehouseName
		for j := range list[i].Items {
			if j < len(probe[i].Items) {
				list[i].Items[j].GoodsCode = probe[i].Items[j].GoodsCode
				list[i].Items[j].GoodsName = probe[i].Items[j].GoodsName
			}
		}
	}
	response.OK(c, list)
}

// FromQuotation POST /sales-orders/from-quotation —— 已审核报价单转销售订单草稿。
func (h *Handler) FromQuotation(c *gin.Context) {
	sc, ok := h.scope(c)
	if !ok {
		return
	}
	var f FromQuotationForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.FromQuotation(c.Request.Context(), f.QuotationID, h.actor(c), sc)
	respond(c, v, err)
}
