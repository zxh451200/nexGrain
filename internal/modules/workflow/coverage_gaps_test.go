package workflow

import (
	"regexp"
	"testing"
)

// 本文件补齐 workflow 中可确定性命中的落库报错出口：DefSave 新增（Create）失败与
// 更新（Save）失败，两条分支均由 sqlmock 稳定触发，不依赖时序或网络。
// 其余未覆盖分支属防御性死代码（json.Marshal / Form.apply 恒不失败等），在报告中点名，不强行构造。

// TestBPMNDefSavePersistErrors 覆盖 DefSave 新增 / 更新写库失败的错误返回。
func TestBPMNDefSavePersistErrors(t *testing.T) {
	t.Run("新增写库失败", func(t *testing.T) {
		db, mock := mockDB(t)
		mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `biz_wf_def`")).WillReturnError(errQ)
		if _, err := NewService(db).DefSave(tenantCtx(), 0, DefForm{Name: "n", Definition: testDef()}); err == nil {
			t.Fatal("新增写库失败应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})

	t.Run("更新写库失败", func(t *testing.T) {
		db, mock := mockDB(t)
		expectFirst(mock, "biz_wf_def", defRow(3, testDef(), "draft"))
		mock.ExpectExec(regexp.QuoteMeta("UPDATE `biz_wf_def` SET")).WillReturnError(errQ)
		if _, err := NewService(db).DefSave(tenantCtx(), 3, DefForm{Name: "改名", Definition: testDef()}); err == nil {
			t.Fatal("更新写库失败应报错")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
}
