-- 业务表 biz_settle + biz_period：进销存 P1「六个返工项」定稿（手写迁移，非 add module 产物）。
-- 部分核销与结账期间（返工项 1、6）：核销必须有独立明细表，否则「预收冲应收/应收冲应付」无处落、收款只能整单勾对；结账期间是横切闸门，写单据/核销/盘点都要先过它，所以与其它单据表同批定稿。金额 amount_cent 分。
-- 迁移只建表、不写数据；初始行由 setup.Seeder 落。
CREATE TABLE biz_settle (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  settle_type VARCHAR(64) NOT NULL DEFAULT '',
  bill_a_id BIGINT NOT NULL DEFAULT 0,
  bill_b_id BIGINT NOT NULL DEFAULT 0,
  payment_id BIGINT NOT NULL DEFAULT 0,
  amount_cent BIGINT NOT NULL DEFAULT 0,
  settle_date DATE NOT NULL,
  period CHAR(7) NOT NULL DEFAULT '',
  reversal_of BIGINT NOT NULL DEFAULT 0,
  owner_id BIGINT NOT NULL DEFAULT 0,
  dept_id BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE TABLE biz_period (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  period CHAR(7) NOT NULL DEFAULT '',
  status VARCHAR(32) NOT NULL DEFAULT 'open',
  closed_by BIGINT NOT NULL DEFAULT 0,
  closed_at TIMESTAMP(3) NULL,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_settle_a ON biz_settle (tenant_id, bill_a_id);
CREATE INDEX idx_biz_settle_b ON biz_settle (tenant_id, bill_b_id);
CREATE INDEX idx_biz_settle_date ON biz_settle (tenant_id, settle_date);
CREATE UNIQUE INDEX uk_biz_period ON biz_period (tenant_id, period);
