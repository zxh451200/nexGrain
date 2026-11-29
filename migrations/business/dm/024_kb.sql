-- 业务表 kb（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "kb" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "title" VARCHAR(255) NOT NULL DEFAULT '',
  "category" VARCHAR(255) NOT NULL DEFAULT '',
  "content" CLOB,
  "tags" VARCHAR(255) NOT NULL DEFAULT '',
  "status" VARCHAR(255) NOT NULL DEFAULT '',
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_kb_tenant" ON "kb" ("tenant_id");
