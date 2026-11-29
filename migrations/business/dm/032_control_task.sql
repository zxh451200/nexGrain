-- 业务表 control_task（控制指令的下发任务：登记 → 下发 → 回执；失败写 next_retry_at 供断点续传重试）。
-- 迁移里只建表，不写数据。P0/P1 只登记与记录，不真正下发设备。
CREATE TABLE "control_task" (
  "id" BIGINT NOT NULL,
  "tenant_id" BIGINT NOT NULL,
  "control_id" BIGINT NOT NULL,
  "warehouse" VARCHAR(255) NOT NULL DEFAULT '',
  "action" VARCHAR(64) NOT NULL DEFAULT '',
  "payload" CLOB,
  "status" VARCHAR(32) NOT NULL DEFAULT '',
  "attempts" INT NOT NULL DEFAULT 0,
  "last_code" INT NOT NULL DEFAULT 0,
  "last_message" VARCHAR(255) NOT NULL DEFAULT '',
  "next_retry_at" TIMESTAMP(3) NULL,
  "sent_at" TIMESTAMP(3) NULL,
  "created_at" TIMESTAMP(3) NOT NULL,
  "updated_at" TIMESTAMP(3) NOT NULL,
  PRIMARY KEY ("id")
);
CREATE INDEX "idx_control_task_control" ON "control_task" ("tenant_id", "control_id");
CREATE INDEX "idx_control_task_due" ON "control_task" ("tenant_id", "status", "next_retry_at");
