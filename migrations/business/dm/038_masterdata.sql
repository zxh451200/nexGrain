-- 业务表 masterdata（nexadmin add module 生成）。迁移里只建表，不写数据。
CREATE TABLE "masterdata" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "kind" VARCHAR(255) NOT NULL DEFAULT '',
  "code" VARCHAR(255) NOT NULL DEFAULT '',
  "name" VARCHAR(255) NOT NULL DEFAULT '',
  "old_value" CLOB,
  "new_value" CLOB,
  "reason" CLOB,
  "status" VARCHAR(255) NOT NULL DEFAULT '',
  "effective_at" TIMESTAMP(3) NULL,
  "operator" VARCHAR(255) NOT NULL DEFAULT '',
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_masterdata_tenant" ON "masterdata" ("tenant_id");
