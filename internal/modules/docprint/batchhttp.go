package docprint

import (
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"nextorder--git/core/job"
	"nextorder--git/core/response"
	"nextorder--git/pkg/idgen"
)

// Batch POST /docprint/batch —— 批量打印：受理一个导出中心任务，立刻返回任务 ID。
//
// 为什么走异步：200 张单的渲染时间远超一个 HTTP 请求该占的时长，而框架已经有
// sys_job + 导出中心的进度、取消、下载与保留策略，自己再造一套轮询接口只是重复。
func (h *Handler) Batch(c *gin.Context) {
	var req BatchRequest
	if !response.BindJSON(c, &req) {
		return
	}
	if req.TemplateID == 0 {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("批量打印必须选模板"))
		return
	}
	if req.Copies < 1 {
		req.Copies = 1
	}
	t, err := h.svc.FindTemplate(c.Request.Context(), req.TemplateID, "")
	if err != nil {
		response.Fail(c, err)
		return
	}
	if strings.TrimSpace(req.DocType) != "" && req.DocType != t.DocType {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg(
			"模板 "+t.Code+" 绑定的是 "+t.DocType+"，不能批量打印 "+req.DocType))
		return
	}
	if _, err := t.Spec(); err != nil {
		response.Fail(c, err)
		return
	}
	m := job.Default()
	if m == nil {
		response.Fail(c, response.Unavailable("error.unavailable").WithMsg("任务队列未启用（导出中心被停用？），无法批量打印"))
		return
	}
	ids := make([]string, 0, len(req.DocIDs))
	for _, id := range req.DocIDs {
		if id == 0 {
			response.Fail(c, response.BadRequest("error.bad_request").WithMsg("批量打印含无效的单据 ID"))
			return
		}
		ids = append(ids, id.String())
	}
	userID, _ := operator(c)
	j, err := m.Submit(c.Request.Context(), job.Submit{
		Type:   JobTypePrintBatch,
		Owner:  userID,
		Params: BatchParams{TemplateID: t.ID.String(), DocType: t.DocType, DocIDs: ids, Copies: req.Copies},
	})
	if err != nil {
		h.log.Warn("docprint: 批量打印受理失败", zap.Error(err))
		switch {
		case strings.Contains(err.Error(), "too many"):
			response.Fail(c, response.BadRequest("error.bad_request").WithMsg("进行中的任务已达上限，请等上一个批量打印结束"))
		default:
			response.Fail(c, err)
		}
		return
	}
	response.OK(c, BatchAccepted{JobID: idgen.ID(j.ID)})
}
