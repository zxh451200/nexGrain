package scheduler

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// leaseRow 对应单行租约表 biz_sched_lease（建表见 migrations/business/<引擎>/034_sched_lease.sql）。
// 每个调度任务一行，用一行记录表达「该任务当前被谁持有、锁到什么时候」。
type leaseRow struct {
	Task        string     `gorm:"column:task;primaryKey;size:64"`
	Owner       string     `gorm:"column:owner;size:128"`
	LockedUntil *time.Time `gorm:"column:locked_until"`
	UpdatedAt   time.Time  `gorm:"column:updated_at"`
}

// TableName 返回租约表名（业务表，biz_ 前缀）。
func (leaseRow) TableName() string { return "biz_sched_lease" }

// acquireSQL 是「一条 UPDATE 抢租约」：只有当前持锁者是自己、或从未上锁（locked_until 为空）、
// 或锁已过期（locked_until < now）时才会命中，命中行数 == 1 表示抢锁成功。多实例下同一任务同一时刻只有一个成功。
const acquireSQL = "UPDATE biz_sched_lease SET owner = ?, locked_until = ?, updated_at = ? " +
	"WHERE task = ? AND (owner = ? OR locked_until IS NULL OR locked_until < ?)"

// Acquire 抢一条租约：一条 UPDATE 后判 RowsAffected == 1。rows 由 ensureTasks 在启动时预置，
// 因此这里不需要 upsert。ttl 为租约有效期（now + ttl 之后其它实例可再次抢）。
func Acquire(db *gorm.DB, task, owner string, ttl time.Duration) (bool, error) {
	now := nowFunc()
	until := now.Add(ttl)
	res := db.Exec(acquireSQL, owner, until, now, task, owner, now)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

// releaseSQL 释放租约（仅释放自己持有的那条），置空 owner 与 locked_until，便于下轮任意实例再抢。
const releaseSQL = "UPDATE biz_sched_lease SET owner = ?, locked_until = NULL, updated_at = ? " +
	"WHERE task = ? AND owner = ?"

// Release 释放自己持有的租约；即使未持有（RowsAffected == 0）也不报错。
func Release(db *gorm.DB, task, owner string) error {
	return db.Exec(releaseSQL, "", nowFunc(), task, owner).Error
}

// ensureTasks 幂等预置各任务对应的租约行（存在则不动）。SQL 由 GORM OnConflict DoNothing 按引擎生成，
// 不写死方言。启动时调用一次即可，之后每轮只走上面那条 UPDATE。
func ensureTasks(db *gorm.DB, names []string) error {
	if len(names) == 0 {
		return nil
	}
	now := nowFunc()
	rows := make([]leaseRow, 0, len(names))
	for _, name := range names {
		rows = append(rows, leaseRow{Task: name, Owner: "", LockedUntil: nil, UpdatedAt: now})
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
}
