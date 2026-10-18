-- 业务表 biz_stock + biz_stock_ledger + biz_stock_cost_layer：进销存 P1「六个返工项」定稿（手写迁移，非 add module 产物）。
-- 库存台账、流水与成本层（返工项 2、4）：数量与成本一律 BIGINT 定点（qty_milli=1e-3、unit_cost_micro=1e-4、amount_cent=分），因为生成器的 float 会落成 DOUBLE。流水 qty_milli 允许负数以支持红字冲销；idem_key 用 NULL 而不是空串，让唯一索引只约束真正带幂等键的行（NULL 在 MySQL 与 PG 唯一索引中都互不相等）。
-- 迁移只建表、不写数据；初始行由 setup.Seeder 落。
CREATE TABLE biz_stock (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  goods_id BIGINT NOT NULL DEFAULT 0,
  warehouse_id BIGINT NOT NULL DEFAULT 0,
  batch_id BIGINT NOT NULL DEFAULT 0,
  qty_milli BIGINT NOT NULL DEFAULT 0,
  avg_unit_cost_micro BIGINT NOT NULL DEFAULT 0,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE TABLE biz_stock_ledger (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  doc_type VARCHAR(64) NOT NULL DEFAULT '',
  doc_id BIGINT NOT NULL DEFAULT 0,
  doc_code VARCHAR(64) NOT NULL DEFAULT '',
  line_id BIGINT NOT NULL DEFAULT 0,
  goods_id BIGINT NOT NULL DEFAULT 0,
  warehouse_id BIGINT NOT NULL DEFAULT 0,
  batch_id BIGINT NOT NULL DEFAULT 0,
  qty_milli BIGINT NOT NULL DEFAULT 0,
  before_milli BIGINT NOT NULL DEFAULT 0,
  after_milli BIGINT NOT NULL DEFAULT 0,
  unit_cost_micro BIGINT NOT NULL DEFAULT 0,
  amount_cent BIGINT NOT NULL DEFAULT 0,
  origin_doc_type VARCHAR(64) NOT NULL DEFAULT '',
  origin_doc_id BIGINT NOT NULL DEFAULT 0,
  idem_key VARCHAR(64) NULL,
  owner_id BIGINT NOT NULL DEFAULT 0,
  dept_id BIGINT NOT NULL DEFAULT 0,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE TABLE biz_stock_cost_layer (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  goods_id BIGINT NOT NULL DEFAULT 0,
  warehouse_id BIGINT NOT NULL DEFAULT 0,
  batch_id BIGINT NOT NULL DEFAULT 0,
  qty_in_milli BIGINT NOT NULL DEFAULT 0,
  qty_left_milli BIGINT NOT NULL DEFAULT 0,
  unit_cost_micro BIGINT NOT NULL DEFAULT 0,
  src_doc_type VARCHAR(64) NOT NULL DEFAULT '',
  src_doc_id BIGINT NOT NULL DEFAULT 0,
  seq BIGINT NOT NULL DEFAULT 0,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE UNIQUE INDEX uk_biz_stock ON biz_stock (tenant_id, warehouse_id, goods_id, batch_id);
CREATE INDEX idx_biz_stock_goods ON biz_stock (tenant_id, goods_id);
CREATE UNIQUE INDEX uk_biz_stock_ledger_idem ON biz_stock_ledger (tenant_id, idem_key);
CREATE INDEX idx_biz_stock_ledger_doc ON biz_stock_ledger (tenant_id, doc_type, doc_id);
CREATE INDEX idx_biz_stock_ledger_goods ON biz_stock_ledger (tenant_id, goods_id, warehouse_id, batch_id);
CREATE INDEX idx_biz_cost_layer_take ON biz_stock_cost_layer (tenant_id, goods_id, warehouse_id, batch_id, seq);
