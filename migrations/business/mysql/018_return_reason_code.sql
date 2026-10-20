-- 退货原因代码（字典 biz_return_reason）。保留原 reason 文本列作为补充说明，
-- 只增列不改列：历史单据 reason_code 为空串，报表里显示为「未分类」。
ALTER TABLE biz_sales_return ADD COLUMN reason_code VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE biz_purchase_return ADD COLUMN reason_code VARCHAR(64) NOT NULL DEFAULT '';
