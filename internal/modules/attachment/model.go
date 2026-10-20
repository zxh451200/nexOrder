package attachment

import (
	"time"

	"nextorder--git/core/database"
	"nextorder--git/pkg/idgen"
)

// DocAttachment 对应 biz_doc_attachment：文件本体在框架 sys_file，这里只存关联与归属快照。
type DocAttachment struct {
	database.TenantModel
	DocType    string   `gorm:"column:doc_type;not null"`
	DocID      idgen.ID `gorm:"column:doc_id;not null"`
	FileID     string   `gorm:"column:file_id;not null"`
	FileName   string   `gorm:"column:file_name;not null"`
	FileURL    string   `gorm:"column:file_url;not null"`
	FileSize   int64    `gorm:"column:file_size;not null"`
	MimeType   string   `gorm:"column:mime_type;not null"`
	OwnerID    idgen.ID `gorm:"column:owner_id"`
	DeptID     idgen.ID `gorm:"column:dept_id"`
	UploaderID idgen.ID `gorm:"column:uploader_id"`
}

func (DocAttachment) TableName() string { return "biz_doc_attachment" }

// View 是给前端的投影；文件地址直接来自 sys_file，不二次签发。
type View struct {
	ID         idgen.ID  `json:"id"`
	DocType    string    `json:"docType"`
	DocID      idgen.ID  `json:"docId"`
	FileID     string    `json:"fileId"`
	Name       string    `json:"name"`
	URL        string    `json:"url"`
	Size       int64     `json:"size"`
	MimeType   string    `json:"mimeType"`
	UploaderID idgen.ID  `json:"uploaderId"`
	CreatedAt  time.Time `json:"createdAt"`
}
