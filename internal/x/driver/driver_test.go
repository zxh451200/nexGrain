package driver

import (
	"context"
	"errors"
	"testing"
)

// stub 是测试用的驱动：名字可配，Read 固定成功返回一条读数。
type stub struct {
	name string
}

func (s stub) Name() string { return s.name }

func (stub) Read(_ context.Context, points []Point) ([]Sample, error) {
	return make([]Sample, len(points)), nil
}

func TestRegisterGetAndNames(t *testing.T) {
	if err := Register(stub{name: "test-alpha"}); err != nil {
		t.Fatalf("register alpha: %v", err)
	}
	got, ok := Get("test-alpha")
	if !ok {
		t.Fatal("Get(test-alpha) not found")
	}
	if got.Name() != "test-alpha" {
		t.Fatalf("Get returned wrong driver: %q", got.Name())
	}

	if _, ok := Get("test-nonexistent"); ok {
		t.Fatal("Get of unknown name must miss")
	}

	names := Names()
	if !contains(names, "test-alpha") {
		t.Fatalf("Names missing test-alpha: %v", names)
	}
	for i := 1; i < len(names); i++ {
		if names[i-1] >= names[i] {
			t.Fatalf("Names not sorted: %v", names)
		}
	}
}

func TestRegisterDuplicate(t *testing.T) {
	if err := Register(stub{name: "test-dup"}); err != nil {
		t.Fatalf("first register: %v", err)
	}
	if err := Register(stub{name: "test-dup"}); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("want ErrDuplicate, got %v", err)
	}
}

func TestRegisterRejectsNilAndEmptyName(t *testing.T) {
	if err := Register(nil); err == nil {
		t.Fatal("nil driver must be rejected")
	}
	if err := Register(stub{name: ""}); err == nil {
		t.Fatal("empty name must be rejected")
	}
}

// TestDriversRegisteredZeroValue 校验三个真实驱动的零值即可注册、可枚举，且未配置地址时
// Read 返回分类错误（ErrNotConfigured / ErrBadAddress）而非 panic；ErrNotImplemented 变量保留。
func TestDriversRegisteredZeroValue(t *testing.T) {
	if ErrNotImplemented == nil {
		t.Fatal("ErrNotImplemented 应保留")
	}
	drivers := []Driver{Modbus{}, MQTT{}, RS485{}}
	want := map[string]bool{"modbus": true, "mqtt": true, "rs485": true, "serial": true}
	ctx := context.Background()
	points := []Point{{Code: "p1", Metric: "temperature", Unit: "℃"}}
	for _, d := range drivers {
		if !want[d.Name()] {
			t.Fatalf("unexpected driver name %q", d.Name())
		}
		got, ok := Get(d.Name())
		if !ok {
			t.Fatalf("driver %q not registered", d.Name())
		}
		if got.Name() != d.Name() {
			t.Fatalf("registered driver mismatch: %q vs %q", got.Name(), d.Name())
		}
		samples, err := got.Read(ctx, points)
		if err == nil {
			t.Fatalf("%s.Read 未配置地址时应返回错误", d.Name())
		}
		if errors.Is(err, ErrNotImplemented) {
			t.Fatalf("%s.Read 不应再返回 ErrNotImplemented: %v", d.Name(), err)
		}
		if !errors.Is(err, ErrNotConfigured) && !errors.Is(err, ErrBadAddress) {
			t.Fatalf("%s.Read 应返回分类错误，得到 %v", d.Name(), err)
		}
		if samples != nil {
			t.Fatalf("%s.Read 出错时应返回 nil 样本，得到 %v", d.Name(), samples)
		}
	}
}

func TestParseAddr(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want map[string]string
	}{
		{"modbus", "ip=192.168.1.10;unit=2;func=03;reg=0x0100", map[string]string{"ip": "192.168.1.10", "unit": "2", "func": "03", "reg": "0x0100"}},
		{"rs485", "device=tcp://192.168.1.20:4001;slave=1;func=03;reg=0x0000", map[string]string{"device": "tcp://192.168.1.20:4001", "slave": "1", "func": "03", "reg": "0x0000"}},
		{"blank/upper/empty segs", " IP = 10.0.0.1 ;; Unit=3 ;", map[string]string{"ip": "10.0.0.1", "unit": "3"}},
		{"pure topic", "qc/grain/1/temperature", map[string]string{}},
		{"empty", "", map[string]string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseAddr(tc.in)
			if len(got) != len(tc.want) {
				t.Fatalf("ParseAddr(%q)=%v, 期望 %v", tc.in, got, tc.want)
			}
			for k, v := range tc.want {
				if got[k] != v {
					t.Errorf("ParseAddr(%q)[%q]=%q, 期望 %q", tc.in, k, got[k], v)
				}
			}
		})
	}
}

func TestAddrHelpers(t *testing.T) {
	m := ParseAddr("reg=0x0100;len=2;scale=0.5;slave=ab;tag=x")
	if _, err := AddrInt(m, "reg", 0); err != nil {
		t.Errorf("AddrInt reg: %v", err)
	}
	if v, _ := AddrInt(m, "reg", 0); v != 256 {
		t.Errorf("AddrInt(0x0100)=%d, 期望 256", v)
	}
	if v, _ := AddrInt(m, "len", 1); v != 2 {
		t.Errorf("AddrInt(len)=%d, 期望 2", v)
	}
	if v, _ := AddrInt(m, "missing", 7); v != 7 {
		t.Errorf("AddrInt 缺省应回退 def, 得到 %d", v)
	}
	if v, err := AddrFloat(m, "scale", 0); err != nil || v != 0.5 {
		t.Errorf("AddrFloat(scale)=%v err=%v, 期望 0.5", v, err)
	}
	if _, err := AddrInt(m, "slave", 0); !errors.Is(err, ErrBadAddress) {
		t.Errorf("AddrInt 非法值应返回 ErrBadAddress, 得到 %v", err)
	}
	if _, err := AddrByte(ParseAddr("unit=999"), "unit", 1); !errors.Is(err, ErrBadAddress) {
		t.Errorf("AddrByte 越界应返回 ErrBadAddress, 得到 %v", err)
	}
	if v, _ := AddrByte(ParseAddr("unit=2"), "unit", 1); v != 2 {
		t.Errorf("AddrByte(unit)=%d, 期望 2", v)
	}
	if !AddrBool(ParseAddr("signed=true"), "signed", false) {
		t.Error("AddrBool(true) 应返回 true")
	}
	if AddrBool(ParseAddr("signed=0"), "signed", true) {
		t.Error("AddrBool(0) 应返回 false")
	}
	if !AddrBool(ParseAddr("x=1"), "missing", true) {
		t.Error("AddrBool 缺省应回退 def")
	}
}

func TestApplyScale(t *testing.T) {
	cases := []struct {
		raw      float64
		scale    float64
		decimals int
		want     float64
	}{
		{220, 1, 0, 220},
		{220, 0, 0, 220},
		{65538, 0.5, 0, 32769},
		{12345, 0.1, 2, 1234.5},
	}
	for _, tc := range cases {
		if got := applyScale(tc.raw, tc.scale, tc.decimals); got != tc.want {
			t.Errorf("applyScale(%v,%v,%d)=%v, 期望 %v", tc.raw, tc.scale, tc.decimals, got, tc.want)
		}
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
