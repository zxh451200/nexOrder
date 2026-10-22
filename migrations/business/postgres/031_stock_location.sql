-- 库位落到单据与流水；盘点增加「分量盘点」范围列。
-- 纯 ALTER 文件：两引擎语句条数必须一致（TestMigrationPairing 校验）。
ALTER TABLE biz_stock_doc_item ADD COLUMN location_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE biz_stock_doc_item ADD COLUMN target_location_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE biz_stock_ledger ADD COLUMN location_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE biz_stocktake_item ADD COLUMN location_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE biz_stocktake ADD COLUMN scope_type VARCHAR(16) NOT NULL DEFAULT 'all';
ALTER TABLE biz_stocktake ADD COLUMN category_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_biz_stock_ledger_loc ON biz_stock_ledger (tenant_id, warehouse_id, location_id, goods_id, batch_id);
CREATE INDEX idx_biz_stocktake_scope ON biz_stocktake (tenant_id, scope_type, category_id);
