-- 商品级安全库存下限（1e-3 数量，0 表示不预警）。
-- 库存低于该值时由 bizalerts 写通知中心提醒；阈值放在商品主数据上，
-- 因为「同一个商品在不同仓库的最低库存」通常按商品统一约定，按仓细分的需求等真出现再加表。
ALTER TABLE biz_goods ADD COLUMN safety_stock_milli BIGINT NOT NULL DEFAULT 0;
