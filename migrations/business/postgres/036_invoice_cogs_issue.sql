-- 到票差异的已售/在库分摊：invoice_adjust 行同时记库存调整额与销售成本调整额；
-- link 汇总两者供页面展示。已售部分不进库存流水（货已出库），只进凭证导出。
ALTER TABLE biz_invoice_adjust ADD COLUMN cogs_cent BIGINT NOT NULL DEFAULT 0;
ALTER TABLE biz_invoice_link ADD COLUMN cogs_cent BIGINT NOT NULL DEFAULT 0;
-- 销项发票开票状态：真实开票适配器返回的票号与结果落库，重复点开票按状态幂等。
ALTER TABLE biz_invoice ADD COLUMN issue_status VARCHAR(16) NOT NULL DEFAULT '';
ALTER TABLE biz_invoice ADD COLUMN issued_no VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE biz_invoice ADD COLUMN issued_at TIMESTAMP(3) NULL;
ALTER TABLE biz_invoice ADD COLUMN issue_message VARCHAR(255) NOT NULL DEFAULT '';
