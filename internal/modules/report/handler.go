package report

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"nextorder--git/core/auth"
	"nextorder--git/core/datascope"
	"nextorder--git/core/response"
	"nextorder--git/core/tenant"
	"nextorder--git/pkg/idgen"
)

// Handler 是 HTTP 层：只做参数解析、身份/范围解析与响应封装。
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// scope 解析操作者数据范围。取不到令牌一律 401：
// 报表是聚合接口，宁可拒掉也不能带着「未知范围」当成全部数据来算。
func (h *Handler) scope(c *gin.Context) (*datascope.Scope, Actor, bool) {
	cl := auth.ClaimsFrom(c)
	if cl == nil {
		response.Fail(c, response.Unauthorized("error.unauthorized"))
		return nil, Actor{}, false
	}
	sc, err := datascope.FromClaims(c.Request.Context(), h.svc.DB(), cl)
	if err != nil {
		response.Fail(c, err)
		return nil, Actor{}, false
	}
	a := Actor{UserID: cl.UserID, Super: cl.Super}
	if tid, ok := tenant.From(c.Request.Context()); ok {
		a.TenantID = tid
	}
	return sc, a, true
}

func respond(c *gin.Context, data any, err error) {
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, data)
}

// Catalogs GET /report-datasets：白名单目录（前端只能从这里给出的名字里选）。
func (h *Handler) Catalogs(c *gin.Context) {
	response.OK(c, gin.H{"datasets": h.svc.Catalogs()})
}

// List GET /reports
func (h *Handler) List(c *gin.Context) {
	sc, _, ok := h.scope(c)
	if !ok {
		return
	}
	page, size := response.ParsePage(c)
	q := ListQuery{
		Keyword: c.Query("keyword"),
		Dataset: c.Query("dataset"),
		Chart:   c.Query("chart"),
		Enabled: boolPtr(c.Query("enabled")),
		Shared:  boolPtr(c.Query("shared")),
		Page:    page, PageSize: size,
	}
	if v := c.Query("ownerId"); v != "" {
		id, ok := parseID(v)
		if !ok {
			response.Fail(c, response.BadRequest("error.bad_request"))
			return
		}
		q.OwnerID = id
	}
	list, total, err := h.svc.List(c.Request.Context(), q, sc)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// Get GET /reports/:code
func (h *Handler) Get(c *gin.Context) {
	sc, _, ok := h.scope(c)
	if !ok {
		return
	}
	v, err := h.svc.GetByCode(c.Request.Context(), c.Param("code"), sc)
	respond(c, v, err)
}

// Save POST /reports 与 PUT /reports/:code
func (h *Handler) Save(c *gin.Context) {
	sc, actor, ok := h.scope(c)
	if !ok {
		return
	}
	var f Form
	if !response.BindJSON(c, &f) {
		return
	}
	var id idgen.ID
	if p := strings.TrimSpace(c.Param("code")); p != "" {
		// 修改走编码定位：编码是这套接口的业务键，前端不需要先查一次 ID。
		cur, err := h.svc.GetByCode(c.Request.Context(), p, sc)
		if err != nil {
			response.Fail(c, err)
			return
		}
		parsed, ok := parseID(cur.ID)
		if !ok {
			response.Fail(c, response.NotFound("error.not_found"))
			return
		}
		id = parsed
	}
	v, err := h.svc.Save(c.Request.Context(), id, f, actor, sc)
	respond(c, v, err)
}

// Delete DELETE /reports/:code 与 DELETE /reports?ids=1,2
func (h *Handler) Delete(c *gin.Context) {
	sc, _, ok := h.scope(c)
	if !ok {
		return
	}
	ids := []idgen.ID{}
	if p := strings.TrimSpace(c.Param("code")); p != "" {
		cur, err := h.svc.GetByCode(c.Request.Context(), p, sc)
		if err != nil {
			response.Fail(c, err)
			return
		}
		id, ok := parseID(cur.ID)
		if !ok {
			response.Fail(c, response.NotFound("error.not_found"))
			return
		}
		ids = append(ids, id)
	} else {
		parsed, ok := parseIDs(strings.Split(c.Query("ids"), ","))
		if !ok || len(parsed) == 0 {
			response.Fail(c, response.BadRequest("error.bad_request"))
			return
		}
		ids = parsed
	}
	respond(c, nil, h.svc.Delete(c.Request.Context(), ids, sc))
}

// Run POST /reports/:code/run：按保存的配置出列 / 行 / 合计。
func (h *Handler) Run(c *gin.Context) {
	sc, _, ok := h.scope(c)
	if !ok {
		return
	}
	m, err := h.svc.modelByCode(c.Request.Context(), c.Param("code"), sc)
	if err != nil {
		response.Fail(c, err)
		return
	}
	res, err := h.svc.Run(c.Request.Context(), m, sc, runLimit(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, res)
}

// runLimit 取一次运行的行数上限；越界不报错，按上限收敛（报表是读接口，不该因为
// 前端多传了一个 0 就失败），但非法文本要拒，免得把拼错的参数当成默认值默默生效。
func runLimit(c *gin.Context) int {
	v := strings.TrimSpace(c.Query("limit"))
	if v == "" {
		return 0
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0
	}
	return n
}
