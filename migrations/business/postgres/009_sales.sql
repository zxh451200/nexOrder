-- biz_sales：销售订单主表。单据主表：金额/数量一律 BIGINT 定点（分、1e-3、1e-4），因为生成器的 float 会落成 DOUBLE。period 冗余存所属会计期间，结账拦截按它判定期。软删除表不建 DB 唯一索引（与内置 sys_user 同规格），单号重复由服务层拦。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_sales (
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
  customer_id BIGINT NOT NULL DEFAULT 0,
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
CREATE INDEX idx_biz_sales_code ON biz_sales (tenant_id, code);
CREATE INDEX idx_biz_sales_date ON biz_sales (tenant_id, doc_date, status);
CREATE INDEX idx_biz_sales_owner ON biz_sales (tenant_id, owner_id);
CREATE INDEX idx_biz_sales_origin ON biz_sales (tenant_id, origin_doc_id);
CREATE INDEX idx_biz_sales_deleted ON biz_sales (deleted_at);
CREATE INDEX idx_biz_sales_customer ON biz_sales (tenant_id, customer_id);
-- biz_sales_item：销售订单明细行。明细行随主单生死，不做软删除，因此 (doc_id,line_no) 可直接建唯一索引。双单位 qty2/uom2 与单位换算表同时定稿，避免日后补列要做 DML 回填。 delivered_milli/returned_milli 支撑部分发货与退货累加，origin_line_id 让退货行指回原销售行。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_sales_item (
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
  delivered_milli BIGINT NOT NULL DEFAULT 0,
  returned_milli BIGINT NOT NULL DEFAULT 0,
  origin_line_id BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE UNIQUE INDEX uk_biz_sales_item_line ON biz_sales_item (doc_id, line_no);
CREATE INDEX idx_biz_sales_item_goods ON biz_sales_item (tenant_id, goods_id);
-- biz_sales_return：销售退货单。与主表同构但方向相反；独立建表是因为退货要同时回写库存、冲减应收并走自己的审批。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_sales_return (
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
  customer_id BIGINT NOT NULL DEFAULT 0,
  warehouse_id BIGINT NOT NULL DEFAULT 0,
  reason VARCHAR(255) NOT NULL DEFAULT '',
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_sales_return_code ON biz_sales_return (tenant_id, code);
CREATE INDEX idx_biz_sales_return_date ON biz_sales_return (tenant_id, doc_date, status);
CREATE INDEX idx_biz_sales_return_owner ON biz_sales_return (tenant_id, owner_id);
CREATE INDEX idx_biz_sales_return_origin ON biz_sales_return (tenant_id, origin_doc_id);
CREATE INDEX idx_biz_sales_return_deleted ON biz_sales_return (deleted_at);
CREATE INDEX idx_biz_sales_return_customer ON biz_sales_return (tenant_id, customer_id);
-- biz_sales_return_item：销售退货明细行。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_sales_return_item (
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
CREATE UNIQUE INDEX uk_biz_sales_return_item_line ON biz_sales_return_item (doc_id, line_no);
CREATE INDEX idx_biz_sales_return_item_goods ON biz_sales_return_item (tenant_id, goods_id);
