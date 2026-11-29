package graincond

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/gorm"
)

// 本文件只新增测试、不改生产代码，补齐 graincond 剩余可覆盖分支：
//   - DeleteBatch 的非法 id 解析；
//   - 模块 Seed / SeedOnStartup / seedMenus；
//   - Service.Series 的默认条数、collected_at 为空记录跳过、查询报错；
//   - Handler.Series 的 to 非法；
//   - Service.List 的 Find 报错、Service.Save 的取数报错与更新写失败。
// 复用既有的 mockDB / 行构造 / router 辅助函数（coverage_test.go、series_test.go）。

// ---- Handler：批量删除的非法 id ----

func TestDeleteBatchRejectsIllegalID(t *testing.T) {
	db, _ := mockDB(t)
	e := graincondRouter(NewHandler(NewService(db)))
	if w := doGraincond(e, http.MethodDelete, "/grainconds?ids=abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 id 应 400，实际 %d %s", w.Code, w.Body.String())
	}
	// 混合合法 + 非法：任一非法即整批拒绝（不执行删除）。
	if w := doGraincond(e, http.MethodDelete, "/grainconds?ids=1,abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("含非法 id 应 400，实际 %d %s", w.Code, w.Body.String())
	}
}

// ---- 模块：Seed / SeedOnStartup / seedMenus ----

func TestModuleSeedAndStartup(t *testing.T) {
	seedRows := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{"id", "code"}).
			AddRow(int64(1), "graincond:list").
			AddRow(int64(2), "graincond:edit").
			AddRow(int64(3), "graincond:collect").
			AddRow(int64(4), "graincond:delete")
	}
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `sys_menu`").WillReturnRows(seedRows())
	if err := (module{}).Seed(db); err != nil {
		t.Fatalf("Seed 出错: %v", err)
	}
	db2, mock2 := mockDB(t)
	mock2.ExpectQuery("FROM `sys_menu`").WillReturnRows(seedRows())
	if err := (module{}).SeedOnStartup(db2); err != nil {
		t.Fatalf("SeedOnStartup 出错: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Service.Series：默认条数 / 跳过空采集时间 / 查询报错 ----

func TestServiceSeriesDefaultLimit(t *testing.T) {
	db, mock := mockDB(t)
	at := time.Date(2026, 10, 18, 8, 0, 0, 0, time.UTC)
	expectSeries(t, mock,
		"SELECT * FROM `graincond` WHERE collected_at IS NOT NULL ORDER BY collected_at ASC",
		sqlmock.NewRows(graincondCols()).
			AddRow(1, 1, "1号仓-温度", "1号仓", "temperature", 22.5, "℃", at, at, at),
		seriesDefaultLimit)

	res, err := NewService(db).Series(ctxWithTenant(), SeriesQuery{Limit: 0})
	if err != nil {
		t.Fatalf("Series 出错: %v", err)
	}
	if len(res.Series) != 1 || res.Start == "" || res.End == "" {
		t.Fatalf("Limit<=0 应回退默认 200 并正常返回: %+v", res)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSeriesSkipsNilCollectedAt(t *testing.T) {
	db, mock := mockDB(t)
	at := time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)
	expectSeries(t, mock,
		"SELECT * FROM `graincond` WHERE collected_at IS NOT NULL ORDER BY collected_at ASC",
		sqlmock.NewRows(graincondCols()).
			AddRow(1, 1, "无时间温度", "1号仓", "temperature", 1.0, "℃", nil, at, at).
			AddRow(2, 1, "1号仓-湿度", "1号仓", "humidity", 63.0, "%", at, at, at),
		seriesDefaultLimit)

	res, err := NewService(db).Series(ctxWithTenant(), SeriesQuery{})
	if err != nil {
		t.Fatalf("Series 出错: %v", err)
	}
	if len(res.Series) != 1 || res.Series[0].Metric != "humidity" || len(res.Series[0].Points) != 1 {
		t.Fatalf("collected_at 为空的记录应被跳过: %+v", res)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSeriesQueryError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `graincond`").WillReturnError(errors.New("boom"))
	if _, err := NewService(db).Series(ctxWithTenant(), SeriesQuery{}); err == nil {
		t.Fatal("查询失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

// ---- Handler.Series：to 非法 ----

func TestHandlerSeriesInvalidTo(t *testing.T) {
	db, _ := mockDB(t)
	e := newSeriesEngine(db)
	if w := getSeries(e, "?from=2026-10-18T08:00:00Z&to=not-a-time"); w.Code != http.StatusBadRequest {
		t.Fatalf("非法 to 应 400，实际 %d %s", w.Code, w.Body.String())
	}
}

// ---- Service：List 的 Find 报错 / Save 更新取数报错 / Save 更新写失败 ----

func TestServiceListFindError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `graincond`").WillReturnRows(sqlmock.NewRows([]string{"count(*)"}).AddRow(1))
	mock.ExpectQuery("FROM `graincond`").WillReturnError(errors.New("boom"))
	if _, _, err := NewService(db).List(ctxWithTenant(), ListQuery{Page: 1, PageSize: 10}); err == nil {
		t.Fatal("Find 失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSaveUpdateGetError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `graincond`").WillReturnError(gorm.ErrRecordNotFound)
	if _, err := NewService(db).Save(ctxWithTenant(), 12, Form{Name: "x"}); err == nil {
		t.Fatal("更新不存在的记录应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestServiceSaveUpdateWriteError(t *testing.T) {
	db, mock := mockDB(t)
	mock.ExpectQuery("FROM `graincond`").WillReturnRows(graincondRows())
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE `graincond`").WillReturnError(errors.New("boom"))
	mock.ExpectRollback()
	if _, err := NewService(db).Save(ctxWithTenant(), 1, Form{Name: "改名"}); err == nil {
		t.Fatal("更新写失败应报错")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
