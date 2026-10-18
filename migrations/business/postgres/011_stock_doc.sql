-- biz_stock_doc：库存单据统一主表：采购入库/销售出库/调拨/其他入库/其他出库/报损/报溢/期初全部走这一张，doc_type 区分，调拨用 target_warehouse_id。形态同构的单据各自建表会把 36 张推到 45+。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_stock_doc (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  code VARCHAR(64) NOT NULL DEFAULT '',
  doc_date DATE NOT NULL,
  status VARCHAR(32) NOT NULL DEFAULT '',
  owner_id BIGINT NOT NULL DEFAULT 0,
  dept_id BIGINT NOT NULL DEFAULT 0,
  period CHAR(7) NOT NULL DEFAULT '',
  origin_doc_type VARCHAR(64) NOT NULL DEFAULT '',
  origin_doc_id BIGINT NOT NULL DEFAULT 0,
  total_qty_milli BIGINT NOT NULL DEFAULT 0,
  total_amount_cent BIGINT NOT NULL DEFAULT 0,
  doc_type VARCHAR(64) NOT NULL DEFAULT '',
  warehouse_id BIGINT NOT NULL DEFAULT 0,
  target_warehouse_id BIGINT NOT NULL DEFAULT 0,
  partner_id BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_stock_doc_code ON biz_stock_doc (tenant_id, code);
CREATE INDEX idx_biz_stock_doc_date ON biz_stock_doc (tenant_id, doc_date, status);
CREATE INDEX idx_biz_stock_doc_owner ON biz_stock_doc (tenant_id, owner_id);
CREATE INDEX idx_biz_stock_doc_origin ON biz_stock_doc (tenant_id, origin_doc_id);
CREATE INDEX idx_biz_stock_doc_deleted ON biz_stock_doc (deleted_at);
CREATE INDEX idx_biz_stock_doc_type ON biz_stock_doc (tenant_id, doc_type, doc_date);
CREATE INDEX idx_biz_stock_doc_wh ON biz_stock_doc (tenant_id, warehouse_id);
-- biz_stock_doc_item：库存单据明细行。qty_milli 允许负数（红字冲销与报损都靠它），因此这里绝对不能加 CHECK(qty>0)。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_stock_doc_item (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  doc_id BIGINT NOT NULL DEFAULT 0,
  line_no INT NOT NULL DEFAULT 0,
  goods_id BIGINT NOT NULL DEFAULT 0,
  sku_id BIGINT NOT NULL DEFAULT 0,
  batch_id BIGINT NOT NULL DEFAULT 0,
  uom VARCHAR(64) NOT NULL DEFAULT '',
  qty_milli BIGINT NOT NULL DEFAULT 0,
  uom2 VARCHAR(64) NOT NULL DEFAULT '',
  qty2_milli BIGINT NOT NULL DEFAULT 0,
  unit_price_micro BIGINT NOT NULL DEFAULT 0,
  amount_cent BIGINT NOT NULL DEFAULT 0,
  discount_cent BIGINT NOT NULL DEFAULT 0,
  tax_rate_micro BIGINT NOT NULL DEFAULT 0,
  tax_cent BIGINT NOT NULL DEFAULT 0,
  cost_micro BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE UNIQUE INDEX uk_biz_stock_doc_item_line ON biz_stock_doc_item (doc_id, line_no);
CREATE INDEX idx_biz_stock_doc_item_goods ON biz_stock_doc_item (tenant_id, goods_id, batch_id);
-- biz_stocktake：盘点单主表。diff_* 在审核时按明细差异汇总写入。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_stocktake (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  code VARCHAR(64) NOT NULL DEFAULT '',
  doc_date DATE NOT NULL,
  status VARCHAR(32) NOT NULL DEFAULT '',
  owner_id BIGINT NOT NULL DEFAULT 0,
  dept_id BIGINT NOT NULL DEFAULT 0,
  period CHAR(7) NOT NULL DEFAULT '',
  origin_doc_type VARCHAR(64) NOT NULL DEFAULT '',
  origin_doc_id BIGINT NOT NULL DEFAULT 0,
  total_qty_milli BIGINT NOT NULL DEFAULT 0,
  total_amount_cent BIGINT NOT NULL DEFAULT 0,
  warehouse_id BIGINT NOT NULL DEFAULT 0,
  diff_lines INT NOT NULL DEFAULT 0,
  diff_amount_cent BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  deleted_at TIMESTAMP(3) NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_biz_stocktake_code ON biz_stocktake (tenant_id, code);
CREATE INDEX idx_biz_stocktake_date ON biz_stocktake (tenant_id, doc_date, status);
CREATE INDEX idx_biz_stocktake_owner ON biz_stocktake (tenant_id, owner_id);
CREATE INDEX idx_biz_stocktake_origin ON biz_stocktake (tenant_id, origin_doc_id);
CREATE INDEX idx_biz_stocktake_deleted ON biz_stocktake (deleted_at);
CREATE INDEX idx_biz_stocktake_wh ON biz_stocktake (tenant_id, warehouse_id, doc_date);
-- biz_stocktake_item：盘点明细：book_milli 录入时快照账面，diff_milli 恒等于 actual-book，审核据此生成盘盈盘亏流水。
-- 迁移只建表、不写数据；字典/菜单等出厂数据走 setup.Seeder。
CREATE TABLE biz_stocktake_item (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  doc_id BIGINT NOT NULL DEFAULT 0,
  line_no INT NOT NULL DEFAULT 0,
  goods_id BIGINT NOT NULL DEFAULT 0,
  batch_id BIGINT NOT NULL DEFAULT 0,
  book_milli BIGINT NOT NULL DEFAULT 0,
  actual_milli BIGINT NOT NULL DEFAULT 0,
  diff_milli BIGINT NOT NULL DEFAULT 0,
  unit_cost_micro BIGINT NOT NULL DEFAULT 0,
  diff_amount_cent BIGINT NOT NULL DEFAULT 0,
  remark TEXT,
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE UNIQUE INDEX uk_biz_stocktake_item_line ON biz_stocktake_item (doc_id, line_no);
CREATE INDEX idx_biz_stocktake_item_goods ON biz_stocktake_item (tenant_id, goods_id, batch_id);
