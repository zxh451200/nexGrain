-- 业务表 workflow（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "workflow" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "title" VARCHAR(255) NOT NULL DEFAULT '',
  "biz_type" VARCHAR(255) NOT NULL DEFAULT '',
  "status" VARCHAR(255) NOT NULL DEFAULT '',
  "submitter" VARCHAR(255) NOT NULL DEFAULT '',
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_workflow_tenant" ON "workflow" ("tenant_id");
