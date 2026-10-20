-- biz_partner_price：协议价（往来单位 × 商品 的当前约定单价，1e-4 元）。
-- 一个往来单位一个商品只保留一条有效行；改价走同一行更新，删除是软删。
CREATE TABLE biz_partner_price (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  partner_id BIGINT NOT NULL DEFAULT 0,
  goods_id BIGINT NOT NULL DEFAULT 0,
  price_micro BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_partner_price_pair ON biz_partner_price (tenant_id, partner_id, goods_id);
CREATE INDEX idx_biz_partner_price_goods ON biz_partner_price (tenant_id, goods_id);
CREATE INDEX idx_biz_partner_price_deleted ON biz_partner_price (deleted_at);
