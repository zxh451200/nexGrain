-- 业务表 stock_loss_surplus：政策性粮食储存损耗溢余（国粮仓规〔2025〕296 号）核算与处置单。只建表，不写数据。
-- 达梦：标识符双引号小写（与 gorm-dameng 的 QuoteTo 一致）。
CREATE TABLE "stock_loss_surplus" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "warehouse" VARCHAR(255) NOT NULL DEFAULT '',
  "grain_type" VARCHAR(255) NOT NULL DEFAULT '',
  "position_code" VARCHAR(64) NOT NULL DEFAULT '',
  "batch_no" VARCHAR(64) NOT NULL DEFAULT '',
  "biz_date" TIMESTAMP(3) NULL,
  "in_qty" DOUBLE NOT NULL DEFAULT 0,
  "out_qty" DOUBLE NOT NULL DEFAULT 0,
  "flat_qty" DOUBLE NOT NULL DEFAULT 0,
  "in_moisture" DOUBLE NOT NULL DEFAULT 0,
  "in_impurity" DOUBLE NOT NULL DEFAULT 0,
  "flat_moisture" DOUBLE NOT NULL DEFAULT 0,
  "flat_impurity" DOUBLE NOT NULL DEFAULT 0,
  "out_moisture" DOUBLE NOT NULL DEFAULT 0,
  "out_impurity" DOUBLE NOT NULL DEFAULT 0,
  "natural_loss_rate" DOUBLE NOT NULL DEFAULT 0,
  "water_impurity_loss" DOUBLE NOT NULL DEFAULT 0,
  "water_impurity_gain" DOUBLE NOT NULL DEFAULT 0,
  "storage_loss" DOUBLE NOT NULL DEFAULT 0,
  "storage_loss_rate" DOUBLE NOT NULL DEFAULT 0,
  "reasonable_loss" DOUBLE NOT NULL DEFAULT 0,
  "excess_loss" DOUBLE NOT NULL DEFAULT 0,
  "storage_surplus" DOUBLE NOT NULL DEFAULT 0,
  "reasonable_surplus" DOUBLE NOT NULL DEFAULT 0,
  "excess_surplus" DOUBLE NOT NULL DEFAULT 0,
  "verdict" VARCHAR(16) NOT NULL DEFAULT '',
  "reason" VARCHAR(400) NOT NULL DEFAULT '',
  "status" VARCHAR(16) NOT NULL DEFAULT '',
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_stock_loss_surplus_tenant" ON "stock_loss_surplus" ("tenant_id");

