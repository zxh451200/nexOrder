-- 总账期初余额：按科目+期间录入启用前的借/贷余额。
-- 科目表在 internal/modules/gl/chart.go（与凭证 rules.go 的科目编码一一对应），不建表。
CREATE TABLE biz_gl_opening (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  account_code VARCHAR(32) NOT NULL DEFAULT '',
  period CHAR(7) NOT NULL DEFAULT '',
  debit_cent BIGINT NOT NULL DEFAULT 0,
  credit_cent BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE UNIQUE INDEX uk_biz_gl_opening ON biz_gl_opening (tenant_id, account_code, period);
CREATE INDEX idx_biz_gl_opening_period ON biz_gl_opening (tenant_id, period);
