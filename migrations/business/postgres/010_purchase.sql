-- biz_purchase：采购订单主表，与销售单同构，两条单据链因此能共用 docflow 与结账拦截。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_purchase (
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
  supplier_id BIGINT NOT NULL DEFAULT 0,
  warehouse_id BIGINT NOT NULL DEFAULT 0,
  discount_cent BIGINT NOT NULL DEFAULT 0,
  tax_cent BIGINT NOT NULL DEFAULT 0,
  settled_cent BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_purchase_code ON biz_purchase (tenant_id, code);
CREATE INDEX idx_biz_purchase_date ON biz_purchase (tenant_id, doc_date, status);
CREATE INDEX idx_biz_purchase_owner ON biz_purchase (tenant_id, owner_id);
CREATE INDEX idx_biz_purchase_origin ON biz_purchase (tenant_id, origin_doc_id);
CREATE INDEX idx_biz_purchase_deleted ON biz_purchase (deleted_at);
CREATE INDEX idx_biz_purchase_supplier ON biz_purchase (tenant_id, supplier_id);
-- biz_purchase_item：采购订单明细行。明细行随主单生死，不做软删除，因此 (doc_id,line_no) 可直接建唯一索引。双单位 qty2/uom2 与单位换算表同时定稿，避免日后补列要做 DML 回填。 received_milli 支撑超收短收。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_purchase_item (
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
  received_milli BIGINT NOT NULL DEFAULT 0,
  returned_milli BIGINT NOT NULL DEFAULT 0,
  origin_line_id BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE UNIQUE INDEX uk_biz_purchase_item_line ON biz_purchase_item (doc_id, line_no);
CREATE INDEX idx_biz_purchase_item_goods ON biz_purchase_item (tenant_id, goods_id);
-- biz_purchase_return：采购退货单。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_purchase_return (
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
  supplier_id BIGINT NOT NULL DEFAULT 0,
  warehouse_id BIGINT NOT NULL DEFAULT 0,
  reason VARCHAR(255) NOT NULL DEFAULT '',
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_purchase_return_code ON biz_purchase_return (tenant_id, code);
CREATE INDEX idx_biz_purchase_return_date ON biz_purchase_return (tenant_id, doc_date, status);
CREATE INDEX idx_biz_purchase_return_owner ON biz_purchase_return (tenant_id, owner_id);
CREATE INDEX idx_biz_purchase_return_origin ON biz_purchase_return (tenant_id, origin_doc_id);
CREATE INDEX idx_biz_purchase_return_deleted ON biz_purchase_return (deleted_at);
CREATE INDEX idx_biz_purchase_return_supplier ON biz_purchase_return (tenant_id, supplier_id);
-- biz_purchase_return_item：采购退货明细行。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_purchase_return_item (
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
  origin_line_id BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE UNIQUE INDEX uk_biz_purchase_return_item_line ON biz_purchase_return_item (doc_id, line_no);
CREATE INDEX idx_biz_purchase_return_item_goods ON biz_purchase_return_item (tenant_id, goods_id);
