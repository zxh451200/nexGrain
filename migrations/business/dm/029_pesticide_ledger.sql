-- 业务表 pesticide_ledger（药剂流转台账：入库 / 领用 / 库存 / 回收 / 废弃的可查询业务记录）。
-- 迁移里只建表，不写数据。
CREATE TABLE "pesticide_ledger" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "pesticide_id" BIGINT NOT NULL,
  "name" VARCHAR(255) NOT NULL DEFAULT '',
  "batch_no" VARCHAR(255) NOT NULL DEFAULT '',
  "from_state" VARCHAR(255) NOT NULL DEFAULT '',
  "to_state" VARCHAR(255) NOT NULL DEFAULT '',
  "action" VARCHAR(255) NOT NULL DEFAULT '',
  "submitter" VARCHAR(255) NOT NULL DEFAULT '',
  "reviewer" VARCHAR(255) NOT NULL DEFAULT '',
  "approved" TINYINT NOT NULL DEFAULT 0,
  "occurred_at" TIMESTAMP(3) NOT NULL,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_pesticide_ledger_tenant" ON "pesticide_ledger" ("tenant_id", "pesticide_id");
