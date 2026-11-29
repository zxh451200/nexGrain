package driver

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseAddr 解析点表地址串（见 docs-biz/05-点表模板.md §4）：
// 形如 "ip=192.168.1.10;unit=2;func=03;reg=0x0100" 的分号分隔 key=value 列表。
//
// 规则：按 ';' 分段；每段按首个 '=' 拆成 key/value；两端空白去除；key 统一转小写；
// 不含 '=' 或 key 为空的段被忽略。返回值永不为 nil（无有效键值对时为空 map）。
//
// 对不含 '=' 的整串（如 MQTT 的纯 topic "qc/grain/1/temperature"），返回空 map，
// 由 MQTT 驱动按「整串即 topic」处理。
func ParseAddr(s string) map[string]string {
	out := map[string]string{}
	for _, seg := range strings.Split(s, ";") {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		i := strings.IndexByte(seg, '=')
		if i <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(seg[:i]))
		val := strings.TrimSpace(seg[i+1:])
		if key == "" {
			continue
		}
		out[key] = val
	}
	return out
}

// AddrString 取字符串值；键不存在或为空时返回 def。
func AddrString(m map[string]string, key, def string) string {
	if v, ok := m[strings.ToLower(key)]; ok && v != "" {
		return v
	}
	return def
}

// AddrInt 取整数值，支持十进制与 "0x" 前缀十六进制；键不存在或为空时返回 def。
// 值非法时返回包装了 ErrBadAddress 的错误。
func AddrInt(m map[string]string, key string, def int) (int, error) {
	v, ok := m[strings.ToLower(key)]
	if !ok || v == "" {
		return def, nil
	}
	n, err := parseUint(v, 63)
	if err != nil {
		return 0, fmt.Errorf("%w: 字段 %s=%q 不是合法整数", ErrBadAddress, key, v)
	}
	return int(n), nil
}

// AddrByte 取 0..255 的字节值；键不存在或为空时返回 def。
func AddrByte(m map[string]string, key string, def byte) (byte, error) {
	v, ok := m[strings.ToLower(key)]
	if !ok || v == "" {
		return def, nil
	}
	n, err := parseUint(v, 8)
	if err != nil {
		return 0, fmt.Errorf("%w: 字段 %s=%q 不是合法字节(0..255)", ErrBadAddress, key, v)
	}
	return byte(n), nil
}

// AddrFloat 取浮点值；键不存在或为空时返回 def。值非法时返回包装了 ErrBadAddress 的错误。
func AddrFloat(m map[string]string, key string, def float64) (float64, error) {
	v, ok := m[strings.ToLower(key)]
	if !ok || v == "" {
		return def, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: 字段 %s=%q 不是合法数字", ErrBadAddress, key, v)
	}
	return f, nil
}

// AddrBool 取布尔值，接受 1/true/yes/on/y/t（大小写不敏感）；键不存在或取值无法识别时返回 def。
func AddrBool(m map[string]string, key string, def bool) bool {
	v, ok := m[strings.ToLower(key)]
	if !ok || v == "" {
		return def
	}
	switch strings.ToLower(v) {
	case "1", "true", "yes", "on", "y", "t":
		return true
	case "0", "false", "no", "off", "n", "f":
		return false
	default:
		return def
	}
}

// parseUint 解析十进制或 0x 前缀十六进制整数，并按 bits 限制上界。
func parseUint(s string, bits int) (uint64, error) {
	t := strings.TrimSpace(s)
	base := 10
	if strings.HasPrefix(t, "0x") || strings.HasPrefix(t, "0X") {
		base = 16
		t = t[2:]
	}
	return strconv.ParseUint(t, base, bits)
}
