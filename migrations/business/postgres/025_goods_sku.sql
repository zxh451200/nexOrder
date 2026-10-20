-- biz_goods_sku：商品多规格（编码/规格/条码）。库存仍按 仓库+商品+批次 记账（计划的口径），
-- SKU 只进单据明细；同一商品下 SKU 编码唯一，由服务层校验（软删表不建 DB 唯一索引）。
CREATE TABLE biz_goods_sku (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  goods_id BIGINT NOT NULL DEFAULT 0,
  code VARCHAR(64) NOT NULL DEFAULT '',
  spec VARCHAR(255) NOT NULL DEFAULT '',
  bar_code VARCHAR(64) NOT NULL DEFAULT '',
  status VARCHAR(8) NOT NULL DEFAULT '1',
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_goods_sku_goods ON biz_goods_sku (tenant_id, goods_id);
CREATE INDEX idx_biz_goods_sku_code ON biz_goods_sku (tenant_id, goods_id, code);
CREATE INDEX idx_biz_goods_sku_deleted ON biz_goods_sku (deleted_at);
