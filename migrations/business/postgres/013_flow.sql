-- biz_flow：审批流定义：一种单据一条。软删表不建唯一索引，重复 code 由服务层拦。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_flow (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  code VARCHAR(64) NOT NULL DEFAULT '',
  name VARCHAR(120) NOT NULL DEFAULT '',
  doc_type VARCHAR(64) NOT NULL DEFAULT '',
  enabled BOOLEAN NOT NULL DEFAULT FALSE,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_flow_code ON biz_flow (tenant_id, code);
CREATE INDEX idx_biz_flow_doctype ON biz_flow (tenant_id, doc_type, enabled);
CREATE INDEX idx_biz_flow_deleted ON biz_flow (deleted_at);
-- biz_flow_node：审批节点：amount_from_cent..amount_to_cent 实现按额度分级；mode 或签/会签；approver_source=role|dept|user，approver_refs 存 JSON 数组；timeout_hours 供 asynq 延时提醒。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_flow_node (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  flow_id BIGINT NOT NULL DEFAULT 0,
  node_no INT NOT NULL DEFAULT 0,
  name VARCHAR(120) NOT NULL DEFAULT '',
  mode VARCHAR(32) NOT NULL DEFAULT '',
  approver_source VARCHAR(32) NOT NULL DEFAULT '',
  approver_ref BIGINT NOT NULL DEFAULT 0,
  approver_refs TEXT,
  amount_from_cent BIGINT NOT NULL DEFAULT 0,
  amount_to_cent BIGINT NOT NULL DEFAULT 0,
  timeout_hours INT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE UNIQUE INDEX uk_biz_flow_node_no ON biz_flow_node (flow_id, node_no);
CREATE INDEX idx_biz_flow_node_amount ON biz_flow_node (tenant_id, flow_id, amount_from_cent);
-- biz_flow_task：待办任务：一个节点对每个审批人一行。会签按 (doc_id,node_no) 聚合判全部通过，或签只要一行通过；撤回把状态置 skipped，不删行。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_flow_task (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  flow_id BIGINT NOT NULL DEFAULT 0,
  node_no INT NOT NULL DEFAULT 0,
  doc_type VARCHAR(64) NOT NULL DEFAULT '',
  doc_id BIGINT NOT NULL DEFAULT 0,
  approver_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(32) NOT NULL DEFAULT '',
  decided_at TIMESTAMP(3) NULL,
  comment TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_flow_task_me ON biz_flow_task (tenant_id, approver_id, status);
CREATE INDEX idx_biz_flow_task_doc ON biz_flow_task (tenant_id, doc_type, doc_id, node_no);
