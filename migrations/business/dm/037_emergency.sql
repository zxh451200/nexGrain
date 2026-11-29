-- 业务表 emergency（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "emergency" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "type" VARCHAR(255) NOT NULL DEFAULT '',
  "title" VARCHAR(255) NOT NULL DEFAULT '',
  "plan_at" TIMESTAMP(3) NULL,
  "actual_at" TIMESTAMP(3) NULL,
  "host" VARCHAR(255) NOT NULL DEFAULT '',
  "participants" INT NOT NULL DEFAULT 0,
  "location" VARCHAR(255) NOT NULL DEFAULT '',
  "result" CLOB,
  "note" CLOB,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_emergency_tenant" ON "emergency" ("tenant_id");
