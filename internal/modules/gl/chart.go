package gl

// 科目表：与 internal/modules/voucher/rules.go 里用到的科目编码一一对应。
// 不在数据库建科目表：凭证生成只认这几组科目，需要增删科目时改本文件（用户区）并重建。
type Category string

const (
	Asset     Category = "asset"
	Liability Category = "liability"
	Equity    Category = "equity"
	Income    Category = "income"
	Expense   Category = "expense"
)

type Account struct {
	Code      string
	Name      string
	Category  Category
	Direction string // debit / credit
}

var chart = []Account{
	{"1002", "银行存款", Asset, "debit"},
	{"1122", "应收账款", Asset, "debit"},
	{"1405", "库存商品", Asset, "debit"},
	{"2202", "应付账款", Liability, "credit"},
	{"3103", "本年利润", Equity, "credit"},
	{"4001", "实收资本", Equity, "credit"},
	{"4104", "利润分配—未分配利润", Equity, "credit"},
	{"6001", "主营业务收入", Income, "credit"},
	{"6051", "其他业务收入", Income, "credit"},
	{"6401", "主营业务成本", Expense, "debit"},
	{"6602", "管理费用", Expense, "debit"},
}

func findAccount(code string) (Account, bool) {
	for _, a := range chart {
		if a.Code == code {
			return a, true
		}
	}
	return Account{}, false
}
