-- 业务表 control（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "control" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "name" VARCHAR(255) NOT NULL DEFAULT '',
  "kind" VARCHAR(255) NOT NULL DEFAULT '',
  "warehouse" VARCHAR(255) NOT NULL DEFAULT '',
  "action" VARCHAR(255) NOT NULL DEFAULT '',
  "status" VARCHAR(255) NOT NULL DEFAULT '',
  "decision" VARCHAR(255) NOT NULL DEFAULT '',
  "decided_at" TIMESTAMP(3) NULL,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_control_tenant" ON "control" ("tenant_id");
