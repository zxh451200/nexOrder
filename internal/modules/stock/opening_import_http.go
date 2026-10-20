package stock

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"nextorder--git/core/response"
)

const (
	openingXLSXMime = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	openingMaxBytes = 5 << 20
)

// OpeningImportTemplate GET /stock/opening/import-template
func (h *Handler) OpeningImportTemplate(c *gin.Context) {
	data, err := OpeningTemplateXLSX()
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg(err.Error()))
		return
	}
	c.Header("Content-Disposition", `attachment; filename="opening-stock-template.xlsx"`)
	c.Data(http.StatusOK, openingXLSXMime, data)
}

// OpeningImport POST /stock/opening/import（multipart，字段名 file）
func (h *Handler) OpeningImport(c *gin.Context) {
	sc, ok := h.resolveScope(c)
	if !ok {
		return
	}
	fh, err := c.FormFile("file")
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("请上传文件（表单字段名 file）"))
		return
	}
	if fh.Size <= 0 || fh.Size > openingMaxBytes {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("文件为空或超过 5MB"))
		return
	}
	f, err := fh.Open()
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("读取上传文件失败"))
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, openingMaxBytes+1))
	if err != nil || len(data) > openingMaxBytes {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("读取上传文件失败或文件超过 5MB"))
		return
	}
	rows, perrs, err := ParseOpeningImport(data)
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg(err.Error()))
		return
	}
	res, err := h.svc.ImportOpening(c.Request.Context(), rows, sc)
	if err != nil {
		response.Fail(c, err)
		return
	}
	merged := make([]OpeningImportError, 0, len(perrs)+len(res.Errors))
	merged = append(merged, perrs...)
	merged = append(merged, res.Errors...)
	res.Errors = merged
	response.OK(c, res)
}
