package integration

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"nextorder--git/core/response"
	"nextorder--git/internal/pkg/port"
)

// Service 只做一件事：按端口种类把请求转给 port 层，供运维探针验证适配器是否装配成功。
type Service struct{}

func NewService() *Service { return &Service{} }

// PortStatus 是一个端口的装配状态。
type PortStatus struct {
	Kind     string `json:"kind"`
	Provider string `json:"provider"`
	Mode     string `json:"mode"` // mock 表示当前没有真实适配器
}

// Status 返回三类端口当前实现。
func (s *Service) Status() []PortStatus {
	out := make([]PortStatus, 0, 3)
	for _, k := range []port.Kind{port.KindPayment, port.KindWaybill, port.KindInvoice} {
		p := port.Provider(k)
		mode := "adapter"
		if strings.HasPrefix(p, "port.Mock") {
			mode = "mock"
		}
		out = append(out, PortStatus{Kind: string(k), Provider: p, Mode: mode})
	}
	return out
}

// Probe 用一份请求体探测指定端口。请求体形状与 port 包里的 XxxRequest 一致。
func (s *Service) Probe(ctx context.Context, kind string, body []byte) (any, error) {
	k := port.Kind(strings.TrimSpace(kind))
	switch k {
	case port.KindPayment:
		var req port.PaymentRequest
		if err := decode(body, &req); err != nil {
			return nil, err
		}
		return call(port.Payment().Create(ctx, req))
	case port.KindWaybill:
		var req port.WaybillRequest
		if err := decode(body, &req); err != nil {
			return nil, err
		}
		return call(port.Waybill().Create(ctx, req))
	case port.KindInvoice:
		var req port.InvoiceRequest
		if err := decode(body, &req); err != nil {
			return nil, err
		}
		return call(port.Invoice().Issue(ctx, req))
	}
	return nil, response.BadRequest("error.bad_request").WithMsg("未知端口类型：" + kind + "（可选 payment / waybill / invoice）")
}

func decode(body []byte, out any) error {
	if len(body) == 0 {
		return response.BadRequest("error.bad_request").WithMsg("请求体不能为空")
	}
	if err := json.Unmarshal(body, out); err != nil {
		return response.BadRequest("error.bad_request").WithMsg("请求体不是合法 JSON")
	}
	return nil
}

func call[T any](v *T, err error) (any, error) {
	if err == nil {
		return v, nil
	}
	switch {
	case errors.Is(err, port.ErrInvalidRequest):
		return nil, response.BadRequest("error.bad_request").WithMsg("请求缺少必填字段（幂等键）")
	case errors.Is(err, port.ErrUnavailable):
		return nil, response.NotFound("error.not_found").WithMsg("该端口没有可用适配器")
	default:
		return nil, err
	}
}
