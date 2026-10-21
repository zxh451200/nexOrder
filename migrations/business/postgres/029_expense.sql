-- biz_expense：费用单 / 其他收入单。kind 区分支出与收入，审核后进入费用统计。
CREATE TABLE biz_expense (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  code VARCHAR(64) NOT NULL DEFAULT '',
  kind VARCHAR(16) NOT NULL DEFAULT '',
  category VARCHAR(64) NOT NULL DEFAULT '',
  partner_id BIGINT NOT NULL DEFAULT 0,
  doc_date DATE NOT NULL,
  amount_cent BIGINT NOT NULL DEFAULT 0,
  method VARCHAR(64) NOT NULL DEFAULT '',
  account VARCHAR(128) NOT NULL DEFAULT '',
  status VARCHAR(32) NOT NULL DEFAULT '',
  owner_id BIGINT NOT NULL DEFAULT 0,
  dept_id BIGINT NOT NULL DEFAULT 0,
  period CHAR(7) NOT NULL DEFAULT '',
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_expense_code ON biz_expense (tenant_id, code);
CREATE INDEX idx_biz_expense_date ON biz_expense (tenant_id, doc_date, status);
CREATE INDEX idx_biz_expense_owner ON biz_expense (tenant_id, owner_id);
CREATE INDEX idx_biz_expense_deleted ON biz_expense (deleted_at);
