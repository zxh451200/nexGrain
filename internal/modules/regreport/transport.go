package regreport

import (
	"context"
	"sort"
)

// Result 是上级平台返回的上传反馈，对应官方反馈字段 code / result（docs-biz/10 §2.2）。
type Result struct {
	Code    int
	Message string
}

// Uploader 是上报传输的统一抽象：P0 用模拟上传器把「报文生成 + 结果落库 + 重试」先跑通，
// 接入省级/国家平台时换成真实 HTTP/签名实现而不改上层（见 docs-biz/10 §5.1「鉴权 / 传输」）。
type Uploader interface {
	// Name 返回上传器标识。
	Name() string
	// Upload 把报文上传到 endpoint，返回平台反馈 code/result。
	Upload(ctx context.Context, endpoint string, payload []byte) (Result, error)
}

// MockUploader 是 P0 的模拟上传器：默认返回 {Code:0, Message:"ok"}、nil 错误，便于无真实平台时联调。
type MockUploader struct {
	// Fail 是可注入的失败钩子：非 nil 时 Upload 直接返回它给出的 Result 与 error，供单测模拟上传失败。
	Fail func(ctx context.Context, endpoint string, payload []byte) (Result, error)
}

// Name 返回上传器标识。
func (MockUploader) Name() string { return "mock" }

// Upload 默认成功；注入 Fail 后按钩子返回。
func (u MockUploader) Upload(ctx context.Context, endpoint string, payload []byte) (Result, error) {
	if u.Fail != nil {
		return u.Fail(ctx, endpoint, payload)
	}
	return Result{Code: 0, Message: "ok"}, nil
}

// uploaders 是上传器注册表：名字 -> 构造函数。
var uploaders = map[string]func() Uploader{
	"mock": func() Uploader { return MockUploader{} },
}

// Names 返回已注册的上传器名（升序）。
func Names() []string {
	out := make([]string, 0, len(uploaders))
	for name := range uploaders {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// New 按名字构造上传器；未知名字返回 false。
func New(name string) (Uploader, bool) {
	factory, ok := uploaders[name]
	if !ok {
		return nil, false
	}
	return factory(), true
}
