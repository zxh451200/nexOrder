package port

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

func typeName(v any) string {
	return fmt.Sprintf("%T", v)
}

// Sign 计算请求签名：HMAC-SHA256(secret, appID + "\n" + timestamp + "\n" + body)。
// 适配器与服务端用同一份算法核对；时间戳用于防重放，窗口由服务端决定。
func Sign(secret, appID string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%s\n%d\n", appID, timestamp)
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// Client 是真实适配器的签名 HTTP 客户端。只用标准库，不引厂商 SDK。
type Client struct {
	BaseURL string
	AppID   string
	Secret  string
	HTTP    *http.Client
}

// PostJSON 发出签名请求。headers 固定 X-App-Id / X-Timestamp / X-Signature。
// BaseURL 由运维配置，不接受请求传入；这里仍校验 scheme，避免把密钥发到 file:// 之类的位置。
func (c *Client) PostJSON(ctx context.Context, path string, in, out any) error {
	u, err := url.Parse(c.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("port: BaseURL 必须是 http(s) 地址")
	}
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	ts := time.Now().Unix()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-App-Id", c.AppID)
	req.Header.Set("X-Timestamp", strconv.FormatInt(ts, 10))
	req.Header.Set("X-Signature", Sign(c.Secret, c.AppID, ts, body))
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("port: 上游返回 %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// ---- mock 实现 ----

type mockStore struct {
	mu   sync.Mutex
	pay  map[string]*PaymentResult
	bill map[string]*WaybillResult
	inv  map[string]*InvoiceResult
}

var mock = &mockStore{pay: map[string]*PaymentResult{}, bill: map[string]*WaybillResult{}, inv: map[string]*InvoiceResult{}}

// MockPayment 是支付 mock：按 OutTradeNo 幂等，状态固定 succeeded。
type MockPayment struct{}

func NewMockPayment() PaymentPort { return MockPayment{} }

func (MockPayment) Create(_ context.Context, req PaymentRequest) (*PaymentResult, error) {
	if req.OutTradeNo == "" {
		return nil, ErrInvalidRequest
	}
	mock.mu.Lock()
	defer mock.mu.Unlock()
	if r, ok := mock.pay[req.OutTradeNo]; ok {
		return r, nil
	}
	r := &PaymentResult{Provider: "mock", OutTradeNo: req.OutTradeNo, TradeNo: mockNo("PAY", req.OutTradeNo),
		Status: "succeeded", AmountCent: req.AmountCent, PaidAt: time.Now().UTC(), Message: "mock payment"}
	mock.pay[req.OutTradeNo] = r
	return r, nil
}

func (MockPayment) Query(_ context.Context, outTradeNo string) (*PaymentResult, error) {
	mock.mu.Lock()
	defer mock.mu.Unlock()
	if r, ok := mock.pay[outTradeNo]; ok {
		return r, nil
	}
	return nil, ErrUnavailable
}

// MockWaybill 是电子面单 mock：返回固定格式的运单号与占位面单地址。
type MockWaybill struct{}

func NewMockWaybill() WaybillPort { return MockWaybill{} }

func (MockWaybill) Create(_ context.Context, req WaybillRequest) (*WaybillResult, error) {
	if req.OutBizNo == "" {
		return nil, ErrInvalidRequest
	}
	mock.mu.Lock()
	defer mock.mu.Unlock()
	if r, ok := mock.bill[req.OutBizNo]; ok {
		return r, nil
	}
	r := &WaybillResult{Provider: "mock", OutBizNo: req.OutBizNo, TrackingNo: mockNo("WAY", req.OutBizNo),
		LabelURL: "/mock/waybill/" + req.OutBizNo + ".pdf", Status: "created", CreatedAt: time.Now().UTC()}
	mock.bill[req.OutBizNo] = r
	return r, nil
}

// MockInvoice 是开票 mock：按 OutBizNo 幂等，状态固定 issued。
type MockInvoice struct{}

func NewMockInvoice() InvoicePort { return MockInvoice{} }

func (MockInvoice) Issue(_ context.Context, req InvoiceRequest) (*InvoiceResult, error) {
	if req.OutBizNo == "" {
		return nil, ErrInvalidRequest
	}
	mock.mu.Lock()
	defer mock.mu.Unlock()
	if r, ok := mock.inv[req.OutBizNo]; ok {
		return r, nil
	}
	r := &InvoiceResult{Provider: "mock", OutBizNo: req.OutBizNo, InvoiceNo: mockNo("INV", req.OutBizNo),
		Status: "issued", IssuedAt: time.Now().UTC(), Message: "mock invoice"}
	mock.inv[req.OutBizNo] = r
	return r, nil
}

// ResetMocks 清空 mock 状态（测试用；生产没有调用点）。
func ResetMocks() {
	mock.mu.Lock()
	defer mock.mu.Unlock()
	mock.pay = map[string]*PaymentResult{}
	mock.bill = map[string]*WaybillResult{}
	mock.inv = map[string]*InvoiceResult{}
}

func mockNo(prefix, key string) string {
	sum := sha256.Sum256([]byte(prefix + ":" + key))
	return prefix + "-" + hex.EncodeToString(sum[:])[:12]
}
