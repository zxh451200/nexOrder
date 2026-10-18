-- biz_doc_seq：单号序列：框架只有雪花 ID，没有按日序列。取号靠 CAS（UPDATE ... WHERE seq=?）重试；唯一键 (tenant_id,doc_type,day) 保证多实例并发取号不撞号。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_doc_seq (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  doc_type VARCHAR(64) NOT NULL DEFAULT '',
  day CHAR(8) NOT NULL DEFAULT '',
  seq BIGINT NOT NULL DEFAULT 0,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE UNIQUE INDEX uk_biz_doc_seq ON biz_doc_seq (tenant_id, doc_type, day);
