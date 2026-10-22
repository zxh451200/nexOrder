package gl

type AccountView struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Category  string `json:"category"`
	Direction string `json:"direction"`
}

type StatementRow struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	AmountCent int64  `json:"amountCent"`
}

type TrialRow struct {
	Code          string `json:"code"`
	Name          string `json:"name"`
	Category      string `json:"category"`
	OpeningDebit  int64  `json:"openingDebitCent"`
	OpeningCredit int64  `json:"openingCreditCent"`
	PeriodDebit   int64  `json:"periodDebitCent"`
	PeriodCredit  int64  `json:"periodCreditCent"`
	ClosingDebit  int64  `json:"closingDebitCent"`
	ClosingCredit int64  `json:"closingCreditCent"`
}

type TrialBalance struct {
	Period      string     `json:"period"`
	Rows        []TrialRow `json:"rows"`
	TotalDebit  int64      `json:"totalDebitCent"`
	TotalCredit int64      `json:"totalCreditCent"`
	Balanced    bool       `json:"balanced"`
}

type IncomeStatement struct {
	Period  string         `json:"period"`
	Rows    []StatementRow `json:"rows"`
	Revenue int64          `json:"revenueCent"`
	Expense int64          `json:"expenseCent"`
	Profit  int64          `json:"profitCent"`
}

type BalanceSheet struct {
	Period         string         `json:"period"`
	Assets         []StatementRow `json:"assets"`
	Liabilities    []StatementRow `json:"liabilities"`
	Equity         []StatementRow `json:"equity"`
	TotalAssets    int64          `json:"totalAssetsCent"`
	TotalLiability int64          `json:"totalLiabilitiesCent"`
	TotalEquity    int64          `json:"totalEquityCent"`
	CurrentProfit  int64          `json:"currentProfitCent"`
	Difference     int64          `json:"differenceCent"`
	Balanced       bool           `json:"balanced"`
}

type OpeningItem struct {
	AccountCode string `json:"accountCode"`
	DebitCent   int64  `json:"debitCent"`
	CreditCent  int64  `json:"creditCent"`
	Remark      string `json:"remark"`
}

type OpeningForm struct {
	Period string        `json:"period" binding:"required"`
	Items  []OpeningItem `json:"items"`
}

type OpeningView struct {
	AccountCode string `json:"accountCode"`
	AccountName string `json:"accountName"`
	DebitCent   int64  `json:"debitCent"`
	CreditCent  int64  `json:"creditCent"`
	Remark      string `json:"remark"`
}
