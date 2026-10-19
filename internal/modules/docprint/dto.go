package docprint

import (
	"encoding/json"
	"time"

	"nextorder--git/pkg/idgen"
)

// TemplateView 是接口返回的模板（ID 一律字符串）。
type TemplateView struct {
	ID             idgen.ID        `json:"id"`
	Code           string          `json:"code"`
	Name           string          `json:"name"`
	DocType        string          `json:"docType"`
	DocTitle       string          `json:"docTitle"`
	PageSize       string          `json:"pageSize"`
	Orientation    string          `json:"orientation"`
	MarginTopMM    int             `json:"marginTopMm"`
	MarginBottomMM int             `json:"marginBottomMm"`
	MarginLeftMM   int             `json:"marginLeftMm"`
	MarginRightMM  int             `json:"marginRightMm"`
	HeaderText     string          `json:"headerText"`
	FooterText     string          `json:"footerText"`
	ShowLogo       bool            `json:"showLogo"`
	Elements       json.RawMessage `json:"elements"`
	Enabled        bool            `json:"enabled"`
	Remark         string          `json:"remark"`
	CreatedAt      time.Time       `json:"createdAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
}

// TemplateForm 是新增/修改模板的请求体。
type TemplateForm struct {
	Code           string          `json:"code" binding:"required,max=64"`
	Name           string          `json:"name" binding:"required,max=120"`
	DocType        string          `json:"docType" binding:"required,max=64"`
	PageSize       string          `json:"pageSize" binding:"max=32"`
	Orientation    string          `json:"orientation" binding:"max=16"`
	MarginTopMM    int             `json:"marginTopMm"`
	MarginBottomMM int             `json:"marginBottomMm"`
	MarginLeftMM   int             `json:"marginLeftMm"`
	MarginRightMM  int             `json:"marginRightMm"`
	HeaderText     string          `json:"headerText"`
	FooterText     string          `json:"footerText"`
	ShowLogo       bool            `json:"showLogo"`
	Elements       json.RawMessage `json:"elements"`
	Enabled        *bool           `json:"enabled"`
	Remark         string          `json:"remark"`
}

// LogView 是一条打印留痕。
type LogView struct {
	ID           idgen.ID  `json:"id"`
	DocType      string    `json:"docType"`
	DocID        idgen.ID  `json:"docId"`
	DocCode      string    `json:"docCode"`
	TemplateCode string    `json:"templateCode"`
	OperatorID   idgen.ID  `json:"operatorId"`
	Copies       int       `json:"copies"`
	FileID       idgen.ID  `json:"fileId"`
	PrintedAt    time.Time `json:"printedAt"`
	Remark       string    `json:"remark"`
}

// TemplateQuery 是模板列表的查询条件。Filters 的键来自本包代码，不来自请求。
type TemplateQuery struct {
	Keyword  string
	Filters  map[string]any
	Page     int
	PageSize int
}

// LogQuery 是打印日志的查询条件。
type LogQuery struct {
	DocType      string
	DocID        int64
	TemplateCode string
	From, To     time.Time
	Page         int
	PageSize     int
}

// RenderRequest 是「打印一张」的入参。
type RenderRequest struct {
	TemplateID idgen.ID `json:"templateId"`
	DocType    string   `json:"docType"`
	DocID      idgen.ID `json:"docId"`
	Copies     int      `json:"copies"`
	Preview    bool     `json:"preview"` // 试印：出 PDF 但不计入打印留痕
}

// BatchRequest 是批量打印的入参（走导出中心的异步任务）。
type BatchRequest struct {
	TemplateID idgen.ID   `json:"templateId"`
	DocType    string     `json:"docType"`
	DocIDs     []idgen.ID `json:"docIds" binding:"required,min=1,max=200"`
	Copies     int        `json:"copies"`
}

// BatchAccepted 是批量任务的受理结果（前端拿它去导出中心看进度）。
type BatchAccepted struct {
	JobID idgen.ID `json:"jobId"`
}
