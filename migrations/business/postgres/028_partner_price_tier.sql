-- 协议价升级为价格策略：数量阶梯 + 有效期。
-- 同一 (partner_id, goods_id) 允许多行，按 min_qty_milli 分档；valid_from/valid_to 为空表示不限。
ALTER TABLE biz_partner_price ADD COLUMN min_qty_milli BIGINT NOT NULL DEFAULT 0;
ALTER TABLE biz_partner_price ADD COLUMN valid_from DATE NULL;
ALTER TABLE biz_partner_price ADD COLUMN valid_to DATE NULL;
