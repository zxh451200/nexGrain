-- base（库区/仓房/廒间/货位）编码与地理字段：为对接省级/国家平台预留，全部可空、留空位，不臆造取值/枚举。
-- 依据 docs-biz/10 §5.2：kqdm/cfdm 引用 LS/T 1714-2018；xzqh 引用 GB/T 2260；jd/wd 引用数据规范 2020（Decimal(20,6)）；
-- cflx 引用 LS/T 1705；cfzt 引用 LS/T 1715-2023。长度/口径以省级平台现行文档为准。
-- 达梦：每列一条 ALTER（不合并多 ADD COLUMN），标识符双引号小写，与 gorm-dameng 的 QuoteTo 一致。
ALTER TABLE "base" ADD COLUMN "kqdm" VARCHAR(21) NULL;
ALTER TABLE "base" ADD COLUMN "cfdm" VARCHAR(25) NULL;
ALTER TABLE "base" ADD COLUMN "ajdh" VARCHAR(28) NULL;
ALTER TABLE "base" ADD COLUMN "hwdm" VARCHAR(30) NULL;
ALTER TABLE "base" ADD COLUMN "xzqh" VARCHAR(6) NULL;
ALTER TABLE "base" ADD COLUMN "jd" DECIMAL(20,6) NULL;
ALTER TABLE "base" ADD COLUMN "wd" DECIMAL(20,6) NULL;
ALTER TABLE "base" ADD COLUMN "cflx" VARCHAR(255) NULL;
ALTER TABLE "base" ADD COLUMN "cfzt" VARCHAR(255) NULL;
