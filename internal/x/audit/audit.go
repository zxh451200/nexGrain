// Package audit 为业务模块的写操作提供审计中间件。
//
// 内置 log 模块只有在自身的 Register 阶段才通过 Store 暴露 Default()，而业务模块的 init/Register
// 早于内置模块，所以这里不能在注册阶段取 Default()，改为在请求时解析（模块被停用时为 nil）。
package audit

import (
	"github.com/gin-gonic/gin"

	logmod "nextgrain--git/modules/log"
)

// auditStore 是审计日志 store 的最小接缝：内置 log 模块的 *Service 满足它（Middleware 方法集一致）。
// 抽成接口只为让单测注入 fake，从而在不注册内置模块、不连数据库的情况下覆盖「store 非 nil」分支。
type auditStore interface {
	Middleware(module, typ string) gin.HandlerFunc
}

// storeFor 取当前审计日志 store：默认取内置 log 模块的 Default()，模块被停用时返回 nil。
// 抽成包级变量作为可注入的接缝：取数仍在请求时进行，语义与原实现完全一致。
var storeFor = func() auditStore {
	if s := logmod.Default(); s != nil {
		return s
	}
	return nil
}

// middlewareFor 取 store 并返回审计中间件：store 为 nil（模块停用）时直接放行，不阻断请求。
// 抽成包级变量便于单测注入 fake，验证 Wrap 对 module/typ 的透传与放行行为。
var middlewareFor = func(module, typ string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if s := storeFor(); s != nil {
			s.Middleware(module, typ)(c)
			return
		}
		c.Next()
	}
}

// Wrap 返回挂到写操作路由上的审计中间件：记录谁、何时、对哪个模块做了什么。
func Wrap(module, typ string) gin.HandlerFunc {
	return middlewareFor(module, typ)
}
