// Package port 是外部对接的边界层：支付、电子面单、开票。
//
// 为什么要有这一层：三家服务商的 SDK 各有各的模型，但业务侧只关心「下单、查单、开票」三件事；
// 把厂商类型挡在端口外，换厂商时只替换实现，业务代码不跟着改。
//
// 当前只交付 mock 实现：要接哪几家仍未点名，真实适配器需要商户号/证书/月结账号，
// 这些凭据在框架里也没有合规存放位置（见 docs 二次开发指南与方案 §六）。
// 真实适配器只需要实现本包接口，并用 Client.PostJSON 发签名请求——适配器内部只用 net/http + 标准库签名。
package port

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Kind 是端口种类。
type Kind string

const (
	KindPayment Kind = "payment"
	KindWaybill Kind = "waybill"
	KindInvoice Kind = "invoice"
)

// ErrUnavailable 表示该端口没有可用实现（真实适配器未装配）。
var ErrUnavailable = errors.New("port: 没有可用的适配器")

// ErrInvalidRequest 表示请求缺少必填字段。
var ErrInvalidRequest = errors.New("port: 请求缺少必填字段")

// PaymentRequest 是发起支付/收款的统一入参。OutTradeNo 是业务侧幂等键（重复提交返回同一笔）。
type PaymentRequest struct {
	OutTradeNo string `json:"outTradeNo"`
	AmountCent int64  `json:"amountCent"`
	Currency   string `json:"currency"`
	Subject    string `json:"subject"`
	Channel    string `json:"channel"` // wechat / alipay / bank，具体取值由适配器解释
}

// PaymentResult 是支付结果。
type PaymentResult struct {
	Provider   string    `json:"provider"`
	OutTradeNo string    `json:"outTradeNo"`
	TradeNo    string    `json:"tradeNo"`
	Status     string    `json:"status"` // pending / succeeded / failed
	AmountCent int64     `json:"amountCent"`
	PaidAt     time.Time `json:"paidAt,omitempty"`
	Message    string    `json:"message,omitempty"`
}

// PaymentPort 是支付端口。
type PaymentPort interface {
	Create(ctx context.Context, req PaymentRequest) (*PaymentResult, error)
	Query(ctx context.Context, outTradeNo string) (*PaymentResult, error)
}

// WaybillRequest 是电子面单入参。
type WaybillRequest struct {
	OutBizNo     string `json:"outBizNo"`
	ReceiverName string `json:"receiverName"`
	Phone        string `json:"phone"`
	Address      string `json:"address"`
	WeightGram   int64  `json:"weightGram"`
	Carrier      string `json:"carrier"`
}

// WaybillResult 是电子面单结果。LabelURL 在 mock 里是占位地址；真实适配器返回面单 PDF/HTML 地址。
type WaybillResult struct {
	Provider   string    `json:"provider"`
	OutBizNo   string    `json:"outBizNo"`
	TrackingNo string    `json:"trackingNo"`
	LabelURL   string    `json:"labelUrl"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"createdAt"`
}

// WaybillPort 是电子面单端口。
type WaybillPort interface {
	Create(ctx context.Context, req WaybillRequest) (*WaybillResult, error)
}

// InvoiceItem 是发票明细行（金额为分）。
type InvoiceItem struct {
	Name       string `json:"name"`
	AmountCent int64  `json:"amountCent"`
	TaxRateBPS int64  `json:"taxRateBps"` // 万分比，13% = 1300
}

// InvoiceRequest 是开票入参。
type InvoiceRequest struct {
	OutBizNo   string        `json:"outBizNo"`
	Title      string        `json:"title"`
	TaxNo      string        `json:"taxNo"`
	AmountCent int64         `json:"amountCent"`
	Items      []InvoiceItem `json:"items"`
}

// InvoiceResult 是开票结果。
type InvoiceResult struct {
	Provider  string    `json:"provider"`
	OutBizNo  string    `json:"outBizNo"`
	InvoiceNo string    `json:"invoiceNo"`
	Status    string    `json:"status"` // issued / failed
	IssuedAt  time.Time `json:"issuedAt"`
	Message   string    `json:"message,omitempty"`
}

// InvoicePort 是开票端口。
type InvoicePort interface {
	Issue(ctx context.Context, req InvoiceRequest) (*InvoiceResult, error)
}

// ---- 注册表 ----
//
// 默认装 mock，适配器在 init() 里 SetXxx 覆盖。用全局注册表而不是依赖注入：
// 端口是进程级单例（一个实例只接一家支付商），业务侧不需要为它改构造函数。

var (
	mu      sync.RWMutex
	payment PaymentPort = NewMockPayment()
	waybill WaybillPort = NewMockWaybill()
	invoice InvoicePort = NewMockInvoice()
)

// Payment 返回当前支付实现。
func Payment() PaymentPort {
	mu.RLock()
	defer mu.RUnlock()
	return payment
}

// Waybill 返回当前电子面单实现。
func Waybill() WaybillPort {
	mu.RLock()
	defer mu.RUnlock()
	return waybill
}

// Invoice 返回当前开票实现。
func Invoice() InvoicePort {
	mu.RLock()
	defer mu.RUnlock()
	return invoice
}

// SetPayment / SetWaybill / SetInvoice 由适配器装配；传 nil 表示不可用。
func SetPayment(p PaymentPort) { mu.Lock(); payment = p; mu.Unlock() }
func SetWaybill(p WaybillPort) { mu.Lock(); waybill = p; mu.Unlock() }
func SetInvoice(p InvoicePort) { mu.Lock(); invoice = p; mu.Unlock() }

// Provider 返回某个端口的实现名（给运维探针看）。
func Provider(kind Kind) string {
	mu.RLock()
	defer mu.RUnlock()
	switch kind {
	case KindPayment:
		if payment == nil {
			return ""
		}
		return typeName(payment)
	case KindWaybill:
		if waybill == nil {
			return ""
		}
		return typeName(waybill)
	case KindInvoice:
		if invoice == nil {
			return ""
		}
		return typeName(invoice)
	}
	return ""
}
