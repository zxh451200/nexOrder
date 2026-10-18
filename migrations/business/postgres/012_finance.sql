-- biz_bill：往来账单：应收/应付/预收/预付同表，direction 区分。settled_cent 是已核销冗余，必须与 biz_settle 合计核对得上。账龄走 due_date；is_opening 标记期初余额。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_bill (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  code VARCHAR(64) NOT NULL DEFAULT '',
  doc_date DATE NOT NULL,
  status VARCHAR(32) NOT NULL DEFAULT '',
  owner_id BIGINT NOT NULL DEFAULT 0,
  dept_id BIGINT NOT NULL DEFAULT 0,
  period CHAR(7) NOT NULL DEFAULT '',
  origin_doc_type VARCHAR(64) NOT NULL DEFAULT '',
  origin_doc_id BIGINT NOT NULL DEFAULT 0,
  total_qty_milli BIGINT NOT NULL DEFAULT 0,
  total_amount_cent BIGINT NOT NULL DEFAULT 0,
  partner_id BIGINT NOT NULL DEFAULT 0,
  direction VARCHAR(64) NOT NULL DEFAULT '',
  due_date DATE NULL,
  currency CHAR(3) NOT NULL DEFAULT 'CNY',
  amount_cent BIGINT NOT NULL DEFAULT 0,
  settled_cent BIGINT NOT NULL DEFAULT 0,
  is_opening BOOLEAN NOT NULL DEFAULT FALSE,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_bill_code ON biz_bill (tenant_id, code);
CREATE INDEX idx_biz_bill_date ON biz_bill (tenant_id, doc_date, status);
CREATE INDEX idx_biz_bill_owner ON biz_bill (tenant_id, owner_id);
CREATE INDEX idx_biz_bill_origin ON biz_bill (tenant_id, origin_doc_id);
CREATE INDEX idx_biz_bill_deleted ON biz_bill (deleted_at);
CREATE INDEX idx_biz_bill_partner ON biz_bill (tenant_id, partner_id, direction, status);
CREATE INDEX idx_biz_bill_due ON biz_bill (tenant_id, due_date, settled_cent);
-- biz_bill_item：账单明细行。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_bill_item (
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
  cost_micro BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE UNIQUE INDEX uk_biz_bill_item_line ON biz_bill_item (doc_id, line_no);
-- biz_payment：收付款单。核销关系落在 biz_settle（见 008_settlement），这里不留 bill_id，避免一笔收款核销多张账单时无处可放。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_payment (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  code VARCHAR(64) NOT NULL DEFAULT '',
  doc_date DATE NOT NULL,
  status VARCHAR(32) NOT NULL DEFAULT '',
  owner_id BIGINT NOT NULL DEFAULT 0,
  dept_id BIGINT NOT NULL DEFAULT 0,
  period CHAR(7) NOT NULL DEFAULT '',
  origin_doc_type VARCHAR(64) NOT NULL DEFAULT '',
  origin_doc_id BIGINT NOT NULL DEFAULT 0,
  total_qty_milli BIGINT NOT NULL DEFAULT 0,
  total_amount_cent BIGINT NOT NULL DEFAULT 0,
  partner_id BIGINT NOT NULL DEFAULT 0,
  direction VARCHAR(64) NOT NULL DEFAULT '',
  amount_cent BIGINT NOT NULL DEFAULT 0,
  method VARCHAR(64) NOT NULL DEFAULT '',
  account VARCHAR(120) NOT NULL DEFAULT '',
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_payment_code ON biz_payment (tenant_id, code);
CREATE INDEX idx_biz_payment_date ON biz_payment (tenant_id, doc_date, status);
CREATE INDEX idx_biz_payment_owner ON biz_payment (tenant_id, owner_id);
CREATE INDEX idx_biz_payment_origin ON biz_payment (tenant_id, origin_doc_id);
CREATE INDEX idx_biz_payment_deleted ON biz_payment (deleted_at);
CREATE INDEX idx_biz_payment_partner ON biz_payment (tenant_id, partner_id, direction);
