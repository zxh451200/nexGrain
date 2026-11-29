-- 给业务表 regreport 增加上报投递状态列（上传反馈 code/result + 重试队列字段）。只增不改、不写数据。
ALTER TABLE "regreport" ADD COLUMN "attempts" INT NOT NULL DEFAULT 0;
ALTER TABLE "regreport" ADD COLUMN "last_code" INT NULL;
ALTER TABLE "regreport" ADD COLUMN "last_message" VARCHAR(255) NULL;
ALTER TABLE "regreport" ADD COLUMN "next_retry_at" TIMESTAMP(3) NULL;
