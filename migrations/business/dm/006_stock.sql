-- 业务表 stock（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "stock" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "warehouse" VARCHAR(255) NOT NULL DEFAULT '',
  "grain_type" VARCHAR(255) NOT NULL DEFAULT '',
  "quantity" DOUBLE NOT NULL DEFAULT 0,
  "unit" VARCHAR(255) NOT NULL DEFAULT '',
  "batch_no" VARCHAR(255) NOT NULL DEFAULT '',
  "in_date" DATE NULL,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_stock_tenant" ON "stock" ("tenant_id");
