// Package integration_test 是「无真实数据库的链路级契约验证」。
//
// 本文件用 sqlmock + 纯函数，把 docs-biz/09 §6 记的「模拟采集 → 阈值/趋势判定 → 处置 → 上报」整条链路
// 的数据流契约串成一条端到端测试（含多个子测试）。它不连任何真实数据库与网络：
//   - 采集：internal/x/point 的「点表 → driver.Point」映射 + graincond 采集器接缝；
//     落库用真实构造函数 graincond.NewService(sqlmockDB) 断言 INSERT INTO `graincond`。
//   - 判定：internal/x/ruleengine 的 Eval/Compare + alarm.Evaluate 阈值 + internal/x/aimodel 的
//     MoldRisk/PestRisk/HealthScore（纯函数，断言确定性）。
//   - 处置：alarm.Service.SetStatus 的 open→acked→resolved 闭环，用 sqlmock 断言 SELECT/UPDATE。
//   - 上报：regreport.BuildMessage 业务子集占位契约 + Send 按官方报文契约生成上传报文 + MockUploader 接缝（含 Fail 注入的失败/重试路径）+
//     internal/x/edoc 哈希链留痕；DB 读写用 sqlmock 断言 regreport 与 biz_doc_seal。
//
// 待环境：真机 / 真库（含麒麟 + ARM64、达梦 DM8）的端到端联调与信创验证仍未完成，
// 对齐 docs-biz/09 §6「待环境：集成测试（模拟采集→报警→处置→上报，需数据库）、信创验证（达梦 / 麒麟 / ARM）」。
//
// 本文件只做「只增不改」的可测性工作，不修改任何生产代码。
package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"nextgrain--git/core/response"
	"nextgrain--git/core/tenant"
	"nextgrain--git/internal/modules/alarm"
	"nextgrain--git/internal/modules/graincond"
	"nextgrain--git/internal/modules/regreport"
	"nextgrain--git/internal/x/aimodel"
	"nextgrain--git/internal/x/edoc"
	"nextgrain--git/internal/x/point"
	"nextgrain--git/internal/x/ruleengine"
	"nextgrain--git/pkg/idgen"
)

// TestMain 初始化雪花 ID 生成器（各模块 Create 路径的 BeforeCreate 需要它）。
func TestMain(m *testing.M) {
	if err := idgen.Init(1); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// tenantCtx 给写库路径注入租户（TenantModel.BeforeCreate 从 context 取）。
func tenantCtx() context.Context { return tenant.With(context.Background(), 1) }

func quote(s string) string { return regexp.QuoteMeta(s) }

// newMockDB 起一个基于 sqlmock 的 gorm DB：不连真实库、未挂租户 scope 插件、跳过默认事务。
func newMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock 初始化失败: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{
		DisableAutomaticPing:   true,
		SkipDefaultTransaction: true,
		Logger:                 logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("gorm 打开 mock DB 失败: %v", err)
	}
	return db, mock
}

var (
	alarmCols     = []string{"id", "created_at", "updated_at", "tenant_id", "rule_name", "level", "metric", "threshold", "status"}
	regreportCols = []string{"id", "created_at", "updated_at", "tenant_id", "report_type", "period", "status", "sent_at", "attempts", "last_code", "last_message", "next_retry_at"}
	sealCols      = []string{"id", "created_at", "updated_at", "tenant_id", "module", "doc_key", "version", "content_hash", "prev_hash"}
)

func alarmRow(id int64, ruleName, level, metric string, threshold float64, status string) *sqlmock.Rows {
	ts := time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC)
	return sqlmock.NewRows(alarmCols).AddRow(id, ts, ts, int64(1), ruleName, level, metric, threshold, status)
}

func regreportRow(id idgen.ID, reportType, period, status string) *sqlmock.Rows {
	ts := time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC)
	return sqlmock.NewRows(regreportCols).AddRow(int64(id), ts, ts, int64(1), reportType, period, status, nil, 0, 0, "", nil)
}

// TestGrainClosedLoopContract 把「采集 → 判定 → 处置 → 上报 + 留痕」串成一条链路级契约测试。
func TestGrainClosedLoopContract(t *testing.T) {
	t.Run("采集_点表到驱动测点并落库", testCollectIngest)
	t.Run("判定_阈值与AI风险纯函数", testJudge)
	t.Run("处置_报警状态闭环", testDispose)
	t.Run("上报_报文与哈希链留痕", testReportAndSeal)
}

// testCollectIngest：点表 → driver.Point 的映射契约 + 采集器接缝 + Ingest 落库契约。
func testCollectIngest(t *testing.T) {
	points := []point.Point{
		{DeviceCode: "TC-01-A-01", Zone: "青岛库区", Warehouse: "1号仓", PointType: "temperature", Unit: "℃", Protocol: "ModbusTCP", Address: "ip=192.168.1.10;unit=2;reg=0x0000", Enabled: true},
		{DeviceCode: "GS-01-CO2", Zone: "青岛库区", Warehouse: "1号仓", PointType: "co2", Unit: "ppm", Protocol: "ModbusTCP", Address: "ip=192.168.1.11;reg=0x0002", Enabled: true},
		{DeviceCode: "TC-01-A-02", Warehouse: "1号仓", PointType: "temperature", Unit: "℃", Protocol: "RS485", Address: "slave=1;reg=0x0000", Enabled: true},
		{DeviceCode: "VT-01", Warehouse: "1号仓", PointType: "video", Protocol: "GB28181", Address: "channel=1", Enabled: true},
		{DeviceCode: "TH-01-01", Warehouse: "1号仓", PointType: "humidity", Unit: "%", Protocol: "ModbusTCP", Address: "ip=192.168.1.12;reg=0x0100", Enabled: false},
	}

	dp := point.ForDriver(points, "modbus")
	if len(dp) != 2 {
		t.Fatalf("modbus 采集测点数=%d，期望 2（GB28181/RS485/停用点都应被过滤）", len(dp))
	}
	if dp[0].Code != "TC-01-A-01" || dp[0].Metric != "temperature" || dp[0].Unit != "℃" || dp[0].Addr != "ip=192.168.1.10;unit=2;reg=0x0000" {
		t.Fatalf("点表→driver.Point 映射契约不符: %+v", dp[0])
	}
	if dp[1].Code != "GS-01-CO2" || dp[1].Metric != "co2" {
		t.Fatalf("第二个 modbus 测点映射不符: %+v", dp[1])
	}
	if got := point.ForDriver(points, "rs485"); len(got) != 1 || got[0].Code != "TC-01-A-02" {
		t.Fatalf("rs485 应只取 TC-01-A-02，实际 %+v", got)
	}
	counts := point.CountByDriver(points)
	if counts["modbus"] != 2 || counts["rs485"] != 1 {
		t.Fatalf("按驱动统计不符: %+v", counts)
	}
	if _, ok := counts[""]; ok {
		t.Fatalf("无协议/GB28181 不应计入任何驱动: %+v", counts)
	}

	var col graincond.Collector = graincond.Simulator{}
	if col.Name() != "simulator" {
		t.Fatalf("默认采集器标识=%q，期望 simulator", col.Name())
	}
	samples, err := col.Collect(context.Background())
	if err != nil {
		t.Fatalf("采集失败: %v", err)
	}
	if len(samples) == 0 {
		t.Fatal("采集样本为空")
	}
	for i, s := range samples {
		if s.Device == "" || s.Warehouse == "" || s.Metric == "" || s.Unit == "" || s.At.IsZero() {
			t.Fatalf("第 %d 条样本字段不齐: %+v", i, s)
		}
	}

	db, mock := newMockDB(t)
	mock.ExpectBegin()
	for i := range samples {
		mock.ExpectExec(quote("INSERT INTO `graincond`")).WillReturnResult(sqlmock.NewResult(int64(1000+i), 1))
	}
	mock.ExpectCommit()
	n, err := graincond.NewService(db).Ingest(tenantCtx(), samples)
	if err != nil {
		t.Fatalf("Ingest 落库失败: %v", err)
	}
	if n != len(samples) {
		t.Fatalf("Ingest 落库条数=%d，期望 %d", n, len(samples))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("落库 INSERT INTO `graincond` 契约未满足: %v", err)
	}
}

// testJudge：ruleengine 阈值判定 + alarm.Evaluate + aimodel 风险/健康纯函数。
func testJudge(t *testing.T) {
	samples, err := graincond.Simulator{}.Collect(context.Background())
	if err != nil {
		t.Fatalf("采集样本失败: %v", err)
	}
	readings := map[string]float64{}
	for _, s := range samples {
		readings[s.Metric] = s.Value
	}

	rule := ruleengine.Rule{
		Logic: "and",
		Level: "medium",
		Conditions: []ruleengine.Condition{
			{Metric: "temperature", Op: ruleengine.OpGTE, Value: 20},
			{Metric: "co2", Op: ruleengine.OpLTE, Value: 1000},
		},
	}
	matched, level, reason := ruleengine.Eval(rule, readings)
	if !matched || level != "medium" {
		t.Fatalf("and 规则应命中且等级 medium: matched=%v level=%q reason=%q", matched, level, reason)
	}
	if m, _, _ := ruleengine.Eval(rule, map[string]float64{"temperature": 25}); m {
		t.Fatal("缺失 co2 读数时 and 规则不应命中")
	}
	ruleOr := ruleengine.Rule{Logic: "or", Level: "high", Conditions: rule.Conditions}
	if m, lv, _ := ruleengine.Eval(ruleOr, map[string]float64{"co2": 480}); !m || lv != "high" {
		t.Fatalf("or 规则应命中: m=%v lv=%q", m, lv)
	}
	if !ruleengine.Compare(ruleengine.OpGT, 480, 400) || ruleengine.Compare(ruleengine.OpLTE, 480, 400) {
		t.Fatal("Compare 比较结果不符预期")
	}

	if fired, lv := alarm.Evaluate(30, 30); fired || lv != "normal" {
		t.Fatalf("等于阈值不应触发: fired=%v lv=%q", fired, lv)
	}
	if fired, lv := alarm.Evaluate(30.1, 30); !fired || lv != "high" {
		t.Fatalf("超过阈值应触发 high: fired=%v lv=%q", fired, lv)
	}
	if fired, _ := alarm.Evaluate(readings["co2"], 400); !fired {
		t.Fatalf("co2=%.0f 超过 400 阈值应报警", readings["co2"])
	}

	critical := aimodel.Input{Temp: 32, Moisture: 16, CO2: 1600, Days: 200, PestCount: 20, Humidity: 85}
	mold := aimodel.MoldRisk(critical)
	if mold.Level != aimodel.LevelCritical {
		t.Fatalf("高水分高温高CO2+久储应达 critical（霉变）: %+v", mold)
	}
	if len(mold.Factors) == 0 {
		t.Fatal("命中高风险因子时 Factors 不应为空")
	}
	if pest := aimodel.PestRisk(critical); pest.Level != aimodel.LevelCritical {
		t.Fatalf("虫口密度高应达 critical（虫害）: %+v", pest)
	}
	pest0 := aimodel.PestRisk(aimodel.Input{Temp: 30, Moisture: 15, PestCount: 0})
	if pest0.Level != aimodel.LevelLow || pest0.Score > 25 {
		t.Fatalf("无虫时虫害风险应为 low 且分数 ≤25: %+v", pest0)
	}
	if !reflect.DeepEqual(aimodel.HealthScore(critical), aimodel.HealthScore(critical)) {
		t.Fatal("HealthScore 非确定性（同输入两次结果不同）")
	}
	health := aimodel.HealthScore(critical)
	if health.Score < 0 || health.Score > 100 {
		t.Fatalf("健康分越界: %+v", health)
	}
	if len(health.Dimensions) == 0 || len(health.Advice) == 0 {
		t.Fatalf("健康评分应含维度与建议: %+v", health)
	}
	good := aimodel.Input{Temp: 20, Moisture: 12.5, CO2: 450, Days: 30, PestCount: 0}
	if lv := aimodel.MoldRisk(good).Level; lv == aimodel.LevelHigh || lv == aimodel.LevelCritical {
		t.Fatalf("正常样本霉变不应为高风险: %q", lv)
	}
}

// testDispose：报警处置闭环 open→acked→resolved，读/写契约用 sqlmock 断言。
func testDispose(t *testing.T) {
	db, mock := newMockDB(t)
	id := idgen.ID(1790000000000000001)
	svc := alarm.NewService(db)

	if _, err := svc.SetStatus(tenantCtx(), id, "bogus"); err == nil {
		t.Fatal("非法处置状态应报错")
	} else {
		var re *response.Error
		if !errors.As(err, &re) || re.Status != 400 {
			t.Fatalf("非法状态应返回 400 业务错误: %v", err)
		}
	}

	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).
		WillReturnRows(alarmRow(int64(id), "粮温超限", "high", "temperature", 30, "open"))
	mock.ExpectExec(quote("UPDATE `alarm` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	v1, err := svc.SetStatus(tenantCtx(), id, "acked")
	if err != nil {
		t.Fatalf("open→acked 失败: %v", err)
	}
	if v1.Status != "acked" {
		t.Fatalf("推进后状态=%q，期望 acked", v1.Status)
	}

	mock.ExpectQuery(quote("SELECT * FROM `alarm` WHERE id = ?")).
		WillReturnRows(alarmRow(int64(id), "粮温超限", "high", "temperature", 30, "acked"))
	mock.ExpectExec(quote("UPDATE `alarm` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	v2, err := svc.SetStatus(tenantCtx(), id, "resolved")
	if err != nil {
		t.Fatalf("acked→resolved 失败: %v", err)
	}
	if v2.Status != "resolved" {
		t.Fatalf("闭环终态=%q，期望 resolved", v2.Status)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("处置读写契约未满足: %v", err)
	}
}

// testReportAndSeal：上报报文占位契约 + Send（成功/失败重试/幂等）+ edoc 哈希链留痕。
func testReportAndSeal(t *testing.T) {
	const reportID = idgen.ID(1234567890123)

	src := &regreport.Regreport{ReportType: "monthly", Period: "2026-09"}
	src.ID = reportID
	payload, err := regreport.BuildMessage(src)
	if err != nil {
		t.Fatalf("BuildMessage 失败: %v", err)
	}
	var msg map[string]any
	if err := json.Unmarshal(payload, &msg); err != nil {
		t.Fatalf("报文不是合法 JSON: %v (%s)", err, payload)
	}
	if len(msg) != 3 || msg["reportId"] != "1234567890123" || msg["reportType"] != "monthly" || msg["period"] != "2026-09" {
		t.Fatalf("占位报文契约不符（应恰好含 reportId/reportType/period 且 reportId 为字符串）: %v", msg)
	}

	db, mock := newMockDB(t)
	mock.ExpectQuery(quote("SELECT * FROM `regreport` WHERE id = ?")).
		WillReturnRows(regreportRow(reportID, "monthly", "2026-09", "pending"))
	mock.ExpectBegin()
	mock.ExpectQuery(quote("SELECT * FROM `biz_doc_seal` WHERE module = ? AND doc_key = ?")).WillReturnRows(sqlmock.NewRows(sealCols))
	mock.ExpectExec(quote("INSERT INTO `biz_doc_seal`")).WillReturnResult(sqlmock.NewResult(5001, 1))
	mock.ExpectExec(quote("UPDATE `regreport` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	// Send 现在按官方契约生成上传报文（外层含随机报文标识），故用上传器钩子捕获实际报文字节再比对留痕摘要。
	var uploaded []byte
	svc := regreport.NewService(db).WithUploader(regreport.MockUploader{Fail: func(_ context.Context, _ string, p []byte) (regreport.Result, error) {
		uploaded = append([]byte(nil), p...)
		return regreport.Result{Code: 0, Message: "ok"}, nil
	}})
	v, seal, err := svc.Send(tenantCtx(), reportID)
	if err != nil {
		t.Fatalf("上报失败: %v", err)
	}
	if v.Status != "sent" || v.SentAt == nil {
		t.Fatalf("上报成功后状态应为 sent 且写 sentAt: %+v", v)
	}
	if seal.Version != 1 || seal.Prev != "" {
		t.Fatalf("首版留痕应 version=1 且 prev 为空: %+v", seal)
	}
	if len(uploaded) == 0 {
		t.Fatal("未捕获到上传报文")
	}
	if want := edoc.SHA256(uploaded); seal.Hash != want {
		t.Fatalf("留痕摘要应等于实际上传报文的 SHA-256：got=%s want=%s", seal.Hash, want)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("上报成功链路 DB 契约未满足: %v", err)
	}

	seal2 := edoc.Next(&seal, []byte(`{"stage":"resent"}`), nil)
	if seal2.Version != 2 || seal2.Prev != seal.Hash {
		t.Fatalf("第二版应接续首版摘要: %+v", seal2)
	}
	if !edoc.Verify([]edoc.Seal{seal, seal2}) {
		t.Fatal("正常哈希链应校验通过")
	}
	// 篡改首环摘要：末环 Prev 仍指向原首环摘要，衔接失配 → 断链。
	headTampered := seal
	headTampered.Hash = edoc.SHA256([]byte("head-tampered"))
	if edoc.Verify([]edoc.Seal{headTampered, seal2}) {
		t.Fatal("篡改首环摘要后哈希链应校验失败")
	}

	db2, mock2 := newMockDB(t)
	mock2.ExpectQuery(quote("SELECT * FROM `regreport` WHERE id = ?")).
		WillReturnRows(regreportRow(reportID, "monthly", "2026-09", "pending"))
	mock2.ExpectExec(quote("UPDATE `regreport` SET")).WillReturnResult(sqlmock.NewResult(0, 1))
	failing := regreport.NewService(db2).WithUploader(regreport.MockUploader{Fail: func(context.Context, string, []byte) (regreport.Result, error) {
		return regreport.Result{Code: 7, Message: "平台拒收"}, errors.New("上报超时")
	}})
	vf, sealf, err := failing.Send(tenantCtx(), reportID)
	if err != nil {
		t.Fatalf("失败路径不应返回错误（失败信息落库供重试）: %v", err)
	}
	if vf.Status != "failed" {
		t.Fatalf("上传失败后状态应为 failed: %+v", vf)
	}
	if sealf != (edoc.Seal{}) {
		t.Fatalf("上传失败不应产生留痕 seal: %+v", sealf)
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Fatalf("失败重试落库契约未满足: %v", err)
	}

	db3, mock3 := newMockDB(t)
	mock3.ExpectQuery(quote("SELECT * FROM `regreport` WHERE id = ?")).
		WillReturnRows(regreportRow(reportID, "monthly", "2026-09", "sent"))
	vs, seals, err := regreport.NewService(db3).Send(tenantCtx(), reportID)
	if err != nil {
		t.Fatalf("幂等 Send 出错: %v", err)
	}
	if vs.Status != "sent" || seals != (edoc.Seal{}) {
		t.Fatalf("已 sent 应原样返回且不留痕: v=%+v seal=%+v", vs, seals)
	}
	if err := mock3.ExpectationsWereMet(); err != nil {
		t.Fatalf("幂等路径不应有额外写库: %v", err)
	}
}
