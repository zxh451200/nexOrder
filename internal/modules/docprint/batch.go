package docprint

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"go.uber.org/zap"

	"nextorder--git/core/auth"
	"nextorder--git/core/config"
	"nextorder--git/core/job"
	"nextorder--git/pkg/idgen"
)

// JobTypePrintBatch 是批量打印的任务类型：交给框架的导出中心（modules/exportcenter）执行，
// 用户在「导出中心」看进度、下载结果，与内置的导出行为一致。
const JobTypePrintBatch = "print_batch"

// BatchParams 是批量任务参数（core/job 会拒绝键名含敏感词的参数，这里全是业务字段）。
type BatchParams struct {
	TemplateID string   `json:"templateId"`
	DocType    string   `json:"docType"`
	DocIDs     []string `json:"docIds"`
	Copies     int      `json:"copies"`
}

// BatchRunner 是批量打印的执行体。与任务管理器解耦出来，测试可以直接调 Run，
// 不必为了跑通一段渲染而把整个 worker 起起来。
type BatchRunner struct {
	svc *Service
	ds  *DataSource
	cfg *config.Config
	log *zap.Logger
}

func NewBatchRunner(svc *Service, ds *DataSource, cfg *config.Config, log *zap.Logger) *BatchRunner {
	return &BatchRunner{svc: svc, ds: ds, cfg: cfg, log: log}
}

// maxBatchDocs 与接口层 BatchRequest 的上限一致：一次批量 200 张，
// 再多就该按天/按客户分批发，而不是让一个任务吃满内存。
const maxBatchDocs = 200

// Run 渲染选中的每张单据，打成一个 ZIP。返回内容与建议文件名。
//
// 为什么产物是 ZIP 而不是一份合并 PDF：一单一套页，正符合「按单据分发/按单签收」的用法；
// 而把多份 PDF 合成一份要走 gopdf 的 ImportPages，依赖 gofpdi 的页面框命名与对象号，
// 上游版本一变就可能静默错位——不值得为了少一个附件冒这个风险。
func (b *BatchRunner) Run(ctx context.Context, p BatchParams, report job.Report) ([]byte, string, error) {
	tid, err := idgen.Parse(p.TemplateID)
	if err != nil || tid == 0 {
		return nil, "", job.Errorf("批量打印缺少模板 ID")
	}
	t, err := b.svc.FindTemplate(ctx, tid, "")
	if err != nil {
		return nil, "", err
	}
	spec, err := t.Spec()
	if err != nil {
		return nil, "", err
	}
	if len(p.DocIDs) == 0 {
		return nil, "", job.Errorf("批量打印没有选中单据")
	}
	if len(p.DocIDs) > maxBatchDocs {
		return nil, "", job.Errorf("一次批量打印不超过 %d 张，当前 %d 张", maxBatchDocs, len(p.DocIDs))
	}
	fontPath, err := FontPath(b.cfg)
	if err != nil {
		return nil, "", err
	}
	r := NewRenderer(fontPath)

	operator := idgen.ID(0)
	if cl := auth.ClaimsFromContext(ctx); cl != nil {
		operator = cl.UserID
	}
	copies := p.Copies
	if copies < 1 {
		copies = 1
	}
	if copies > 20 {
		copies = 20
	}
	spec.Copies = copies

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	used := map[string]bool{}
	for i, raw := range p.DocIDs {
		select {
		case <-ctx.Done():
			return nil, "", ctx.Err()
		default:
		}
		id, err := idgen.Parse(raw)
		if err != nil || id == 0 {
			return nil, "", job.Errorf("第 %d 个单据 ID 不合法：%s", i+1, raw)
		}
		doc, err := b.ds.Load(ctx, spec.DocType, int64(id))
		if err != nil {
			return nil, "", fmt.Errorf("批量打印第 %d 张失败: %w", i+1, err)
		}
		body, err := r.Render(spec, doc)
		if err != nil {
			return nil, "", err
		}
		name := zipName(doc.Main["code"].Text(), raw, used)
		w, err := zw.Create(name)
		if err != nil {
			return nil, "", fmt.Errorf("批量打印写入压缩包失败: %w", err)
		}
		if _, err := w.Write(body); err != nil {
			return nil, "", fmt.Errorf("批量打印写入压缩包失败: %w", err)
		}
		// 批量与单张在追溯上没有区别：每张都要留一行。
		// file_id 留空：任务结果文件由 sys_job 管理并按 job.keep_days 过期，
		// 而留痕要长期可查，把两者的生命周期绑在一起会一起失效。
		if err := b.svc.AddLog(ctx, &PrintLog{
			DocType: spec.DocType, DocID: id, DocCode: doc.Main["code"].Text(),
			TemplateCode: t.Code, OperatorID: operator, Copies: copies,
			Remark: fmt.Sprintf("批量打印，模板 %s，产物 %s", t.Code, name),
		}); err != nil {
			b.log.Error("docprint: 批量打印留痕失败", zap.Error(err))
		}
		if report != nil {
			report((i+1)*90/len(p.DocIDs), fmt.Sprintf("已渲染 %d/%d 张", i+1, len(p.DocIDs)))
		}
	}
	if err := zw.Close(); err != nil {
		return nil, "", err
	}
	name := fmt.Sprintf("%s-%s-批量打印.zip", spec.DocType, t.Code)
	return buf.Bytes(), name, nil
}

// zipName 用单号命名包内文件；重名（同号多次出现）时补上 ID，压缩包不允许有同名条目。
func zipName(code, raw string, used map[string]bool) string {
	base := sanitizeName(code)
	if base == "print.pdf" {
		base = "doc-" + raw + ".pdf"
	} else {
		base = strings.TrimSuffix(base, ".pdf") + ".pdf"
	}
	n := base
	for k := 2; used[n]; k++ {
		n = strings.TrimSuffix(base, ".pdf") + fmt.Sprintf("-%d.pdf", k)
	}
	used[n] = true
	return n
}

// RegisterBatchJob 登记批量打印任务（在模块 Register 里调用）。
func RegisterBatchJob(runner *BatchRunner) {
	job.Register(JobTypePrintBatch, func(ctx context.Context, j *job.Job, report job.Report) (job.ResultFile, error) {
		var p BatchParams
		if err := json.Unmarshal([]byte(j.Params), &p); err != nil {
			return job.ResultFile{}, job.Errorf("批量打印参数解析失败: %s", err)
		}
		body, name, err := runner.Run(ctx, p, report)
		if err != nil {
			return job.ResultFile{}, err
		}
		if report != nil {
			report(95, "写入结果文件")
		}
		return job.WriteResult(ctx, j, name, "application/zip", func(w io.Writer) error {
			_, err := w.Write(body)
			return err
		})
	})
}
