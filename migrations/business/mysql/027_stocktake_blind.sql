-- 盘点单盲盘开关。开启后，草稿/已提交阶段后端不返回账面数量与差异，
-- 审核生效后才显示，避免盘点人照抄账面数；非盲盘盘点不受影响。
ALTER TABLE biz_stocktake ADD COLUMN blind TINYINT(1) NOT NULL DEFAULT FALSE;
