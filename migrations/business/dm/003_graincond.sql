-- 业务表 graincond（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "graincond" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "name" VARCHAR(255) NOT NULL DEFAULT '',
  "warehouse" VARCHAR(255) NOT NULL DEFAULT '',
  "metric" VARCHAR(255) NOT NULL DEFAULT '',
  "value" DOUBLE NOT NULL DEFAULT 0,
  "unit" VARCHAR(255) NOT NULL DEFAULT '',
  "collected_at" TIMESTAMP(3) NULL,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_graincond_tenant" ON "graincond" ("tenant_id");
