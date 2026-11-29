-- 业务表 base（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "base" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "name" VARCHAR(255) NOT NULL DEFAULT '',
  "zone" VARCHAR(255) NOT NULL DEFAULT '',
  "grain_type" VARCHAR(255) NOT NULL DEFAULT '',
  "capacity" DOUBLE NOT NULL DEFAULT 0,
  "status" VARCHAR(255) NOT NULL DEFAULT '',
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_base_tenant" ON "base" ("tenant_id");
