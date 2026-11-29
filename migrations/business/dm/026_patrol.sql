-- 业务表 patrol / patrol_item（智能巡仓：巡仓任务 + 检查项明细）。迁移里只建表，不写数据。
CREATE TABLE "patrol" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "warehouse" VARCHAR(255) NOT NULL DEFAULT '',
  "route" VARCHAR(255) NOT NULL DEFAULT '',
  "assignee" VARCHAR(128) NOT NULL DEFAULT '',
  "status" VARCHAR(32) NOT NULL DEFAULT '',
  "scheduled_at" TIMESTAMP(3) NULL,
  "started_at" TIMESTAMP(3) NULL,
  "finished_at" TIMESTAMP(3) NULL,
  "findings" CLOB,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_patrol_tenant" ON "patrol" ("tenant_id");
CREATE INDEX "idx_patrol_status" ON "patrol" ("tenant_id", "status");
CREATE INDEX "idx_patrol_warehouse" ON "patrol" ("tenant_id", "warehouse");

CREATE TABLE "patrol_item" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "patrol_id" BIGINT NOT NULL,
  "point" VARCHAR(128) NOT NULL DEFAULT '',
  "item" VARCHAR(255) NOT NULL DEFAULT '',
  "result" VARCHAR(32) NOT NULL DEFAULT '',
  "remark" VARCHAR(500) NOT NULL DEFAULT '',
  "images" CLOB,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_patrol_item_tenant" ON "patrol_item" ("tenant_id");
CREATE INDEX "idx_patrol_item_patrol" ON "patrol_item" ("tenant_id", "patrol_id");