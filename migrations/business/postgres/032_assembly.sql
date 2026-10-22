-- 组装拆装：物料清单（BOM）+ 组装/拆装单。
-- 组装单不动采购/销售价格，只按 BOM 比例驱动库存：组件出、成品入（或反向）。
-- 数量/成本沿用全局定点口径：qty_milli=1e-3、unit_cost_micro=1e-4 元、amount_cent=分。
CREATE TABLE biz_goods_bom (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  code VARCHAR(64) NOT NULL DEFAULT '',
  goods_id BIGINT NOT NULL DEFAULT 0,
  name VARCHAR(120) NOT NULL DEFAULT '',
  output_qty_milli BIGINT NOT NULL DEFAULT 1000,
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE TABLE biz_goods_bom_item (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  bom_id BIGINT NOT NULL DEFAULT 0,
  line_no INT NOT NULL DEFAULT 0,
  goods_id BIGINT NOT NULL DEFAULT 0,
  qty_milli BIGINT NOT NULL DEFAULT 0,
  loss_rate_micro BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE TABLE biz_assembly (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  code VARCHAR(64) NOT NULL DEFAULT '',
  doc_type VARCHAR(32) NOT NULL DEFAULT '',
  doc_date DATE NOT NULL,
  status VARCHAR(32) NOT NULL DEFAULT '',
  owner_id BIGINT NOT NULL DEFAULT 0,
  dept_id BIGINT NOT NULL DEFAULT 0,
  period CHAR(7) NOT NULL DEFAULT '',
  warehouse_id BIGINT NOT NULL DEFAULT 0,
  location_id BIGINT NOT NULL DEFAULT 0,
  bom_id BIGINT NOT NULL DEFAULT 0,
  product_id BIGINT NOT NULL DEFAULT 0,
  batch_id BIGINT NOT NULL DEFAULT 0,
  qty_milli BIGINT NOT NULL DEFAULT 0,
  total_qty_milli BIGINT NOT NULL DEFAULT 0,
  total_amount_cent BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE TABLE biz_assembly_item (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  doc_id BIGINT NOT NULL DEFAULT 0,
  line_no INT NOT NULL DEFAULT 0,
  direction VARCHAR(8) NOT NULL DEFAULT '',
  goods_id BIGINT NOT NULL DEFAULT 0,
  batch_id BIGINT NOT NULL DEFAULT 0,
  qty_milli BIGINT NOT NULL DEFAULT 0,
  unit_cost_micro BIGINT NOT NULL DEFAULT 0,
  amount_cent BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_goods_bom_goods ON biz_goods_bom (tenant_id, goods_id, enabled);
CREATE INDEX idx_biz_goods_bom_code ON biz_goods_bom (tenant_id, code);
CREATE INDEX idx_biz_goods_bom_deleted ON biz_goods_bom (deleted_at);
CREATE UNIQUE INDEX uk_biz_goods_bom_item_line ON biz_goods_bom_item (bom_id, line_no);
CREATE INDEX idx_biz_goods_bom_item_goods ON biz_goods_bom_item (tenant_id, goods_id);
CREATE INDEX idx_biz_assembly_code ON biz_assembly (tenant_id, code);
CREATE INDEX idx_biz_assembly_date ON biz_assembly (tenant_id, doc_date, status);
CREATE INDEX idx_biz_assembly_owner ON biz_assembly (tenant_id, owner_id);
CREATE INDEX idx_biz_assembly_wh ON biz_assembly (tenant_id, warehouse_id);
CREATE INDEX idx_biz_assembly_deleted ON biz_assembly (deleted_at);
CREATE UNIQUE INDEX uk_biz_assembly_item_line ON biz_assembly_item (doc_id, line_no);
CREATE INDEX idx_biz_assembly_item_goods ON biz_assembly_item (tenant_id, goods_id);
