package report

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"nextorder--git/core/datascope"
	"nextorder--git/core/job"
	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/reportset"
	"nextorder--git/pkg/excel"
	"nextorder--git/pkg/idgen"
)

// JobTypeExport 是异步导出任务类型。形状照内置 exportcenter 的先例：
// job.Register 一个处理器 + pkg/excel 流式写 xlsx + 结果落对象存储，用户在「导出中心」下载。
const JobTypeExport = "report.export"

const xlsxMIME = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// exportParams 只含报表编码、行数上限与操作者身份，不含任何凭据。
//
// 数据范围不在参数里：执行时按 actorId 重新 Resolve，这样角色改了之后重试任务
// 也不会带着一份旧范围把别人单据的金额算进合计。
type exportParams struct {
	Code    string   `json:"code"`
	Limit   int      `json:"limit,omitempty"`
	Headers []string `json:"headers,omitempty"` // 前端已翻译好的表头（可选，长度对得上才用）
	ActorID idgen.ID `json:"actorId"`
	Super   bool     `json:"super,omitempty"`
}

// Export POST /reports/:code/export：提交异步导出任务，立即返回任务 id。
func (h *Handler) Export(c *gin.Context) {
	sc, actor, ok := h.scope(c)
	if !ok {
		return
	}
	m, err := h.svc.modelByCode(c.Request.Context(), c.Param("code"), sc)
	if err != nil {
		response.Fail(c, err)
		return
	}
	// 提交前先在当前引擎上编译一遍（数据集/维度/度量/过滤全走白名单）：
	// 配置有问题要在这里就 400，而不是让用户等任务失败才知道。
	if err := h.svc.Check(m); err != nil {
		response.Fail(c, err)
		return
	}
	mgr := job.Default()
	if mgr == nil {
		response.Fail(c, response.Unavailable("error.unavailable").WithMsg("导出中心未启用"))
		return
	}
	var headers []string
	if c.Request.ContentLength != 0 {
		var body struct {
			Headers []string `json:"headers"`
		}
		if err := c.ShouldBindJSON(&body); err == nil {
			headers = cleanHeaders(body.Headers)
		}
	}
	j, err := mgr.Submit(c.Request.Context(), job.Submit{
		Type: JobTypeExport, Owner: actor.UserID,
		Params: exportParams{Code: m.Code, Limit: runLimit(c), Headers: headers, ActorID: actor.UserID, Super: actor.Super},
	})
	switch {
	case errors.Is(err, job.ErrTooMany):
		response.Fail(c, response.New(http.StatusTooManyRequests, "error.too_many").WithMsg("进行中的导出任务过多，请等待完成后再试"))
	case errors.Is(err, job.ErrUnknownType):
		response.Fail(c, response.Unavailable("error.unavailable").WithMsg("导出任务未注册"))
	case err != nil:
		response.Fail(c, err)
	default:
		response.OK(c, gin.H{"id": j.ID.String(), "type": j.Type, "status": j.Status})
	}
}

// cleanHeaders 限制表头的数量与长度（内容本身由 excel 包做转义与公式注入防护）。
func cleanHeaders(in []string) []string {
	if len(in) > 64 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		out = append(out, trimRunes(s, 120))
	}
	return out
}

func trimRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// Check 确认一份保存的配置能在当前引擎上编译成语句（不执行）。
// 保存时（validateForm）与导出前都用它，两处口径一致。
func (s *Service) Check(m *Report) error {
	ds, ok := reportset.Lookup(m.Dataset)
	if !ok {
		return badReq("未注册的数据集：" + m.Dataset)
	}
	// Check 是「保存时」与「导出前」共用的口径，因此也必须严格：
	// 若这里按空处理，一份 group_by 损坏的定义能存进库、也能导出，
	// 而 Run 会拒绝——同一个定义两处口径不一致，比统一报错更难排查。
	groupBy, err := decodeListStrict(m.GroupBy)
	if err != nil {
		return err
	}
	metrics, err := decodeListStrict(m.Metrics)
	if err != nil {
		return err
	}
	filterConds, err := decodeCondsStrict(m.Filters)
	if err != nil {
		return err
	}
	q := reportset.Query{Dataset: ds.Name, GroupBy: groupBy, Metrics: metrics, Conds: filterConds}
	_, err = reportset.Build(ds, s.Engine(), q, []string{ds.Main + ".tenant_id = ?"}, []any{int64(0)})
	return err
}

// ExportJob 是 report.export 的处理器（由 module.go 的 job.Register 挂上）。
func (h *Handler) ExportJob(ctx context.Context, j *job.Job, report job.Report) (job.ResultFile, error) {
	var p exportParams
	if err := j.Decode(&p); err != nil {
		return job.ResultFile{}, job.Errorf("任务参数无效")
	}
	if p.ActorID == 0 {
		return job.ResultFile{}, job.Errorf("缺少操作者")
	}
	// 任务上下文里有租户但没有令牌，所以按参数里的身份重新解析数据范围。
	sc, err := datascope.Resolve(ctx, h.svc.DB(), p.ActorID, p.Super)
	if err != nil {
		return job.ResultFile{}, err
	}
	m, err := h.svc.modelByCode(ctx, p.Code, sc)
	if err != nil {
		if statusOf(err) == http.StatusNotFound {
			return job.ResultFile{}, job.Errorf("报表不存在或超出数据范围")
		}
		return job.ResultFile{}, err
	}
	res, err := h.svc.Run(ctx, m, sc, p.Limit)
	if err != nil {
		if statusOf(err) == http.StatusBadRequest {
			return job.ResultFile{}, job.Errorf("%s", err.Error())
		}
		return job.ResultFile{}, err
	}
	report(30, fmt.Sprintf("%s：%d 行", res.Name, len(res.Rows)))

	name := safeFilePart(res.Code) + "-" + time.Now().UTC().Format("20060102") + ".xlsx"
	return job.WriteResult(ctx, j, name, xlsxMIME, func(w io.Writer) error {
		return writeXLSX(w, res, p.Headers)
	})
}

// writeXLSX 把一次运行结果写成一张表：表头 + 数据行 + 合计行。
//
// 金额列写的是「分」这个整数原值，表头标注单位，后端不做浮点除法：
// 导出件常被再拿去求和，任何一次换算都可能引入尾差。
func writeXLSX(w io.Writer, res *RunResult, headers []string) error {
	x := excel.NewWriter(w)
	hdr := make([]string, len(res.Columns))
	for i, c := range res.Columns {
		hdr[i] = headerLabel(c, headers, i)
	}
	sh, err := x.NewSheet(safeFilePart(res.Name), excel.SheetOptions{Header: hdr})
	if err != nil {
		return err
	}
	for _, r := range res.Rows {
		vals := make([]any, len(res.Columns))
		for i, c := range res.Columns {
			vals[i] = r[c.Key]
		}
		if err := sh.WriteRow(vals...); err != nil {
			return err
		}
	}
	// 合计行：首列写「合计」，度量列取整表合计（不是本页行之和，见 RunResult 注释）。
	if len(res.Columns) > 0 {
		totalRow := make([]any, len(res.Columns))
		totalRow[0] = "合计"
		for i, c := range res.Columns {
			if c.Role == "metric" {
				totalRow[i] = res.Totals[c.Key]
			}
		}
		if err := sh.WriteRow(totalRow...); err != nil {
			return err
		}
	}
	return x.Close()
}

// headerLabel 优先用前端传来的已翻译表头（它拿到的是同一份 columns 顺序），
// 否则退回输出列名并标上量纲单位。
func headerLabel(c reportset.Column, headers []string, i int) string {
	if len(headers) == 0 {
		if c.Unit == "" || c.Unit == reportset.UnitCount {
			return c.Key
		}
		return c.Key + "（" + c.Unit + "）"
	}
	if i < len(headers) && headers[i] != "" {
		return headers[i]
	}
	return c.Key
}
