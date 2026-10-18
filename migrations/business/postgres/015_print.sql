-- biz_print_template：打印模板。elements 为元素数组 JSON（key/x/y/w/h/font_size/bold/align/format/source），source 取自主表、明细行、聚合三个命名空间。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_print_template (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  code VARCHAR(64) NOT NULL DEFAULT '',
  name VARCHAR(120) NOT NULL DEFAULT '',
  doc_type VARCHAR(64) NOT NULL DEFAULT '',
  page_size VARCHAR(32) NOT NULL DEFAULT 'A4',
  orientation VARCHAR(16) NOT NULL DEFAULT 'portrait',
  margin_top_mm INT NOT NULL DEFAULT 10,
  margin_bottom_mm INT NOT NULL DEFAULT 10,
  margin_left_mm INT NOT NULL DEFAULT 10,
  margin_right_mm INT NOT NULL DEFAULT 10,
  header_text TEXT,
  footer_text TEXT,
  show_logo BOOLEAN NOT NULL DEFAULT FALSE,
  elements TEXT,
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_print_template_code ON biz_print_template (tenant_id, code);
CREATE INDEX idx_biz_print_template_doctype ON biz_print_template (tenant_id, doc_type, enabled);
CREATE INDEX idx_biz_print_template_deleted ON biz_print_template (deleted_at);
-- biz_print_log：打印留痕：重印可追溯，仓库发货纠纷里常被要求的一项。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_print_log (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  doc_type VARCHAR(64) NOT NULL DEFAULT '',
  doc_id BIGINT NOT NULL DEFAULT 0,
  doc_code VARCHAR(64) NOT NULL DEFAULT '',
  template_code VARCHAR(64) NOT NULL DEFAULT '',
  operator_id BIGINT NOT NULL DEFAULT 0,
  copies INT NOT NULL DEFAULT 1,
  file_id BIGINT NOT NULL DEFAULT 0,
  printed_at TIMESTAMP(3) NOT NULL,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_print_log_doc ON biz_print_log (tenant_id, doc_type, doc_id);
CREATE INDEX idx_biz_print_log_time ON biz_print_log (tenant_id, printed_at);
