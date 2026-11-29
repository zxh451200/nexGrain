-- base（库区/仓房/廒间/货位）编码与地理字段：为对接省级/国家平台预留，全部可空、留空位，不臆造取值/枚举。
-- 依据 docs-biz/10 §5.2：kqdm/cfdm 引用 LS/T 1714-2018；xzqh 引用 GB/T 2260；jd/wd 引用数据规范 2020（Decimal(20,6)）；
-- cflx 引用 LS/T 1705；cfzt 引用 LS/T 1715-2023。长度/口径以省级平台现行文档为准。
ALTER TABLE base
  ADD COLUMN kqdm VARCHAR(21) NULL,
  ADD COLUMN cfdm VARCHAR(25) NULL,
  ADD COLUMN ajdh VARCHAR(28) NULL,
  ADD COLUMN hwdm VARCHAR(30) NULL,
  ADD COLUMN xzqh VARCHAR(6) NULL,
  ADD COLUMN jd DECIMAL(20,6) NULL,
  ADD COLUMN wd DECIMAL(20,6) NULL,
  ADD COLUMN cflx VARCHAR(255) NULL,
  ADD COLUMN cfzt VARCHAR(255) NULL;
