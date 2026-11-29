# 达梦 DM8 迁移（migrations/business/dm）

本目录是粮情检测系统（nexGrain）业务表的达梦数据库 DM8 迁移脚本，与 `../mysql`、`../mariadb`、`../postgres` 一一对应（文件名、编号一致），只建表或加列，不含任何 DML（无 INSERT/UPDATE/DELETE）。

## 标识符大小写约定（重要）

- 本目录所有标识符（表名、列名、索引名）**统一使用双引号包裹并保持全小写**，例如 `CREATE TABLE "base" ("id" BIGINT NOT NULL, ...)`、`CREATE INDEX "idx_base_tenant" ON "base" ("tenant_id")`。
- 原因：ORM 方言 `github.com/godoes/gorm-dameng`（`Name()=="dm"`）的 `QuoteTo` 会对**所有**表名/列名一律加双引号（如 `SELECT "id" FROM "base"`）。
- 达梦默认 `CASE_SENSITIVE=1` 时，**未加引号**的标识符会被折叠为大写（`base` → `BASE`）。若 DDL 不加引号、建出大写标识符，而 ORM 又发送小写引号标识符，二者将无法对应，导致查询报"表/列不存在"。
- 因此，**达梦实例若使用默认大小写敏感模式，必须与本目录约定保持一致**（建表即用全小写、双引号标识符）。若实例改为大小写不敏感模式，也请与 DBA 确认后再启用本目录。

## 类型映射（MySQL → DM8）

| MySQL | DM8 |
| --- | --- |
| `DATETIME(3)` | `TIMESTAMP(3)` |
| `TINYINT(1)` | `TINYINT` |
| `TEXT` | `CLOB` |
| 其余（`BIGINT`/`INT`/`DOUBLE`/`DECIMAL(20,6)`/`VARCHAR(n)`/`DATE`） | 不变 |

类型名与约束关键字（`BIGINT`/`VARCHAR`/`CLOB`/`TIMESTAMP(3)`/`DECIMAL(20,6)`/`NOT NULL`/`NULL`/`DEFAULT ''`/`DEFAULT 0`/`PRIMARY KEY`）**不加引号**。
