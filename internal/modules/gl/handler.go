package gl

import (
	"time"

	"github.com/gin-gonic/gin"

	"nextorder--git/core/auth"
	"nextorder--git/core/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func respond(c *gin.Context, data any, err error) {
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, data)
}

func periodOf(c *gin.Context) string {
	if p := c.Query("period"); p != "" {
		return p
	}
	return time.Now().Format("2006-01")
}

func (h *Handler) Accounts(c *gin.Context) { response.OK(c, h.svc.Accounts()) }

func (h *Handler) Trial(c *gin.Context) {
	v, err := h.svc.TrialBalance(c.Request.Context(), periodOf(c))
	respond(c, v, err)
}

func (h *Handler) Income(c *gin.Context) {
	v, err := h.svc.IncomeStatement(c.Request.Context(), periodOf(c))
	respond(c, v, err)
}

func (h *Handler) Balance(c *gin.Context) {
	v, err := h.svc.BalanceSheet(c.Request.Context(), periodOf(c))
	respond(c, v, err)
}

func (h *Handler) ListOpenings(c *gin.Context) {
	v, err := h.svc.ListOpenings(c.Request.Context(), periodOf(c))
	respond(c, v, err)
}

func (h *Handler) SaveOpenings(c *gin.Context) {
	var f OpeningForm
	if !response.BindJSON(c, &f) {
		return
	}
	respond(c, nil, h.svc.SaveOpenings(c.Request.Context(), f))
}

func (h *Handler) ClosePeriod(c *gin.Context) {
	var f struct {
		Period string `json:"period" binding:"required"`
	}
	if !response.BindJSON(c, &f) {
		return
	}
	cl := auth.ClaimsFrom(c)
	var uid int64
	if cl != nil {
		uid = int64(cl.UserID)
	}
	respond(c, gin.H{"closed": true}, h.svc.ClosePeriod(c.Request.Context(), f.Period, uid))
}

func (h *Handler) ReopenPeriod(c *gin.Context) {
	var f struct {
		Period string `json:"period" binding:"required"`
	}
	if !response.BindJSON(c, &f) {
		return
	}
	respond(c, gin.H{"reopened": true}, h.svc.ReopenPeriod(c.Request.Context(), f.Period))
}

func (h *Handler) CloseYear(c *gin.Context) {
	var f struct {
		Year string `json:"year" binding:"required"`
	}
	if !response.BindJSON(c, &f) {
		return
	}
	cl := auth.ClaimsFrom(c)
	var uid int64
	if cl != nil {
		uid = int64(cl.UserID)
	}
	respond(c, gin.H{"closed": true}, h.svc.CloseYear(c.Request.Context(), f.Year, uid))
}

func (h *Handler) ReopenYear(c *gin.Context) {
	var f struct {
		Year string `json:"year" binding:"required"`
	}
	if !response.BindJSON(c, &f) {
		return
	}
	respond(c, gin.H{"reopened": true}, h.svc.ReopenYear(c.Request.Context(), f.Year))
}
