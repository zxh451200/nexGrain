package control

import (
	"context"
	"sort"
	"time"
)

// TaskResult 是设备侧 / 网关返回的下发反馈（code 为 0 视为已受理）。
type TaskResult struct {
	Code    int
	Message string
}

// Dispatcher 是控制下发的统一抽象：P0 用 MockDispatcher 只登记与记录、绝不真正操作设备
// （对齐 docs-biz/09 §3「智能控制：真实设备下发与断点续传待环境」）；现场接入真实网关 / PLC 时
// 换成真实实现而不改上层业务与 UI。
type Dispatcher interface {
	// Name 返回下发器标识。
	Name() string
	// Dispatch 向设备下发一条任务，返回设备反馈；失败（网络/协议）以 error 表达。
	Dispatch(ctx context.Context, task ControlTask) (TaskResult, error)
}

// MockDispatcher 是 P0 的模拟下发器：默认返回 {Code:0, Message:"ok"}、nil 错误，便于无真实设备时联调。
type MockDispatcher struct {
	// Fail 是可注入的失败钩子：非 nil 时按钩子返回，供单测模拟下发失败与断点续传重试。
	Fail func(ctx context.Context, task ControlTask) (TaskResult, error)
}

// Name 返回下发器标识。
func (MockDispatcher) Name() string { return "mock" }

// Dispatch 默认成功；注入 Fail 后按钩子返回。
func (d MockDispatcher) Dispatch(ctx context.Context, task ControlTask) (TaskResult, error) {
	if d.Fail != nil {
		return d.Fail(ctx, task)
	}
	return TaskResult{Code: 0, Message: "ok"}, nil
}

// dispatchers 是下发器注册表：名字 -> 构造函数。
var dispatchers = map[string]func() Dispatcher{
	"mock": func() Dispatcher { return MockDispatcher{} },
}

// Names 返回已注册的下发器名（升序）。
func Names() []string {
	out := make([]string, 0, len(dispatchers))
	for name := range dispatchers {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// NewDispatcher 按名字构造下发器；未知名字返回 false。
func NewDispatcher(name string) (Dispatcher, bool) {
	factory, ok := dispatchers[name]
	if !ok {
		return nil, false
	}
	return factory(), true
}

// dispatcherOrDefault 取指定下发器；空名或未知名回落 mock（P0 唯一实现），保证不会因此拒绝请求。
func dispatcherOrDefault(name string) Dispatcher {
	if d, ok := NewDispatcher(name); ok {
		return d
	}
	d, _ := NewDispatcher("mock")
	return d
}

// defaultDispatcherName 是缺省下发器名。
const defaultDispatcherName = "mock"

// backoffCap 是断点续传退避的上限。
const backoffCap = time.Hour

// nextBackoff 返回第 attempts 次失败后的重试间隔（断点续传退避）：1/5/15/60 分钟，上限 60 分钟。
func nextBackoff(attempts int) time.Duration {
	switch {
	case attempts <= 1:
		return time.Minute
	case attempts == 2:
		return 5 * time.Minute
	case attempts == 3:
		return 15 * time.Minute
	}
	return backoffCap
}
