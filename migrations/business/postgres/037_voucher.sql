-- 凭证导出层：业务单据按科目映射生成凭证，导出给金蝶/用友/浪潮等财务软件。
-- 本模块不建总账，只做「业务单据 → 凭证草稿 → CSV」；科目映射在 rules.go 里维护。
CREATE TABLE biz_voucher (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  code VARCHAR(64) NOT NULL DEFAULT '',
  voucher_date DATE NOT NULL,
  period CHAR(7) NOT NULL DEFAULT '',
  status VARCHAR(16) NOT NULL DEFAULT '',
  source_type VARCHAR(32) NOT NULL DEFAULT '',
  source_id BIGINT NOT NULL DEFAULT 0,
  source_code VARCHAR(64) NOT NULL DEFAULT '',
  summary VARCHAR(255) NOT NULL DEFAULT '',
  total_debit_cent BIGINT NOT NULL DEFAULT 0,
  total_credit_cent BIGINT NOT NULL DEFAULT 0,
  owner_id BIGINT NOT NULL DEFAULT 0,
  dept_id BIGINT NOT NULL DEFAULT 0,
  exported_at TIMESTAMP(3) NULL,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE TABLE biz_voucher_item (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  voucher_id BIGINT NOT NULL DEFAULT 0,
  line_no INT NOT NULL DEFAULT 0,
  summary VARCHAR(255) NOT NULL DEFAULT '',
  account_code VARCHAR(32) NOT NULL DEFAULT '',
  account_name VARCHAR(120) NOT NULL DEFAULT '',
  debit_cent BIGINT NOT NULL DEFAULT 0,
  credit_cent BIGINT NOT NULL DEFAULT 0,
  aux_type VARCHAR(32) NOT NULL DEFAULT '',
  aux_id BIGINT NOT NULL DEFAULT 0,
  aux_name VARCHAR(120) NOT NULL DEFAULT '',
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_voucher_code ON biz_voucher (tenant_id, code);
CREATE INDEX idx_biz_voucher_date ON biz_voucher (tenant_id, voucher_date, status);
CREATE INDEX idx_biz_voucher_source ON biz_voucher (tenant_id, source_type, source_id);
CREATE INDEX idx_biz_voucher_deleted ON biz_voucher (deleted_at);
CREATE UNIQUE INDEX uk_biz_voucher_item_line ON biz_voucher_item (voucher_id, line_no);
CREATE INDEX idx_biz_voucher_item_voucher ON biz_voucher_item (tenant_id, voucher_id);
