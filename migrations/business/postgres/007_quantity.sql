-- 业务表 quantity（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE quantity (
  id BIGINT NOT NULL,
  tenant_id BIGINT NOT NULL,
  warehouse VARCHAR(255) NOT NULL DEFAULT '',
  book_qty DOUBLE PRECISION NOT NULL DEFAULT 0,
  measured_qty DOUBLE PRECISION NOT NULL DEFAULT 0,
  deviation DOUBLE PRECISION NOT NULL DEFAULT 0,
  status VARCHAR(255) NOT NULL DEFAULT '',
  created_at TIMESTAMP(3) NOT NULL,
  updated_at TIMESTAMP(3) NOT NULL,
  PRIMARY KEY (id)
);
CREATE INDEX idx_quantity_tenant ON quantity (tenant_id);
