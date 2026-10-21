package integration

import (
	"context"
	"encoding/json"
	"testing"

	"nextorder--git/internal/pkg/port"
)

// TestProbeRoutesToPorts 三类端口的探针都要真正调用 port 实现，未知类型要报 400。
func TestProbeRoutesToPorts(t *testing.T) {
	port.ResetMocks()
	svc := NewService()
	ctx := context.Background()

	pay, err := svc.Probe(ctx, "payment", []byte(`{"outTradeNo":"P-PROBE-1","amountCent":100,"subject":"测试"}`))
	if err != nil {
		t.Fatalf("支付探针失败: %v", err)
	}
	if pay.(*port.PaymentResult).TradeNo == "" {
		t.Fatal("支付探针没有返回交易号")
	}
	wb, err := svc.Probe(ctx, "waybill", []byte(`{"outBizNo":"W-PROBE-1","receiverName":"张三"}`))
	if err != nil || wb.(*port.WaybillResult).TrackingNo == "" {
		t.Fatalf("面单探针失败: %+v %v", wb, err)
	}
	inv, err := svc.Probe(ctx, "invoice", []byte(`{"outBizNo":"I-PROBE-1","amountCent":100}`))
	if err != nil || inv.(*port.InvoiceResult).Status != "issued" {
		t.Fatalf("开票探针失败: %+v %v", inv, err)
	}

	if _, err := svc.Probe(ctx, "nope", []byte(`{}`)); err == nil {
		t.Fatal("未知端口类型应被拒")
	}
	if _, err := svc.Probe(ctx, "payment", []byte(`{bad`)); err == nil {
		t.Fatal("非法 JSON 应被拒")
	}
	if _, err := svc.Probe(ctx, "payment", []byte(`{"amountCent":1}`)); err == nil {
		t.Fatal("缺幂等键应被拒")
	}

	status := svc.Status()
	if len(status) != 3 {
		t.Fatalf("应返回三类端口，实际 %+v", status)
	}
	raw, _ := json.Marshal(status)
	if len(raw) == 0 {
		t.Fatal("状态不可序列化")
	}
}
