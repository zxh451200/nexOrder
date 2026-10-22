package stock

import (
	"strings"

	"github.com/gin-gonic/gin"

	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// ---- 物料清单 ----

func (h *Handler) ListBOMs(c *gin.Context) {
	page, size := response.ParsePage(c)
	list, total, err := h.svc.ListBOMs(c.Request.Context(), strings.TrimSpace(c.Query("keyword")), page, size)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

func (h *Handler) GetBOM(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.GetBOM(c.Request.Context(), id)
	respond(c, v, err)
}

func (h *Handler) saveBOM(c *gin.Context, id idgen.ID) {
	var f BOMForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.SaveBOM(c.Request.Context(), id, f)
	respond(c, v, err)
}

func (h *Handler) CreateBOM(c *gin.Context) { h.saveBOM(c, 0) }

func (h *Handler) UpdateBOM(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	h.saveBOM(c, id)
}

func (h *Handler) DeleteBOM(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	respond(c, nil, h.svc.DeleteBOMs(c.Request.Context(), []idgen.ID{id}))
}

func (h *Handler) DeleteBOMsBatch(c *gin.Context) {
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	respond(c, nil, h.svc.DeleteBOMs(c.Request.Context(), ids))
}

// ---- 组装 / 拆装 ----

func (h *Handler) ListAssemblies(c *gin.Context) {
	page, size := response.ParsePage(c)
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	q := AssemblyListQuery{
		Keyword: strings.TrimSpace(c.Query("keyword")), Status: strings.TrimSpace(c.Query("status")),
		DocType: strings.TrimSpace(c.Query("docType")), Warehouse: queryID(c, "warehouseId"),
		From: strings.TrimSpace(c.Query("from")), To: strings.TrimSpace(c.Query("to")),
		Page: page, PageSize: size, Scope: scope,
	}
	list, total, err := h.svc.ListAssemblies(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

func (h *Handler) GetAssembly(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	v, err := h.svc.GetAssembly(c.Request.Context(), id, scope)
	respond(c, v, err)
}

func (h *Handler) saveAssembly(c *gin.Context, id idgen.ID) {
	var f AssemblyForm
	if !response.BindJSON(c, &f) {
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	v, err := h.svc.SaveAssembly(c.Request.Context(), id, f, scope)
	respond(c, v, err)
}

func (h *Handler) CreateAssembly(c *gin.Context) { h.saveAssembly(c, 0) }

func (h *Handler) UpdateAssembly(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	h.saveAssembly(c, id)
}

func (h *Handler) DeleteAssembly(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	respond(c, nil, h.svc.DeleteAssemblies(c.Request.Context(), []idgen.ID{id}, scope))
}

func (h *Handler) DeleteAssembliesBatch(c *gin.Context) {
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	respond(c, nil, h.svc.DeleteAssemblies(c.Request.Context(), ids, scope))
}

func (h *Handler) assemblyAction(c *gin.Context, action docflow.Action) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	v, err := h.svc.DoAssemblyAction(c.Request.Context(), id, action,
		AuditOptions{Scope: scope, IdemKey: c.GetHeader("Idempotency-Key")})
	respond(c, v, err)
}

func (h *Handler) assemblyActionFor(action docflow.Action) gin.HandlerFunc {
	return func(c *gin.Context) { h.assemblyAction(c, action) }
}

// ---- 成本调价 ----

func (h *Handler) ListCostAdjusts(c *gin.Context) {
	page, size := response.ParsePage(c)
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	q := CostAdjustListQuery{
		Keyword: strings.TrimSpace(c.Query("keyword")), Status: strings.TrimSpace(c.Query("status")),
		Warehouse: queryID(c, "warehouseId"), From: strings.TrimSpace(c.Query("from")),
		To: strings.TrimSpace(c.Query("to")), Page: page, PageSize: size, Scope: scope,
	}
	list, total, err := h.svc.ListCostAdjusts(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

func (h *Handler) GetCostAdjust(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	v, err := h.svc.GetCostAdjust(c.Request.Context(), id, scope)
	respond(c, v, err)
}

func (h *Handler) saveCostAdjust(c *gin.Context, id idgen.ID) {
	var f CostAdjustForm
	if !response.BindJSON(c, &f) {
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	v, err := h.svc.SaveCostAdjust(c.Request.Context(), id, f, scope)
	respond(c, v, err)
}

func (h *Handler) CreateCostAdjust(c *gin.Context) { h.saveCostAdjust(c, 0) }

func (h *Handler) UpdateCostAdjust(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	h.saveCostAdjust(c, id)
}

func (h *Handler) DeleteCostAdjust(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	respond(c, nil, h.svc.DeleteCostAdjusts(c.Request.Context(), []idgen.ID{id}, scope))
}

func (h *Handler) DeleteCostAdjustsBatch(c *gin.Context) {
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	respond(c, nil, h.svc.DeleteCostAdjusts(c.Request.Context(), ids, scope))
}

func (h *Handler) costAdjustAction(c *gin.Context, action docflow.Action) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	v, err := h.svc.DoCostAdjustAction(c.Request.Context(), id, action,
		AuditOptions{Scope: scope, IdemKey: c.GetHeader("Idempotency-Key")})
	respond(c, v, err)
}

func (h *Handler) costAdjustActionFor(action docflow.Action) gin.HandlerFunc {
	return func(c *gin.Context) { h.costAdjustAction(c, action) }
}

// ---- 分量盘点候选 / 按库位结存 ----

func (h *Handler) StocktakeCandidates(c *gin.Context) {
	list, err := h.svc.stocktakeCandidates(c.Request.Context(), queryID(c, "warehouseId"),
		strings.TrimSpace(c.Query("scopeType")), queryID(c, "categoryId"),
		strings.TrimSpace(c.Query("keyword")), c.Query("includeZero") == "1", queryInt(c, "limit", 500))
	if list == nil {
		list = []StocktakeCandidateView{}
	}
	respond(c, list, err)
}

func (h *Handler) ListLocationBalances(c *gin.Context) {
	page, size := response.ParsePage(c)
	q := LocationBalanceQuery{
		Keyword: strings.TrimSpace(c.Query("keyword")), GoodsID: queryID(c, "goodsId"),
		Warehouse: queryID(c, "warehouseId"), Location: queryID(c, "locationId"),
		BatchID: queryID(c, "batchId"), OnlyQty: c.Query("onlyWithQty") == "1",
		Page: page, PageSize: size,
	}
	list, total, err := h.svc.ListLocationBalances(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}
