-- 业务表 stockio（nexadmin add module 生成；dm 方言手补，与其它三引擎对齐）。迁移里只建表，不写数据。
CREATE TABLE "stockio" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "warehouse" VARCHAR(255) NOT NULL DEFAULT '',
  "variety" VARCHAR(255) NOT NULL DEFAULT '',
  "kind" VARCHAR(255) NOT NULL DEFAULT '',
  "qty" DOUBLE NOT NULL DEFAULT 0,
  "unit" VARCHAR(255) NOT NULL DEFAULT '',
  "doc_no" VARCHAR(255) NOT NULL DEFAULT '',
  "counterparty" VARCHAR(255) NOT NULL DEFAULT '',
  "plan_at" TIMESTAMP(3) NULL,
  "occurred_at" TIMESTAMP(3) NULL,
  "status" VARCHAR(255) NOT NULL DEFAULT '',
  "operator" VARCHAR(255) NOT NULL DEFAULT '',
  "remark" CLOB,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_stockio_tenant" ON "stockio" ("tenant_id");
