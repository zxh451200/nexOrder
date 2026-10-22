package stock

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"nextorder--git/core/auth"
	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// Handler 是 HTTP 层：解析参数、组数据范围、给响应，业务判断都在 Service 里。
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

// queryID 读一个 ID 型查询参数。
func queryID(c *gin.Context, name string) idgen.ID {
	v := strings.TrimSpace(c.Query(name))
	if v == "" {
		return 0
	}
	id, err := idgen.Parse(v)
	if err != nil {
		return 0
	}
	return id
}

// queryInt 读整数查询参数。
func queryInt(c *gin.Context, name string, def int) int {
	v := strings.TrimSpace(c.Query(name))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// resolveScope 取操作者的数据范围。列表与详情都用它裁剪，越权与不存在给同一个响应。
func (h *Handler) resolveScope(c *gin.Context) (*datascope.Scope, bool) {
	cl := auth.ClaimsFrom(c)
	sc, err := datascope.FromClaims(c.Request.Context(), h.svc.DB(), cl)
	if err != nil {
		response.Fail(c, err)
		return nil, false
	}
	return sc, true
}

func parseIDs(list []string) ([]idgen.ID, bool) {
	ids := make([]idgen.ID, 0, len(list))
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

// ---- 库存单据 ----

// ListDocs GET /stock/docs
func (h *Handler) ListDocs(c *gin.Context) {
	page, size := response.ParsePage(c)
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	q := DocListQuery{
		Keyword:   strings.TrimSpace(c.Query("keyword")),
		DocType:   strings.TrimSpace(c.Query("docType")),
		Status:    strings.TrimSpace(c.Query("status")),
		Warehouse: queryID(c, "warehouseId"),
		Partner:   queryID(c, "partnerId"),
		Owner:     queryID(c, "ownerId"),
		From:      strings.TrimSpace(c.Query("from")),
		To:        strings.TrimSpace(c.Query("to")),
		Page:      page, PageSize: size, Scope: scope,
	}
	list, total, err := h.svc.ListDocs(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// GetDoc GET /stock/docs/:id
func (h *Handler) GetDoc(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	v, err := h.svc.GetDoc(c.Request.Context(), id, scope)
	respond(c, v, err)
}

// CreateDoc POST /stock/docs
func (h *Handler) CreateDoc(c *gin.Context) {
	h.saveDoc(c, 0)
}

// UpdateDoc PUT /stock/docs/:id
func (h *Handler) UpdateDoc(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	h.saveDoc(c, id)
}

func (h *Handler) saveDoc(c *gin.Context, id idgen.ID) {
	var f DocForm
	if !response.BindJSON(c, &f) {
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	v, err := h.svc.SaveDoc(c.Request.Context(), id, f, scope)
	respond(c, v, err)
}

// DeleteDoc DELETE /stock/docs/:id
func (h *Handler) DeleteDoc(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	respond(c, nil, h.svc.DeleteDocs(c.Request.Context(), []idgen.ID{id}, scope))
}

// DeleteDocsBatch DELETE /stock/docs?ids=1,2
func (h *Handler) DeleteDocsBatch(c *gin.Context) {
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	respond(c, nil, h.svc.DeleteDocs(c.Request.Context(), ids, scope))
}

// docAction 是七个单据动作的共用处理：动作名在路径里，权限码在路由上，
// 具体能不能转由 docflow 的矩阵判定。
func (h *Handler) docAction(c *gin.Context, action docflow.Action) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	opts := AuditOptions{Scope: scope, IdemKey: c.GetHeader("Idempotency-Key")}
	// 出库序列号是发货扫码时才产生的，所以允许审核请求带上；体可以为空。
	var body struct {
		Serials []struct {
			LineID idgen.ID `json:"lineId"`
			SNs    []string `json:"serials"`
		} `json:"serials"`
	}
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&body); err != nil {
			response.Fail(c, response.BadRequest("error.bad_request").Wrap(err))
			return
		}
	}
	for _, s := range body.Serials {
		opts.Serials = append(opts.Serials, SerialAssignment{LineID: s.LineID, SNs: s.SNs})
	}
	v, err := h.svc.DoDocAction(c.Request.Context(), id, action, opts)
	respond(c, v, err)
}

// ---- 盘点 ----

// ListStocktakes GET /stock/stocktakes
func (h *Handler) ListStocktakes(c *gin.Context) {
	page, size := response.ParsePage(c)
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	q := StocktakeListQuery{
		Keyword: strings.TrimSpace(c.Query("keyword")), Status: strings.TrimSpace(c.Query("status")),
		Warehouse: queryID(c, "warehouseId"), From: strings.TrimSpace(c.Query("from")),
		To: strings.TrimSpace(c.Query("to")), Page: page, PageSize: size, Scope: scope,
	}
	list, total, err := h.svc.ListStocktakes(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// GetStocktake GET /stock/stocktakes/:id
func (h *Handler) GetStocktake(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	v, err := h.svc.GetStocktake(c.Request.Context(), id, scope)
	respond(c, v, err)
}

// saveStocktake 是新建/修改的共用体。
func (h *Handler) saveStocktake(c *gin.Context, id idgen.ID) {
	var f StocktakeForm
	if !response.BindJSON(c, &f) {
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	v, err := h.svc.SaveStocktake(c.Request.Context(), id, f, scope)
	respond(c, v, err)
}

// CreateStocktake POST /stock/stocktakes
func (h *Handler) CreateStocktake(c *gin.Context) { h.saveStocktake(c, 0) }

// UpdateStocktake PUT /stock/stocktakes/:id
func (h *Handler) UpdateStocktake(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	h.saveStocktake(c, id)
}

// DeleteStocktake DELETE /stock/stocktakes/:id
func (h *Handler) DeleteStocktake(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	respond(c, nil, h.svc.DeleteStocktakes(c.Request.Context(), []idgen.ID{id}, scope))
}

// stocktakeAction 是盘点单的七个动作。
func (h *Handler) stocktakeAction(c *gin.Context, action docflow.Action) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	opts := AuditOptions{Scope: scope, IdemKey: c.GetHeader("Idempotency-Key")}
	v, err := h.svc.DoStocktakeAction(c.Request.Context(), id, action, opts)
	respond(c, v, err)
}

// ---- 台账、流水、批次、序列号 ----

// ListBalances GET /stock/balances
func (h *Handler) ListBalances(c *gin.Context) {
	page, size := response.ParsePage(c)
	q := BalanceQuery{
		Keyword: strings.TrimSpace(c.Query("keyword")), GoodsID: queryID(c, "goodsId"),
		Warehouse: queryID(c, "warehouseId"), BatchID: queryID(c, "batchId"),
		OnlyWithQty: c.Query("onlyWithQty") == "1", Page: page, PageSize: size,
	}
	list, total, err := h.svc.ListBalances(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// ListLedger GET /stock/ledger
func (h *Handler) ListLedger(c *gin.Context) {
	page, size := response.ParsePage(c)
	q := LedgerQuery{
		DocType: strings.TrimSpace(c.Query("docType")), GoodsID: queryID(c, "goodsId"),
		Warehouse: queryID(c, "warehouseId"), BatchID: queryID(c, "batchId"),
		Location: queryID(c, "locationId"),
		DocID:    queryID(c, "docId"), From: strings.TrimSpace(c.Query("from")), To: strings.TrimSpace(c.Query("to")),
		Page: page, PageSize: size,
	}
	list, total, err := h.svc.ListLedger(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// CheckBalance GET /stock/balance/check
// 运维自检：Σ流水 == 台账。返回空数组即一致；非空说明出过事故，要当故障排查。
func (h *Handler) CheckBalance(c *gin.Context) {
	diffs, err := h.svc.CheckLedgerBalance(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	if diffs == nil {
		diffs = []BalanceDiff{}
	}
	response.OK(c, gin.H{"balanced": len(diffs) == 0, "diffs": diffs})
}

// ListBatches GET /stock/batches
func (h *Handler) ListBatches(c *gin.Context) {
	page, size := response.ParsePage(c)
	list, total, err := h.svc.ListBatches(c.Request.Context(), strings.TrimSpace(c.Query("keyword")), queryID(c, "goodsId"), page, size)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// ListExpiring GET /stock/batches/expiring
func (h *Handler) ListExpiring(c *gin.Context) {
	page, size := response.ParsePage(c)
	q := ExpiringQuery{
		GoodsID: queryID(c, "goodsId"), WarehouseID: queryID(c, "warehouseId"),
		WarningDays: queryInt(c, "warningDays", 30), OnlyWithQty: c.Query("onlyWithQty") != "0",
		Page: page, PageSize: size,
	}
	list, total, err := h.svc.ListExpiring(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// ListSerials GET /stock/serials
func (h *Handler) ListSerials(c *gin.Context) {
	page, size := response.ParsePage(c)
	q := SerialListQuery{
		Keyword: strings.TrimSpace(c.Query("keyword")), GoodsID: queryID(c, "goodsId"),
		Warehouse: queryID(c, "warehouseId"), BatchID: queryID(c, "batchId"),
		Status: strings.TrimSpace(c.Query("status")), Page: page, PageSize: size,
	}
	list, total, err := h.svc.ListSerials(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// ---- 上游生成 ----

// ListUpstream GET /stock/upstream/available?originDocType=&originDocId=
func (h *Handler) ListUpstream(c *gin.Context) {
	page, size := response.ParsePage(c)
	lines, total, err := h.svc.ListUpstreamAvailable(c.Request.Context(), strings.TrimSpace(c.Query("originDocType")),
		queryID(c, "originDocId"), page, size)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, lines, total, page, size)
}

// Generate POST /stock/upstream/generate
func (h *Handler) Generate(c *gin.Context) {
	var f GenerateForm
	if !response.BindJSON(c, &f) {
		return
	}
	scope, ok := h.resolveScope(c)
	if !ok {
		return
	}
	v, err := h.svc.GenerateFromUpstream(c.Request.Context(), f, scope, c.GetHeader("Idempotency-Key"))
	respond(c, v, err)
}

// Actions GET /stock/actions?status=submitted
// 前端用它决定哪些按钮可用（状态机只有一处定义，页面不再复制规则）。
func (h *Handler) Actions(c *gin.Context) {
	status := strings.TrimSpace(c.Query("status"))
	response.OK(c, gin.H{"status": status, "actions": DocActions(status)})
}
