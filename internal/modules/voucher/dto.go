package voucher

import (
	"time"

	"nextorder--git/pkg/idgen"
)

type ItemView struct {
	ID          idgen.ID `json:"id"`
	LineNo      int      `json:"lineNo"`
	Summary     string   `json:"summary"`
	AccountCode string   `json:"accountCode"`
	AccountName string   `json:"accountName"`
	DebitCent   int64    `json:"debitCent"`
	CreditCent  int64    `json:"creditCent"`
	AuxType     string   `json:"auxType"`
	AuxName     string   `json:"auxName"`
}

type View struct {
	ID              idgen.ID   `json:"id"`
	Code            string     `json:"code"`
	VoucherDate     string     `json:"voucherDate"`
	Period          string     `json:"period"`
	Status          string     `json:"status"`
	SourceType      string     `json:"sourceType"`
	SourceCode      string     `json:"sourceCode"`
	Summary         string     `json:"summary"`
	TotalDebitCent  int64      `json:"totalDebitCent"`
	TotalCreditCent int64      `json:"totalCreditCent"`
	ExportedAt      *time.Time `json:"exportedAt,omitempty"`
	Remark          string     `json:"remark"`
	Items           []ItemView `json:"items"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

type GenerateForm struct {
	DocType string     `json:"docType" binding:"required"`
	DocIDs  []idgen.ID `json:"docIds"`
	From    string     `json:"from"`
	To      string     `json:"to"`
}

type Skipped struct {
	SourceCode string `json:"sourceCode"`
	Reason     string `json:"reason"`
}

type GenerateResult struct {
	Generated []View    `json:"generated"`
	Skipped   []Skipped `json:"skipped"`
}

type ListQuery struct {
	Keyword    string
	Status     string
	SourceType string
	From       string
	To         string
	Page       int
	PageSize   int
}

type ExportForm struct {
	IDs []idgen.ID `json:"ids" binding:"required,min=1,max=2000"`
}
