-- 业务表 biz_batch + biz_serial：进销存 P1「六个返工项」定稿（手写迁移，非 add module 产物）。
-- 批次/序列号/保质期（返工项 3）：库存台账唯一键含 batch_id，必须在建 biz_stock 前定死，否则日后补批次要重建唯一索引并重写所有 CAS 语句。库存记录不做软删除，故数据库层直接建唯一索引。
-- 迁移只建表、不写数据；初始行由 setup.Seeder 落。
CREATE TABLE biz_batch (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  goods_id BIGINT NOT NULL DEFAULT 0,
  batch_no VARCHAR(64) NOT NULL DEFAULT '',
  prod_date DATE NULL,
  expire_date DATE NULL,
  qty_milli BIGINT NOT NULL DEFAULT 0,
  src_doc_type VARCHAR(64) NOT NULL DEFAULT '',
  src_doc_id BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE TABLE biz_serial (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  goods_id BIGINT NOT NULL DEFAULT 0,
  sn VARCHAR(128) NOT NULL DEFAULT '',
  warehouse_id BIGINT NOT NULL DEFAULT 0,
  batch_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(64) NOT NULL DEFAULT '',
  src_doc_type VARCHAR(64) NOT NULL DEFAULT '',
  src_doc_id BIGINT NOT NULL DEFAULT 0,
  sale_doc_id BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE UNIQUE INDEX uk_biz_batch ON biz_batch (tenant_id, goods_id, batch_no);
CREATE INDEX idx_biz_batch_expire ON biz_batch (tenant_id, expire_date);
CREATE UNIQUE INDEX uk_biz_serial ON biz_serial (tenant_id, goods_id, sn);
CREATE INDEX idx_biz_serial_wh ON biz_serial (tenant_id, warehouse_id, status);
