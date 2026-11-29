-- 业务表 security（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "security" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "name" VARCHAR(255) NOT NULL DEFAULT '',
  "kind" VARCHAR(255) NOT NULL DEFAULT '',
  "location" VARCHAR(255) NOT NULL DEFAULT '',
  "status" VARCHAR(255) NOT NULL DEFAULT '',
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_security_tenant" ON "security" ("tenant_id");
