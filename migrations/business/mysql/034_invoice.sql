-- 发票与出入库勾稽：发票主表、勾稽关系、暂估到票时的成本差额明细。
-- 一张发票可勾多张出入库单；勾稽金额受单据金额与发票金额双向约束，在服务层校验。
-- 暂估入库单在「到票结清」时把 发票金额 - 单据金额 按明细金额比例分摊，落到 adjust 表并调库存成本。
CREATE TABLE biz_invoice (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  code VARCHAR(64) NOT NULL DEFAULT '',
  invoice_no VARCHAR(64) NOT NULL DEFAULT '',
  direction VARCHAR(16) NOT NULL DEFAULT '',
  partner_id BIGINT NOT NULL DEFAULT 0,
  doc_date DATE NOT NULL,
  amount_cent BIGINT NOT NULL DEFAULT 0,
  tax_cent BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(32) NOT NULL DEFAULT '',
  owner_id BIGINT NOT NULL DEFAULT 0,
  dept_id BIGINT NOT NULL DEFAULT 0,
  period CHAR(7) NOT NULL DEFAULT '',
  remark TEXT,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  deleted_at DATETIME(3) NULL,
  PRIMARY KEY (id)
);
CREATE TABLE biz_invoice_link (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  invoice_id BIGINT NOT NULL DEFAULT 0,
  doc_type VARCHAR(32) NOT NULL DEFAULT '',
  doc_id BIGINT NOT NULL DEFAULT 0,
  doc_code VARCHAR(64) NOT NULL DEFAULT '',
  amount_cent BIGINT NOT NULL DEFAULT 0,
  adjust_cent BIGINT NOT NULL DEFAULT 0,
  was_estimated TINYINT(1) NOT NULL DEFAULT FALSE,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE TABLE biz_invoice_adjust (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  invoice_id BIGINT NOT NULL DEFAULT 0,
  link_id BIGINT NOT NULL DEFAULT 0,
  goods_id BIGINT NOT NULL DEFAULT 0,
  warehouse_id BIGINT NOT NULL DEFAULT 0,
  batch_id BIGINT NOT NULL DEFAULT 0,
  amount_cent BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id)
);
ALTER TABLE biz_purchase ADD COLUMN estimated TINYINT(1) NOT NULL DEFAULT FALSE;
ALTER TABLE biz_stock_doc ADD COLUMN estimated TINYINT(1) NOT NULL DEFAULT FALSE;
ALTER TABLE biz_stock_doc ADD COLUMN invoiced_cent BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_biz_invoice_code ON biz_invoice (tenant_id, code);
CREATE INDEX idx_biz_invoice_partner ON biz_invoice (tenant_id, partner_id, direction, status);
CREATE INDEX idx_biz_invoice_date ON biz_invoice (tenant_id, doc_date, status);
CREATE INDEX idx_biz_invoice_deleted ON biz_invoice (deleted_at);
CREATE INDEX idx_biz_invoice_link_invoice ON biz_invoice_link (tenant_id, invoice_id);
CREATE INDEX idx_biz_invoice_link_doc ON biz_invoice_link (tenant_id, doc_type, doc_id);
CREATE INDEX idx_biz_invoice_adjust_invoice ON biz_invoice_adjust (tenant_id, invoice_id);
CREATE INDEX idx_biz_invoice_adjust_link ON biz_invoice_adjust (tenant_id, link_id);
