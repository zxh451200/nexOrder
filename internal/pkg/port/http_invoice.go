package port

import (
	"context"
	"os"
	"strings"
)

// HTTPInvoice 是通用开票适配器：走统一的 HMAC 签名 HTTP 协议，不绑定具体厂商。
//
// 部署方配置：
//
//	NEXADMIN_BIZ_INVOICE_URL      服务商网关地址（http/https）
//	NEXADMIN_BIZ_INVOICE_APP_ID   应用 ID
//	NEXADMIN_BIZ_INVOICE_SECRET   签名密钥
//	NEXADMIN_BIZ_INVOICE_PATH     可选，默认 /invoice/issue
//
// 服务商返回 InvoiceResult 形状的 JSON；真实厂商的字段差异应在网关侧适配，
// 或另写一个实现 InvoicePort 的适配器替换本类型——业务侧不感知。
type HTTPInvoice struct {
	Client Client
	Path   string
}

func (h HTTPInvoice) Issue(ctx context.Context, req InvoiceRequest) (*InvoiceResult, error) {
	if strings.TrimSpace(req.OutBizNo) == "" {
		return nil, ErrInvalidRequest
	}
	var out InvoiceResult
	path := strings.TrimSpace(h.Path)
	if path == "" {
		path = "/invoice/issue"
	}
	if err := h.Client.PostJSON(ctx, path, req, &out); err != nil {
		return nil, err
	}
	if out.Provider == "" {
		out.Provider = "http"
	}
	if out.OutBizNo == "" {
		out.OutBizNo = req.OutBizNo
	}
	if out.Status == "" {
		out.Status = "issued"
	}
	return &out, nil
}

func init() {
	url := strings.TrimSpace(os.Getenv("NEXADMIN_BIZ_INVOICE_URL"))
	if url == "" {
		return // 没配地址就保留 mock，开发环境不需要外部服务
	}
	path := strings.TrimSpace(os.Getenv("NEXADMIN_BIZ_INVOICE_PATH"))
	if path == "" {
		path = "/invoice/issue"
	}
	SetInvoice(HTTPInvoice{Path: path, Client: Client{
		BaseURL: url,
		AppID:   strings.TrimSpace(os.Getenv("NEXADMIN_BIZ_INVOICE_APP_ID")),
		Secret:  strings.TrimSpace(os.Getenv("NEXADMIN_BIZ_INVOICE_SECRET")),
	}})
}
