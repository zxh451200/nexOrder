-- 成本调价单：只改库存价值，不改数量。审核时更新 biz_stock.avg_unit_cost_micro，
-- 并对 FIFO/个别计价把差额按剩余数量分摊到成本层；同时写一条 qty_milli=0 的流水，
-- 让「Σ流水金额 == 库存价值」这条口径继续成立，月平均也会把这笔差额计入分子。
CREATE TABLE biz_cost_adjust (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  code VARCHAR(64) NOT NULL DEFAULT '',
  doc_date DATE NOT NULL,
  status VARCHAR(32) NOT NULL DEFAULT '',
  owner_id BIGINT NOT NULL DEFAULT 0,
  dept_id BIGINT NOT NULL DEFAULT 0,
  period CHAR(7) NOT NULL DEFAULT '',
  warehouse_id BIGINT NOT NULL DEFAULT 0,
  reason VARCHAR(255) NOT NULL DEFAULT '',
  total_adjust_cent BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE TABLE biz_cost_adjust_item (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  doc_id BIGINT NOT NULL DEFAULT 0,
  line_no INT NOT NULL DEFAULT 0,
  goods_id BIGINT NOT NULL DEFAULT 0,
  batch_id BIGINT NOT NULL DEFAULT 0,
  qty_milli BIGINT NOT NULL DEFAULT 0,
  old_cost_micro BIGINT NOT NULL DEFAULT 0,
  new_cost_micro BIGINT NOT NULL DEFAULT 0,
  adjust_cent BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_cost_adjust_code ON biz_cost_adjust (tenant_id, code);
CREATE INDEX idx_biz_cost_adjust_date ON biz_cost_adjust (tenant_id, doc_date, status);
CREATE INDEX idx_biz_cost_adjust_owner ON biz_cost_adjust (tenant_id, owner_id);
CREATE INDEX idx_biz_cost_adjust_wh ON biz_cost_adjust (tenant_id, warehouse_id);
CREATE INDEX idx_biz_cost_adjust_deleted ON biz_cost_adjust (deleted_at);
CREATE UNIQUE INDEX uk_biz_cost_adjust_item_line ON biz_cost_adjust_item (doc_id, line_no);
CREATE INDEX idx_biz_cost_adjust_item_goods ON biz_cost_adjust_item (tenant_id, goods_id);
