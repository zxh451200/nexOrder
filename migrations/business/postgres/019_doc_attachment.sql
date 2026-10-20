-- biz_doc_attachment：单据附件。文件本体走框架文件模块（sys_file，tus 上传），这里只存与单据的关联；
-- owner_id/dept_id 是建单时的单据归属快照，列表按数据范围裁剪（与 sales 的 scopedDocs 同口径）。
-- 软删除表不建 DB 唯一索引与内置表同规格，但同一单据重复挂同一文件在服务层幂等。
CREATE TABLE biz_doc_attachment (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  doc_type VARCHAR(32) NOT NULL DEFAULT '',
  doc_id BIGINT NOT NULL DEFAULT 0,
  file_id VARCHAR(64) NOT NULL DEFAULT '',
  file_name VARCHAR(255) NOT NULL DEFAULT '',
  file_url VARCHAR(512) NOT NULL DEFAULT '',
  file_size BIGINT NOT NULL DEFAULT 0,
  mime_type VARCHAR(128) NOT NULL DEFAULT '',
  owner_id BIGINT NOT NULL DEFAULT 0,
  dept_id BIGINT NOT NULL DEFAULT 0,
  uploader_id BIGINT NOT NULL DEFAULT 0,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_doc_attachment_doc ON biz_doc_attachment (tenant_id, doc_type, doc_id);
CREATE INDEX idx_biz_doc_attachment_owner ON biz_doc_attachment (tenant_id, owner_id);
CREATE INDEX idx_biz_doc_attachment_deleted ON biz_doc_attachment (deleted_at);
