-- 业务表 pesticide（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "pesticide" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "name" VARCHAR(255) NOT NULL DEFAULT '',
  "batch_no" VARCHAR(255) NOT NULL DEFAULT '',
  "quantity" DOUBLE NOT NULL DEFAULT 0,
  "unit" VARCHAR(255) NOT NULL DEFAULT '',
  "action" VARCHAR(255) NOT NULL DEFAULT '',
  "occurred_at" TIMESTAMP(3) NULL,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_pesticide_tenant" ON "pesticide" ("tenant_id");
