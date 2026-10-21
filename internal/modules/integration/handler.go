package integration

import (
	"github.com/gin-gonic/gin"

	"nextorder--git/core/response"
)

type Handler struct{ svc *Service }

func NewHandler() *Handler { return &Handler{svc: NewService()} }

// Ports GET /integrations/ports —— 三类端口当前实现（mock / adapter）。
func (h *Handler) Ports(c *gin.Context) {
	response.OK(c, h.svc.Status())
}

// Probe POST /integrations/ports/:kind/probe —— 用一份请求体探测端口，验证签名/权限/连通性。
func (h *Handler) Probe(c *gin.Context) {
	body, err := c.GetRawData()
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("读取请求体失败"))
		return
	}
	v, err := h.svc.Probe(c.Request.Context(), c.Param("kind"), body)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, v)
}
