package modules

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"nextgrain--git/internal/modules/alarm"
	"nextgrain--git/internal/modules/graincond"
	"nextgrain--git/internal/modules/regreport"
	"nextgrain--git/internal/x/edoc"
	"nextgrain--git/pkg/idgen"
)

// TestChainFullLink 是跨模块「全链路」逻辑集成测试（P0 闭环，纯逻辑，不依赖数据库/网络）：
//
//	模拟采集(graincond) -> 阈值判定报警(alarm) -> 生成监管报文(regreport) -> 电子单证哈希链留痕并校验(edoc)。
//
// 链路上的「落库」环节只有依赖数据库的 Service 方法，本测试刻意不覆盖、也不伪造 DB：
//   - graincond 的读数入库/分发走 DB 绑定逻辑，此处只验证纯采集器 Simulator；
//   - alarm.Service.SetStatus（open->acked->resolved 处置闭环）为「DB 绑定，集成测试需数据库环境」；
//   - regreport.Service.Send 内部的 edoc.Append（真正落库串链）为「DB 绑定，集成测试需数据库环境」，
//     本测试改用纯函数 edoc.Next 在内存中复现同一套「哈希链」语义来做断言。
func TestChainFullLink(t *testing.T) {
	ctx := context.Background()

	// 1) 模拟采集：产出非空且字段齐全。
	var collector graincond.Collector = graincond.Simulator{}
	samples, err := collector.Collect(ctx)
	if err != nil {
		t.Fatalf("Simulator.Collect 返回错误: %v", err)
	}
	if len(samples) == 0 {
		t.Fatal("Simulator 采集产出为空")
	}
	for i, s := range samples {
		if s.Device == "" || s.Warehouse == "" || s.Metric == "" || s.Unit == "" || s.At.IsZero() {
			t.Fatalf("第 %d 条样本字段不齐全: %+v", i, s)
		}
	}

	// 2) 阈值判定：alarm.Evaluate 是纯函数，逐条读数做边界与业务阈值判定。
	for _, s := range samples {
		// 阈值等于读数：未「超过」，应为 normal。
		if fired, level := alarm.Evaluate(s.Value, s.Value); fired || level != "normal" {
			t.Errorf("指标 %s 阈值等于读数时误报: fired=%v level=%q", s.Metric, fired, level)
		}
		// 阈值低于读数：必然「超过」，应为 high。
		if fired, level := alarm.Evaluate(s.Value, s.Value-1); !fired || level != "high" {
			t.Errorf("指标 %s 超过阈值时未报警: fired=%v level=%q", s.Metric, fired, level)
		}
	}
	// 业务化阈值：CO2 超过 400ppm 报警、温度超过 30℃ 报警。模拟数据里 co2=480 应至少触发一次。
	thresholds := map[string]float64{"temperature": 30, "co2": 400}
	fired := 0
	for _, s := range samples {
		th, ok := thresholds[s.Metric]
		if !ok {
			continue
		}
		if on, level := alarm.Evaluate(s.Value, th); on {
			if level != "high" {
				t.Errorf("指标 %s 触发但等级非 high: %q", s.Metric, level)
			}
			fired++
		}
	}
	if fired == 0 {
		t.Error("按业务阈值应至少触发一次报警，但一次都没触发")
	}

	// 3) 监管报文：regreport.BuildMessage 对固定输入生成稳定报文。
	report := &regreport.Regreport{ReportType: "monthly", Period: "2026-09"}
	report.ID = idgen.ID(1234567890123)

	msg1, err := regreport.BuildMessage(report)
	if err != nil {
		t.Fatalf("BuildMessage 返回错误: %v", err)
	}
	msg2, err := regreport.BuildMessage(report)
	if err != nil {
		t.Fatalf("BuildMessage 二次调用返回错误: %v", err)
	}
	if !bytes.Equal(msg1, msg2) {
		t.Fatalf("同一输入报文不稳定\nfirst: %s\n  now: %s", msg1, msg2)
	}
	var decoded struct {
		ReportID   string `json:"reportId"`
		ReportType string `json:"reportType"`
		Period     string `json:"period"`
	}
	if err := json.Unmarshal(msg1, &decoded); err != nil {
		t.Fatalf("报文无法解析为 JSON: %v\n%s", err, msg1)
	}
	if decoded.ReportID != report.ID.String() || decoded.ReportType != report.ReportType || decoded.Period != report.Period {
		t.Fatalf("报文字段与输入不一致: %+v", decoded)
	}

	// 4) 电子单证哈希链：以监管报文为 v1，再追加后续版本，形成多版本防篡改链。
	v1 := append([]byte(nil), msg1...)
	v2 := []byte(`{"stage":"sent","period":"2026-09"}`)
	v3 := []byte(`{"stage":"archived","period":"2026-09"}`)

	seal1 := edoc.Next(nil, v1, nil)
	seal2 := edoc.Next(&seal1, v2, nil)
	seal3 := edoc.Next(&seal2, v3, nil)

	// 版本连续、首环无前驱、后续环正确指向上一环摘要。
	if seal1.Version != 1 || seal2.Version != 2 || seal3.Version != 3 {
		t.Fatalf("版本号不连续: %d,%d,%d", seal1.Version, seal2.Version, seal3.Version)
	}
	if seal1.Prev != "" || seal2.Prev != seal1.Hash || seal3.Prev != seal2.Hash {
		t.Fatalf("链式摘要接续错误: %+v %+v %+v", seal1, seal2, seal3)
	}

	chain := []edoc.Seal{seal1, seal2, seal3}
	if !edoc.Verify(chain) {
		t.Fatal("正常哈希链 Verify 应通过，却失败了")
	}
	// 显式传入 Hasher（默认 SHA256）应与 nil 等价，验证摘要实现可插拔。
	if got := edoc.Next(&seal2, v3, edoc.SHA256); got != seal3 {
		t.Fatalf("显式 Hasher 与默认实现不一致: %+v vs %+v", got, seal3)
	}

	// 篡改中间版本内容：Prev/Version 不变但 Hash 变化，链自 seal3 起断裂。
	seal2Tampered := edoc.Next(&seal1, []byte(`{"stage":"sent","period":"2026-08"}`), nil)
	if seal2Tampered.Hash == seal2.Hash {
		t.Fatal("篡改内容后摘要未变化，测试前提不成立")
	}
	if edoc.Verify([]edoc.Seal{seal1, seal2Tampered, seal3}) {
		t.Fatal("篡改中间版本内容后 Verify 仍通过，防篡改失效")
	}
	// 直接改写中间环 Hash 同样应被检出。
	broken := []edoc.Seal{seal1, seal2, seal3}
	broken[1].Hash = edoc.SHA256([]byte("tampered"))
	if edoc.Verify(broken) {
		t.Fatal("直接改写中间环摘要后 Verify 仍通过，防篡改失效")
	}
}
