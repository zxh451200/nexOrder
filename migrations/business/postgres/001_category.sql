-- 业务表 biz_category：由 `nexadmin add module` 生成后人工接管。
-- 接管内容：表名加 biz_ 前缀；补软删除列 deleted_at（主数据会被历史单据引用，必须软删）。
-- 唯一性说明：带 deleted_at 的表不在数据库层建唯一索引（与内置 sys_user 同规格），编码重复由服务层 Save 校验。
CREATE TABLE biz_category (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  name VARCHAR(255) NOT NULL DEFAULT '',
  kind VARCHAR(64) NOT NULL DEFAULT '',
  parent_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(64) NOT NULL DEFAULT '',
  sort INT NOT NULL DEFAULT 0,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_category_1 ON biz_category (tenant_id, sort);
CREATE INDEX idx_biz_category_2 ON biz_category (tenant_id, kind);
CREATE INDEX idx_biz_category_deleted ON biz_category (deleted_at);
