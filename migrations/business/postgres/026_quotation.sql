-- biz_quotation：报价单。只做价格承诺，不产生库存/往来变动；审核后可转销售订单。
CREATE TABLE biz_quotation (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  code VARCHAR(64) NOT NULL DEFAULT '',
  customer_id BIGINT NOT NULL DEFAULT 0,
  warehouse_id BIGINT NOT NULL DEFAULT 0,
  doc_date DATE NOT NULL,
  valid_until DATE NULL,
  status VARCHAR(32) NOT NULL DEFAULT '',
  owner_id BIGINT NOT NULL DEFAULT 0,
  dept_id BIGINT NOT NULL DEFAULT 0,
  period CHAR(7) NOT NULL DEFAULT '',
  total_qty_milli BIGINT NOT NULL DEFAULT 0,
  total_amount_cent BIGINT NOT NULL DEFAULT 0,
  discount_cent BIGINT NOT NULL DEFAULT 0,
  tax_cent BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_quotation_code ON biz_quotation (tenant_id, code);
CREATE INDEX idx_biz_quotation_date ON biz_quotation (tenant_id, doc_date, status);
CREATE INDEX idx_biz_quotation_owner ON biz_quotation (tenant_id, owner_id);
CREATE INDEX idx_biz_quotation_deleted ON biz_quotation (deleted_at);
CREATE TABLE biz_quotation_item (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  doc_id BIGINT NOT NULL DEFAULT 0,
  line_no INT NOT NULL DEFAULT 0,
  goods_id BIGINT NOT NULL DEFAULT 0,
  sku_id BIGINT NOT NULL DEFAULT 0,
  batch_id BIGINT NOT NULL DEFAULT 0,
  uom VARCHAR(64) NOT NULL DEFAULT '',
  qty_milli BIGINT NOT NULL DEFAULT 0,
  uom2 VARCHAR(64) NOT NULL DEFAULT '',
  qty2_milli BIGINT NOT NULL DEFAULT 0,
  unit_price_micro BIGINT NOT NULL DEFAULT 0,
  amount_cent BIGINT NOT NULL DEFAULT 0,
  discount_cent BIGINT NOT NULL DEFAULT 0,
  tax_rate_micro BIGINT NOT NULL DEFAULT 0,
  tax_cent BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE UNIQUE INDEX uk_biz_quotation_item_line ON biz_quotation_item (doc_id, line_no);
CREATE INDEX idx_biz_quotation_item_doc ON biz_quotation_item (tenant_id, doc_id);
