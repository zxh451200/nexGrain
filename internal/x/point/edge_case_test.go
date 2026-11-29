package point

import (
	"errors"
	"strings"
	"testing"
)

// failingReader 在首次 Read 即返回给定错误，用于覆盖 ParseCSV 的底层读取失败分支。
type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

// failingWriter 在前 keepOK 次写入成功后开始返回错误，用于覆盖 EncodeCSV 的底层写入失败分支。
type failingWriter struct {
	keepOK int
	n      int
	err    error
}

func (w *failingWriter) Write(p []byte) (int, error) {
	w.n++
	if w.n > w.keepOK {
		return 0, w.err
	}
	return len(p), nil
}

// TestParseCSVReadError 覆盖 ParseCSV 中 cr.ReadAll 返回错误的分支（读取层失败，而非内容非法）。
func TestParseCSVReadError(t *testing.T) {
	want := errors.New("读失败")
	_, err := ParseCSV(failingReader{err: want})
	if !errors.Is(err, want) {
		t.Fatalf("ParseCSV 应透传读错误，实际 %v", err)
	}
	if !strings.Contains(err.Error(), "CSV 解析失败") {
		t.Fatalf("错误应含「CSV 解析失败」前缀，实际 %q", err.Error())
	}
}

// TestParseCSVWithRulesParseError 覆盖 ParseCSVWithRules 中 ParseCSV 报错时的提前返回分支：
// 解析阶段（缺必填列 / 读取失败）出错时应原样透传，不进入规则校验。
func TestParseCSVWithRulesParseError(t *testing.T) {
	_, err := ParseCSVWithRules(strings.NewReader("zone,warehouse\n1号仓,1号仓\n"), Rules{})
	if err == nil || !strings.Contains(err.Error(), "表头缺少必填列") {
		t.Fatalf("缺必填列应透传解析错误，实际 %v", err)
	}
	if _, err := ParseCSVWithRules(failingReader{err: errors.New("boom")}, Rules{}); err == nil {
		t.Fatal("读取失败应返回错误，实际 nil")
	}
}

// TestValidateCapacityLimitDefaultAndBlank 覆盖 ValidateCapacityLimit 的两条分支：
// limit <= 0 时回落默认上限；device_code 为空 / 空白的行被 SlaveOf 判为空而跳过。
func TestValidateCapacityLimitDefaultAndBlank(t *testing.T) {
	small := []Point{{DeviceCode: "TC-01-A-01"}, {DeviceCode: "TC-02-A-01"}}
	for _, limit := range []int{0, -1} {
		if err := ValidateCapacityLimit(small, limit); err != nil {
			t.Fatalf("limit=%d 应回落默认上限 %d 并通过，实际 %v", limit, MaxSensorsPerSlave, err)
		}
	}
	// 默认上限确实生效：单分机 513 个、limit=0 时报超限。
	over := make([]Point, 0, MaxSensorsPerSlave+1)
	for i := 1; i <= MaxSensorsPerSlave+1; i++ {
		over = append(over, Point{DeviceCode: "TC-01-A-001"})
	}
	if err := ValidateCapacityLimit(over, 0); err == nil || !strings.Contains(err.Error(), "超出容量上限") {
		t.Fatalf("limit=0 应回落默认上限并报超限，实际 %v", err)
	}
	// 空 / 空白 device_code 的行不参与分机聚合（SlaveOf 返回空串）。
	blank := []Point{{DeviceCode: ""}, {DeviceCode: "   "}, {DeviceCode: "TC-01-A-01"}}
	if err := ValidateCapacityLimit(blank, 1); err != nil {
		t.Fatalf("空 device_code 应被跳过，实际 %v", err)
	}
}

// TestEncodeCSVRowWriteError 覆盖 EncodeCSV 中某一行写失败时的提前返回分支：
// 表头写入先入 bufio 缓冲，当行累计超过缓冲区触发 flush 且底层写失败时，EncodeCSV 透传该错误。
func TestEncodeCSVRowWriteError(t *testing.T) {
	rows := make([]Point, 0, 300)
	for i := 0; i < 300; i++ {
		rows = append(rows, Point{
			DeviceCode: "TC-01-A-001", Zone: "库区", Warehouse: "1号仓",
			PointType: "temperature", Unit: "℃", Protocol: "RS485",
			Address: "slave=1;reg=0x0000", ValueRange: "-40~125", Interval: "5m",
			AlarmHigh: ptr(25),
		})
	}
	want := errors.New("写失败")
	if err := EncodeCSV(&failingWriter{err: want}, rows); !errors.Is(err, want) {
		t.Fatalf("底层写失败应透传错误，实际 %v", err)
	}
}
