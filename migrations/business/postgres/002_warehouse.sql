-- 业务表 biz_warehouse：由 `nexadmin add module` 生成后人工接管。
-- 接管内容：表名加 biz_ 前缀；补软删除列 deleted_at（主数据会被历史单据引用，必须软删）。
-- 唯一性说明：带 deleted_at 的表不在数据库层建唯一索引（与内置 sys_user 同规格），编码重复由服务层 Save 校验。
CREATE TABLE biz_warehouse (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  code VARCHAR(255) NOT NULL DEFAULT '',
  name VARCHAR(255) NOT NULL DEFAULT '',
  manager_id BIGINT NOT NULL DEFAULT 0,
  address VARCHAR(255) NOT NULL DEFAULT '',
  status VARCHAR(64) NOT NULL DEFAULT '',
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_warehouse_1 ON biz_warehouse (tenant_id, code);
CREATE INDEX idx_biz_warehouse_2 ON biz_warehouse (tenant_id, manager_id);
CREATE INDEX idx_biz_warehouse_deleted ON biz_warehouse (deleted_at);
