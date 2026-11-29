-- 业务表 device_point（设备点表：一个 device_code 一个物理测点，供采集侧装载驱动寻址）。
-- 迁移里只建表，不写数据。range / interval 是多数引擎的保留字，落库用 value_range / sample_interval。
CREATE TABLE "device_point" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "device_code" VARCHAR(128) NOT NULL DEFAULT '',
  "zone" VARCHAR(128) NOT NULL DEFAULT '',
  "warehouse" VARCHAR(128) NOT NULL DEFAULT '',
  "point_type" VARCHAR(64) NOT NULL DEFAULT '',
  "unit" VARCHAR(32) NOT NULL DEFAULT '',
  "protocol" VARCHAR(64) NOT NULL DEFAULT '',
  "address" VARCHAR(255) NOT NULL DEFAULT '',
  "value_range" VARCHAR(64) NOT NULL DEFAULT '',
  "sample_interval" VARCHAR(32) NOT NULL DEFAULT '',
  "alarm_high" DOUBLE NULL,
  "enabled" TINYINT NOT NULL DEFAULT 0,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE UNIQUE INDEX "uk_device_point_code" ON "device_point" ("tenant_id", "device_code");
CREATE INDEX "idx_device_point_wh" ON "device_point" ("tenant_id", "warehouse");
