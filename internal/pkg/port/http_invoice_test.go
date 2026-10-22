package port

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestHTTPInvoiceSignsAndParses(t *testing.T) {
	const secret = "s3cr3t"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		ts, _ := strconv.ParseInt(r.Header.Get("X-Timestamp"), 10, 64)
		if got, want := r.Header.Get("X-Signature"), Sign(secret, "app-1", ts, body); got != want {
			t.Errorf("签名不一致：got %s want %s", got, want)
		}
		if r.URL.Path != "/invoice/issue" {
			t.Errorf("路径应为 /invoice/issue，实际 %s", r.URL.Path)
		}
		var req InvoiceRequest
		if err := json.Unmarshal(body, &req); err != nil {
			t.Errorf("请求体不是合法 JSON: %v", err)
		}
		if req.OutBizNo != "IV-1" {
			t.Errorf("OutBizNo 丢失: %+v", req)
		}
		_ = json.NewEncoder(w).Encode(InvoiceResult{
			InvoiceNo: "E-INV-1", Status: "issued", IssuedAt: time.Now().UTC(),
		})
	}))
	defer srv.Close()

	h := HTTPInvoice{Client: Client{BaseURL: srv.URL, AppID: "app-1", Secret: secret, HTTP: srv.Client()}}
	res, err := h.Issue(context.Background(), InvoiceRequest{OutBizNo: "IV-1", Title: "测试", AmountCent: 100})
	if err != nil {
		t.Fatalf("开票失败: %v", err)
	}
	if res.InvoiceNo != "E-INV-1" || res.Status != "issued" || res.Provider != "http" {
		t.Fatalf("结果解析不对: %+v", res)
	}
	if _, err := h.Issue(context.Background(), InvoiceRequest{}); err != ErrInvalidRequest {
		t.Fatalf("缺幂等键应返回 ErrInvalidRequest，实际 %v", err)
	}
}
