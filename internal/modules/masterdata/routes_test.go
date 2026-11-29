package masterdata

import (
	"testing"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core"
)

// TestRoutesRegisterWithoutConflict 路由注册门禁：gin 的静态路径与 :id 通配若冲突会在
// 注册时 panic，这里直接注册一遍，把「启动才炸」提前到测试期。
func TestRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}
