package port

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestMockPortsAreIdempotent mock 按业务幂等键返回同一结果，重复提交不会产生第二笔。
func TestMockPortsAreIdempotent(t *testing.T) {
	ResetMocks()
	pay := NewMockPayment()
	a, err := pay.Create(context.Background(), PaymentRequest{OutTradeNo: "PAY-1", AmountCent: 100})
	if err != nil {
		t.Fatalf("支付失败: %v", err)
	}
	b, _ := pay.Create(context.Background(), PaymentRequest{OutTradeNo: "PAY-1", AmountCent: 999})
	if a.TradeNo != b.TradeNo || b.AmountCent != 100 {
		t.Fatalf("重复支付应返回同一笔，实际 %+v vs %+v", a, b)
	}
	if q, err := pay.Query(context.Background(), "PAY-1"); err != nil || q.TradeNo != a.TradeNo {
		t.Fatalf("查单失败: %+v %v", q, err)
	}
	if _, err := pay.Query(context.Background(), "PAY-404"); err != ErrUnavailable {
		t.Fatalf("未知单应返回 ErrUnavailable，实际 %v", err)
	}
	if _, err := pay.Create(context.Background(), PaymentRequest{}); err != ErrInvalidRequest {
		t.Fatalf("缺幂等键应返回 ErrInvalidRequest，实际 %v", err)
	}

	wb := NewMockWaybill()
	w1, err := wb.Create(context.Background(), WaybillRequest{OutBizNo: "WAY-1"})
	if err != nil {
		t.Fatalf("面单失败: %v", err)
	}
	w2, _ := wb.Create(context.Background(), WaybillRequest{OutBizNo: "WAY-1"})
	if w1.TrackingNo != w2.TrackingNo || w1.LabelURL == "" {
		t.Fatalf("面单应幂等且带面单地址，实际 %+v", w1)
	}

	inv := NewMockInvoice()
	i1, err := inv.Issue(context.Background(), InvoiceRequest{OutBizNo: "INV-1", AmountCent: 100})
	if err != nil || i1.Status != "issued" {
		t.Fatalf("开票失败: %+v %v", i1, err)
	}
	if Provider(KindPayment) == "" || Provider(KindWaybill) == "" || Provider(KindInvoice) == "" {
		t.Fatal("默认应装配 mock 实现")
	}
}

// TestSignedClient 真实适配器的签名客户端：服务端按同一算法校验签名与时间戳。
func TestSignedClient(t *testing.T) {
	const secret, appID = "s3cret", "app-1"
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		gotBody = body
		ts := r.Header.Get("X-Timestamp")
		want := Sign(secret, appID, parseInt(ts), body)
		if r.Header.Get("X-Signature") != want || r.Header.Get("X-App-Id") != appID {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("bad signature"))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, AppID: appID, Secret: secret}
	var out struct {
		OK bool `json:"ok"`
	}
	if err := c.PostJSON(context.Background(), "/pay", map[string]any{"a": 1}, &out); err != nil {
		t.Fatalf("签名请求失败: %v", err)
	}
	if !out.OK || len(gotBody) == 0 {
		t.Fatalf("响应未解析: %+v body=%s", out, gotBody)
	}
	if err := json.Unmarshal(gotBody, &map[string]any{}); err != nil {
		t.Fatalf("请求体不是 JSON: %v", err)
	}

	bad := &Client{BaseURL: srv.URL, AppID: appID, Secret: "wrong"}
	if err := bad.PostJSON(context.Background(), "/pay", map[string]any{}, &out); err == nil {
		t.Fatal("错误密钥竟然通过签名校验")
	}
	if err := (&Client{BaseURL: "file:///etc/passwd"}).PostJSON(context.Background(), "/x", map[string]any{}, &out); err == nil {
		t.Fatal("非 http(s) 的 BaseURL 应被拒")
	}
}

func parseInt(s string) int64 {
	var n int64
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int64(r-'0')
	}
	return n
}
