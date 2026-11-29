package sip

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"strings"
)

// Challenge 是 401/407 响应里 Digest 挑战的解析结果（RFC 2617）。
type Challenge struct {
	Realm     string
	Nonce     string
	Opaque    string
	Qop       string // "auth" 或空
	Algorithm string // 默认 MD5
}

// ParseChallenge 解析 WWW-Authenticate / Proxy-Authenticate 头值（仅 Digest 方案）。
func ParseChallenge(header string) (*Challenge, error) {
	h := strings.TrimSpace(header)
	if h == "" {
		return nil, fmt.Errorf("%w: 缺少认证挑战头", ErrUnauthorized)
	}
	const prefix = "digest "
	if !strings.HasPrefix(strings.ToLower(h), prefix) {
		return nil, fmt.Errorf("%w: 不支持的认证方案 %q", ErrUnauthorized, h)
	}
	p := parseAuthParams(h[len(prefix):])
	c := &Challenge{
		Realm:     p["realm"],
		Nonce:     p["nonce"],
		Opaque:    p["opaque"],
		Qop:       p["qop"],
		Algorithm: p["algorithm"],
	}
	if c.Realm == "" || c.Nonce == "" {
		return nil, fmt.Errorf("%w: 认证挑战缺少 realm/nonce", ErrUnauthorized)
	}
	return c, nil
}

// Authorization 计算 Digest 认证的 Authorization 头值（RFC 2617：qop=auth 或 Legacy 均支持）。
// method 为请求方法（REGISTER / MESSAGE），uri 为请求行 Request-URI。
func (ch *Challenge) Authorization(username, password, method, uri string) string {
	ha1 := md5hex(username + ":" + ch.Realm + ":" + password)
	ha2 := md5hex(method + ":" + uri)
	qop := strings.ToLower(strings.TrimSpace(ch.Qop))
	var (
		response string
		extra    string
	)
	if qop == "auth" {
		const nc = "00000001"
		cnonce := randHex(8)
		response = md5hex(ha1 + ":" + ch.Nonce + ":" + nc + ":" + cnonce + ":" + qop + ":" + ha2)
		extra = fmt.Sprintf(", qop=%s, nc=%s, cnonce=%q", qop, nc, cnonce)
	} else {
		response = md5hex(ha1 + ":" + ch.Nonce + ":" + ha2)
	}
	var b strings.Builder
	fmt.Fprintf(&b, `Digest username="%s", realm="%s", nonce="%s", uri="%s", response="%s", algorithm=MD5`,
		username, ch.Realm, ch.Nonce, uri, response)
	b.WriteString(extra)
	if ch.Opaque != "" {
		fmt.Fprintf(&b, `, opaque="%s"`, ch.Opaque)
	}
	return b.String()
}

// parseAuthParams 解析逗号分隔的 key=value（value 可带双引号）。
func parseAuthParams(s string) map[string]string {
	out := map[string]string{}
	for len(s) > 0 {
		s = strings.TrimLeft(s, " \t,")
		if s == "" {
			break
		}
		eq := strings.IndexByte(s, '=')
		if eq < 0 {
			break
		}
		key := strings.ToLower(strings.TrimSpace(s[:eq]))
		rest := strings.TrimLeft(s[eq+1:], " \t")
		var val string
		if strings.HasPrefix(rest, `"`) {
			rest = rest[1:]
			if end := strings.IndexByte(rest, '"'); end >= 0 {
				val, rest = rest[:end], rest[end+1:]
			} else {
				val, rest = rest, ""
			}
		} else if end := strings.IndexByte(rest, ','); end >= 0 {
			val, rest = strings.TrimSpace(rest[:end]), rest[end:]
		} else {
			val, rest = strings.TrimSpace(rest), ""
		}
		if key != "" {
			out[key] = val
		}
		s = rest
	}
	return out
}

// md5hex 返回字符串的 MD5 十六进制摘要（小写）。
func md5hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}
