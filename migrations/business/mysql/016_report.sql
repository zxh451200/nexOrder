-- biz_report：保存的报表定义。group_by/metrics/filters 只允许引用 internal/pkg/reportset 注册过的列名——列名来自用户配置，白名单是防 SQL 注入的唯一可守边界。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_report (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  code VARCHAR(64) NOT NULL DEFAULT '',
  name VARCHAR(120) NOT NULL DEFAULT '',
  dataset VARCHAR(64) NOT NULL DEFAULT '',
  group_by TEXT,
  metrics TEXT,
  filters TEXT,
  chart VARCHAR(32) NOT NULL DEFAULT 'table',
  shared TINYINT(1) NOT NULL DEFAULT FALSE,
  enabled TINYINT(1) NOT NULL DEFAULT TRUE,
  owner_id BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  deleted_at DATETIME(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_report_code ON biz_report (tenant_id, code);
CREATE INDEX idx_biz_report_dataset ON biz_report (tenant_id, dataset);
CREATE INDEX idx_biz_report_deleted ON biz_report (deleted_at);
