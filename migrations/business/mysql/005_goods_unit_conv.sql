-- 业务表 biz_goods_unit_conv：进销存 P1「六个返工项」定稿（手写迁移，非 add module 产物）。
-- 双单位/辅助单位换算（返工项 5）：明细行若只存一套数量，日后补换算就得加列并回填历史数据，而迁移禁 DML、回填只能走 Seeder，所以换算表与明细行双数量列都在 P1 一起定稿。
-- 迁移只建表、不写数据；初始行由 setup.Seeder 落。
CREATE TABLE biz_goods_unit_conv (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  goods_id BIGINT NOT NULL DEFAULT 0,
  from_uom VARCHAR(64) NOT NULL DEFAULT '',
  to_uom VARCHAR(64) NOT NULL DEFAULT '',
  ratio_micro BIGINT NOT NULL DEFAULT 0,
  floating TINYINT(1) NOT NULL DEFAULT FALSE,
  remark TEXT,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE UNIQUE INDEX uk_biz_goods_unit_conv ON biz_goods_unit_conv (tenant_id, goods_id, from_uom, to_uom);
CREATE INDEX idx_biz_goods_unit_conv_goods ON biz_goods_unit_conv (tenant_id, goods_id);
