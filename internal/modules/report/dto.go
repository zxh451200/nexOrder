package report

import (
	"encoding/json"
	"strings"
	"time"

	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/reportset"
	"nextorder--git/pkg/idgen"
)

// View 是接口返回的报表定义（ID 一律是字符串；group_by/metrics/filters 已解析成数组，
// 前端不用自己再去解一段库里的文本）。
type View struct {
	ID           string           `json:"id"`
	Code         string           `json:"code"`
	Name         string           `json:"name"`
	Dataset      string           `json:"dataset"`
	DatasetTitle string           `json:"datasetTitle"`
	Scoped       bool             `json:"scoped"`
	GroupBy      []string         `json:"groupBy"`
	Metrics      []string         `json:"metrics"`
	Filters      []reportset.Cond `json:"filters"`
	Chart        string           `json:"chart"`
	Shared       bool             `json:"shared"`
	Enabled      bool             `json:"enabled"`
	OwnerID      idgen.ID         `json:"ownerId"`
	OwnerName    string           `json:"ownerName"`
	Remark       string           `json:"remark"`
	CreatedAt    time.Time        `json:"createdAt"`
	UpdatedAt    time.Time        `json:"updatedAt"`
}

// Form 是新增 / 修改的请求体。三组标识符都必须在 reportset 的注册表里存在，
// 校验发生在写库之前：存进库一段脏配置，等于把问题推迟到别人点「运行」的那一刻。
type Form struct {
	Code    string           `json:"code"`
	Name    string           `json:"name" binding:"required,max=120"`
	Dataset string           `json:"dataset" binding:"required,max=64"`
	GroupBy []string         `json:"groupBy"`
	Metrics []string         `json:"metrics"`
	Filters []reportset.Cond `json:"filters"`
	Chart   string           `json:"chart" binding:"max=32"`
	Shared  bool             `json:"shared"`
	Enabled *bool            `json:"enabled"`
	Remark  string           `json:"remark" binding:"max=2000"`
}

// ListQuery 是报表定义的列表条件。列名由服务层写死，不接受请求传入。
type ListQuery struct {
	Keyword  string
	Dataset  string
	Chart    string
	Enabled  *bool
	OwnerID  idgen.ID
	Shared   *bool
	Page     int
	PageSize int
}

// Row 是一行聚合结果：键是注册表里给出的输出列名（别名）。
// 维度值可能是字符串（分桶 / 编码）或 int64（ID 类）；度量恒为 int64（分、1e-3、计数）。
type Row map[string]any

// RunResult 是一次运行的结果。
//
// Total 是分组后的行数（不是底表行数），Totals 是不分组的整表合计——
// 两者都要给：透视表右下脚那个合计必须与全库口径一致，不能把当页数据加起来冒充。
// ScopeApplied 如实报告这次运行是否真的按数据范围裁过（库存结存这类快照表裁不了）。
type RunResult struct {
	Code         string             `json:"code"`
	Name         string             `json:"name"`
	Dataset      string             `json:"dataset"`
	DatasetTitle string             `json:"datasetTitle"`
	Columns      []reportset.Column `json:"columns"`
	Rows         []Row              `json:"rows"`
	Total        int64              `json:"total"`
	Totals       map[string]int64   `json:"totals"`
	Limit        int                `json:"limit"`
	Truncated    bool               `json:"truncated"`
	ScopeApplied bool               `json:"scopeApplied"`
	ExecutedAt   time.Time          `json:"executedAt"`
}

// JSONList 把字符串数组编码成入库文本（空数组写 "[]"，不写 NULL：
// 列是可空 TEXT，读的时候再遇到 NULL 一律按空处理，写的时候保持形状统一）。
func JSONList(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// JSONConds 把过滤条件编码成入库文本。
func JSONConds(items []reportset.Cond) string {
	if len(items) == 0 {
		return "[]"
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// decodeListStrict 与 decodeList 的唯一区别是：解析失败**返回错误**。
//
// 分工按「会不会拿去出数」划：Run / Export 必须严格——定义里的 group_by 损坏时若按空处理，
// 系统会返回一张口径完全不同的报表，而用户看不出来，照样拿那个合计去做决策；
// 展示用的 toView 保持宽松（少显示一列不影响正确性，也不该让列表页 500）。
// 两种写法都不把脏值拼进 SQL，这条底线不变。
func decodeListStrict(s string) ([]string, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	var out []string
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil, response.BadRequest("error.bad_request").WithMsg("报表定义已损坏，无法解析分组：" + err.Error())
	}
	return out, nil
}

func decodeCondsStrict(s string) ([]reportset.Cond, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	var out []reportset.Cond
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil, response.BadRequest("error.bad_request").WithMsg("报表定义已损坏，无法解析过滤条件：" + err.Error())
	}
	return out, nil
}

// decodeList 读一段库里的 JSON 文本；脏数据按空处理（不 panic，也不拿脏值去拼 SQL——
// 真正的把关在 reportset 的白名单里）。
func decodeList(s string) []string {
	out := []string{}
	if s == "" {
		return out
	}
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return []string{}
	}
	if out == nil {
		return []string{}
	}
	return out
}

func decodeConds(s string) []reportset.Cond {
	out := []reportset.Cond{}
	if s == "" {
		return out
	}
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return []reportset.Cond{}
	}
	if out == nil {
		return []reportset.Cond{}
	}
	return out
}
