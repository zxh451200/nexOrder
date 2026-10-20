-- biz_partner_addr：往来单位多地址（收货/开票/对账）。默认地址每个往来单位最多一条，由服务层保证。
CREATE TABLE biz_partner_addr (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  partner_id BIGINT NOT NULL DEFAULT 0,
  label VARCHAR(64) NOT NULL DEFAULT '',
  contact VARCHAR(64) NOT NULL DEFAULT '',
  phone VARCHAR(64) NOT NULL DEFAULT '',
  province VARCHAR(64) NOT NULL DEFAULT '',
  city VARCHAR(64) NOT NULL DEFAULT '',
  district VARCHAR(64) NOT NULL DEFAULT '',
  detail VARCHAR(255) NOT NULL DEFAULT '',
  is_default BOOLEAN NOT NULL DEFAULT FALSE,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_partner_addr_partner ON biz_partner_addr (tenant_id, partner_id);
CREATE INDEX idx_biz_partner_addr_deleted ON biz_partner_addr (deleted_at);
