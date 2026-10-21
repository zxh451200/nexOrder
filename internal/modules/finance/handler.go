package finance

import (
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"nextorder--git/core/auth"
	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/docflow"
	"nextorder--git/pkg/idgen"
)

// Handler 是 HTTP 层：解析参数、解析操作者与数据范围，然后交给 Service。
// 这一层不做账目判断——核销超额、期间结账的规则都在 Service 里，
// 因为异步任务和定时作业会绕过 handler 直接调 Service。
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// actor 解析当前操作者。数据范围在这里就必须拿到：读接口（列表/账龄/对账单）同样要裁剪。
func (h *Handler) actor(c *gin.Context) (Actor, bool) {
	cl := auth.ClaimsFrom(c)
	if cl == nil {
		response.Fail(c, response.Unauthorized("error.unauthorized"))
		return Actor{}, false
	}
	tid, err := ctxTenant(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return Actor{}, false
	}
	sc, err := datascope.FromClaims(c.Request.Context(), h.svc.DB(), cl)
	if err != nil {
		response.Fail(c, err)
		return Actor{}, false
	}
	return Actor{UserID: cl.UserID, TenantID: tid, Scope: sc}, true
}

// scopeOnly 给只读接口用（不需要租户/操作者身份写入）。
func (h *Handler) scopeOnly(c *gin.Context) (*datascope.Scope, bool) {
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

func queryInt(c *gin.Context, name string) string { return strings.TrimSpace(c.Query(name)) }

// SourceDocs GET /finance/source-docs —— 可生成账单的退货单候选（销售退货 / 采购退货）。
// 出入库单不在这里：它们的候选列表归库存模块（GET /stock/docs）。
func (h *Handler) SourceDocs(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	page, size := response.ParsePage(c)
	var partner idgen.ID
	if v := queryInt(c, "partnerId"); v != "" {
		if id, err := idgen.Parse(v); err == nil {
			partner = id
		}
	}
	list, total, err := h.svc.ListSourceDocs(c.Request.Context(), queryInt(c, "docType"),
		queryInt(c, "keyword"), partner, ac.Scope, page, size)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

func (h *Handler) listQuery(c *gin.Context) ListQuery {
	page, size := response.ParsePage(c)
	q := ListQuery{Keyword: queryInt(c, "keyword"), Page: page, PageSize: size,
		Filters: map[string]any{},
		From:    queryDate(c, "from"), To: queryDate(c, "to"), AsOf: queryDate(c, "asOf"),
		Family: queryInt(c, "family")}
	if v := queryInt(c, "partnerId"); v != "" {
		if id, err := idgen.Parse(v); err == nil {
			q.Partner = id
		}
	}
	for _, key := range []string{"status", "direction", "ownerId", "settleType", "method", "period", "isOpening"} {
		v := queryInt(c, key)
		if v == "" {
			continue
		}
		switch key {
		case "ownerId":
			if id, err := idgen.Parse(v); err == nil {
				q.Filters["owner_id"] = int64(id)
			}
		case "isOpening":
			q.Filters["is_opening"] = v == "1" || v == "true"
		case "settleType":
			q.Filters["settle_type"] = v
		case "method":
			q.Filters["method"] = v
		case "period":
			q.Filters["period"] = v
		default:
			q.Filters[key] = v
		}
	}
	return q
}

// ---- 账单 ----

func (h *Handler) BillList(c *gin.Context) {
	sc, ok := h.scopeOnly(c)
	if !ok {
		return
	}
	list, total, err := h.svc.ListBills(c.Request.Context(), h.listQuery(c), sc)
	if err != nil {
		response.Fail(c, err)
		return
	}
	page, size := response.ParsePage(c)
	response.Page(c, list, total, page, size)
}

func (h *Handler) BillGet(c *gin.Context) {
	sc, ok := h.scopeOnly(c)
	if !ok {
		return
	}
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.GetBill(c.Request.Context(), id, sc)
	respond(c, v, err)
}

func (h *Handler) BillCreate(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	var f BillForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.CreateBill(c.Request.Context(), ac, f)
	respond(c, v, err)
}

func (h *Handler) BillUpdate(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	id, ok := paramID(c)
	if !ok {
		return
	}
	var f BillForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.UpdateBill(c.Request.Context(), ac, id, f)
	respond(c, v, err)
}

func (h *Handler) BillDelete(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	ids, ok := parseIDs([]string{c.Query("id")})
	if c.Param("id") != "" {
		if id, ok2 := paramID(c); ok2 {
			ids = []idgen.ID{id}
		} else {
			return
		}
	} else if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	respond(c, nil, h.svc.DeleteBills(c.Request.Context(), ac, ids))
}

func (h *Handler) BillDeleteBatch(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	respond(c, nil, h.svc.DeleteBills(c.Request.Context(), ac, ids))
}

func (h *Handler) BillGenerate(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	var f GenerateForm
	if !response.BindJSON(c, &f) {
		return
	}
	res, err := h.svc.GenerateBills(c.Request.Context(), ac, f)
	respond(c, res, err)
}

// docAction 是账单/收付款共用的状态动作入口。action 由路由本身决定，不接受请求传入。
func (h *Handler) docAction(c *gin.Context, kind string, action docflow.Action) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	id, ok := paramID(c)
	if !ok {
		return
	}
	to, err := h.svc.DocAction(c.Request.Context(), ac, kind, id, action)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"id": id, "status": to})
}

// ---- 收付款 ----

func (h *Handler) PaymentList(c *gin.Context) {
	sc, ok := h.scopeOnly(c)
	if !ok {
		return
	}
	list, total, err := h.svc.ListPayments(c.Request.Context(), h.listQuery(c), sc)
	if err != nil {
		response.Fail(c, err)
		return
	}
	page, size := response.ParsePage(c)
	response.Page(c, list, total, page, size)
}

func (h *Handler) PaymentGet(c *gin.Context) {
	sc, ok := h.scopeOnly(c)
	if !ok {
		return
	}
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.GetPayment(c.Request.Context(), id, sc)
	respond(c, v, err)
}

func (h *Handler) PaymentCreate(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	var f PaymentForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.CreatePayment(c.Request.Context(), ac, f)
	respond(c, v, err)
}

func (h *Handler) PaymentUpdate(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	id, ok := paramID(c)
	if !ok {
		return
	}
	var f PaymentForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.UpdatePayment(c.Request.Context(), ac, id, f)
	respond(c, v, err)
}

func (h *Handler) PaymentDelete(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	id, ok := paramID(c)
	if !ok {
		return
	}
	respond(c, nil, h.svc.DeletePayments(c.Request.Context(), ac, []idgen.ID{id}))
}

func (h *Handler) PaymentDeleteBatch(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	ids, ok := parseIDs(strings.Split(c.Query("ids"), ","))
	if !ok || len(ids) == 0 {
		response.Fail(c, response.BadRequest("error.bad_request"))
		return
	}
	respond(c, nil, h.svc.DeletePayments(c.Request.Context(), ac, ids))
}

// ---- 核销 ----

type reverseForm struct {
	SettleDate *string `json:"settleDate"`
	Remark     string  `json:"remark"`
}

func (h *Handler) SettleList(c *gin.Context) {
	sc, ok := h.scopeOnly(c)
	if !ok {
		return
	}
	list, total, err := h.svc.ListSettles(c.Request.Context(), h.listQuery(c), sc)
	if err != nil {
		response.Fail(c, err)
		return
	}
	page, size := response.ParsePage(c)
	response.Page(c, list, total, page, size)
}

func (h *Handler) SettleCreate(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	var f SettleForm
	if !response.BindJSON(c, &f) {
		return
	}
	v, err := h.svc.CreateSettle(c.Request.Context(), ac, f)
	respond(c, v, err)
}

func (h *Handler) SettleReverse(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	id, ok := paramID(c)
	if !ok {
		return
	}
	var f reverseForm
	_ = c.ShouldBindJSON(&f) // 允许空体：反冲默认按今天
	v, err := h.svc.ReverseSettle(c.Request.Context(), ac, id, f.SettleDate, f.Remark)
	respond(c, v, err)
}

// ---- 账龄 / 对账单 ----

func (h *Handler) Aging(c *gin.Context) {
	sc, ok := h.scopeOnly(c)
	if !ok {
		return
	}
	v, err := h.svc.Aging(c.Request.Context(), h.listQuery(c), sc)
	respond(c, v, err)
}

func (h *Handler) Statement(c *gin.Context) {
	sc, ok := h.scopeOnly(c)
	if !ok {
		return
	}
	v, err := h.svc.Statement(c.Request.Context(), h.listQuery(c), sc)
	respond(c, v, err)
}

// ---- 期末结账 ----

// PeriodCurrent GET /finance/periods/current —— 登录即可读的「当前开账期间」。
func (h *Handler) PeriodCurrent(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	p, err := h.svc.CurrentPeriod(c.Request.Context(), ac)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"period": p})
}

func (h *Handler) PeriodList(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	v, err := h.svc.Periods(c.Request.Context(), ac)
	respond(c, v, err)
}

func (h *Handler) PeriodClose(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	remark := ""
	var body struct {
		Remark string `json:"remark"`
	}
	_ = c.ShouldBindJSON(&body)
	if body.Remark != "" {
		remark = body.Remark
	}
	err := h.svc.ClosePeriod(c.Request.Context(), ac, c.Param("period"), remark)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"period": c.Param("period"), "status": "closed"})
}

func (h *Handler) PeriodReopen(c *gin.Context) {
	ac, ok := h.actor(c)
	if !ok {
		return
	}
	if err := h.svc.ReopenPeriod(c.Request.Context(), ac, c.Param("period")); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"period": c.Param("period"), "status": "open"})
}

// AgingAlerts GET /finance/aging/alerts?overdueDays=30
func (h *Handler) AgingAlerts(c *gin.Context) {
	sc, ok := h.scopeOnly(c)
	if !ok {
		return
	}
	days := 30
	if v := c.Query("overdueDays"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			days = n
		}
	}
	v, err := h.svc.AgingAlerts(c.Request.Context(), h.listQuery(c), days, sc)
	respond(c, v, err)
}
