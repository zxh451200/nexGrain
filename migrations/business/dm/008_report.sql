-- 业务表 report（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "report" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "title" VARCHAR(255) NOT NULL DEFAULT '',
  "kind" VARCHAR(255) NOT NULL DEFAULT '',
  "period" VARCHAR(255) NOT NULL DEFAULT '',
  "status" VARCHAR(255) NOT NULL DEFAULT '',
  "generated_at" TIMESTAMP(3) NULL,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_report_tenant" ON "report" ("tenant_id");
