package partner

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"nextorder--git/core/response"
)

const (
	xlsxMIME       = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	importMaxBytes = 5 << 20
)

// ImportTemplate GET /partners/import-template
func (h *Handler) ImportTemplate(c *gin.Context) {
	data, err := TemplateXLSX()
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg(err.Error()))
		return
	}
	c.Header("Content-Disposition", `attachment; filename="partners-import-template.xlsx"`)
	c.Data(http.StatusOK, xlsxMIME, data)
}

// Import POST /partners/import（multipart，字段名 file）
func (h *Handler) Import(c *gin.Context) {
	fh, err := c.FormFile("file")
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("请上传文件（表单字段名 file）"))
		return
	}
	if fh.Size <= 0 {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("文件是空的"))
		return
	}
	if fh.Size > importMaxBytes {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("文件超过 5MB，请拆分后再导入"))
		return
	}
	f, err := fh.Open()
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("读取上传文件失败"))
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, importMaxBytes+1))
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("读取上传文件失败"))
		return
	}
	if len(data) > importMaxBytes {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg("文件超过 5MB，请拆分后再导入"))
		return
	}
	rows, perrs, err := ParseImport(data)
	if err != nil {
		response.Fail(c, response.BadRequest("error.bad_request").WithMsg(err.Error()))
		return
	}
	respond(c, h.svc.Import(c.Request.Context(), rows, perrs), nil)
}
