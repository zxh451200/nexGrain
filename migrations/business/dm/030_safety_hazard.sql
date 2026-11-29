-- 业务表 safety_hazard（隐患排查明细台账：隐患登记 → 整改 → 验收 → 闭环的可查询子台账）。
-- 迁移里只建表，不写数据。
CREATE TABLE "safety_hazard" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "safety_id" BIGINT NOT NULL,
  "title" VARCHAR(255) NOT NULL DEFAULT '',
  "hazard_type" VARCHAR(255) NOT NULL DEFAULT '',
  "level" VARCHAR(255) NOT NULL DEFAULT '',
  "location" VARCHAR(255) NOT NULL DEFAULT '',
  "description" CLOB,
  "measure" CLOB,
  "owner" VARCHAR(255) NOT NULL DEFAULT '',
  "due_at" TIMESTAMP(3) NULL,
  "status" VARCHAR(255) NOT NULL DEFAULT '',
  "found_at" TIMESTAMP(3) NOT NULL,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_safety_hazard_tenant" ON "safety_hazard" ("tenant_id", "safety_id");
