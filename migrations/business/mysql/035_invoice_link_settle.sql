-- 到票结清标记：暂估入库单的发票金额可能与暂估价不同，
-- 只有显式勾选「结清暂估」时才允许本次勾稽金额突破未开票余额，并按差额重估库存成本；
-- 普通部分勾稽仍受剩余额度约束。
ALTER TABLE biz_invoice_link ADD COLUMN settle TINYINT(1) NOT NULL DEFAULT FALSE;
