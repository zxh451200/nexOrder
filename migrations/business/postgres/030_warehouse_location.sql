-- biz_warehouse_location：仓库下的库位（区/架/位）。库位只做存放位置与单据留痕，
-- 库存台账的唯一键仍是 (tenant_id, warehouse_id, goods_id, batch_id)：
-- 按库位结存由 biz_stock_ledger.location_id 聚合得出，避免改动库存 CAS 的四列定位。
CREATE TABLE biz_warehouse_location (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  warehouse_id BIGINT NOT NULL DEFAULT 0,
  code VARCHAR(64) NOT NULL DEFAULT '',
  name VARCHAR(120) NOT NULL DEFAULT '',
  zone VARCHAR(64) NOT NULL DEFAULT '',
  sort INT NOT NULL DEFAULT 0,
  status VARCHAR(16) NOT NULL DEFAULT '',
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_wh_location_wh ON biz_warehouse_location (tenant_id, warehouse_id, sort);
CREATE INDEX idx_biz_wh_location_code ON biz_warehouse_location (tenant_id, warehouse_id, code);
CREATE INDEX idx_biz_wh_location_deleted ON biz_warehouse_location (deleted_at);
