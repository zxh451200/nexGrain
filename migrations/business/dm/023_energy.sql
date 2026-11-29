-- 业务表 biz_energy（粮食仓储能耗登记 + 碳排估算台账）。迁移里只建表，不写数据。
CREATE TABLE "biz_energy" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "warehouse" VARCHAR(255) NOT NULL DEFAULT '',
  "meter" VARCHAR(128) NOT NULL DEFAULT '',
  "kind" VARCHAR(32) NOT NULL DEFAULT '',
  "value" DOUBLE NOT NULL DEFAULT 0,
  "unit" VARCHAR(32) NOT NULL DEFAULT '',
  "period_start" TIMESTAMP(3) NULL,
  "period_end" TIMESTAMP(3) NULL,
  "cost" DOUBLE NULL,
  "remark" VARCHAR(500) NOT NULL DEFAULT '',
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_biz_energy_tenant" ON "biz_energy" ("tenant_id");
CREATE INDEX "idx_biz_energy_kind" ON "biz_energy" ("tenant_id", "kind");
CREATE INDEX "idx_biz_energy_period" ON "biz_energy" ("tenant_id", "period_start");
