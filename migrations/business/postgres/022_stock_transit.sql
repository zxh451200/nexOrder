-- biz_stock_transit：调拨在途。调拨单审核只把货从源仓扣出并记一条在途，
-- 目标仓收货（完成动作）时才入库；两端数量与成本都对得上。
-- status: in_transit / received / cancelled（反审核时取消）。
CREATE TABLE biz_stock_transit (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  doc_id BIGINT NOT NULL,
  line_id BIGINT NOT NULL,
  goods_id BIGINT NOT NULL,
  batch_id BIGINT NOT NULL DEFAULT 0,
  from_warehouse_id BIGINT NOT NULL,
  to_warehouse_id BIGINT NOT NULL,
  qty_milli BIGINT NOT NULL DEFAULT 0,
  unit_cost_micro BIGINT NOT NULL DEFAULT 0,
  amount_cent BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(16) NOT NULL DEFAULT 'in_transit',
  received_at TIMESTAMP(3) NULL,
  owner_id BIGINT NOT NULL DEFAULT 0,
  dept_id BIGINT NOT NULL DEFAULT 0,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_stock_transit_doc ON biz_stock_transit (tenant_id, doc_id, status);
CREATE INDEX idx_biz_stock_transit_target ON biz_stock_transit (tenant_id, to_warehouse_id, status);
CREATE INDEX idx_biz_stock_transit_deleted ON biz_stock_transit (deleted_at);
