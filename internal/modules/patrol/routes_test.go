package patrol

import (
	"testing"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core"
)

// TestRoutesRegisterWithoutConflict 路由注册门禁：静态路径 /patrols/templates 与 /patrols/:id 同级，
// /patrols/:id/start、/patrols/:id/finish、/patrols/:id/report、/patrols/:id/items 是 :id 的子路由；
// 若与 /patrols/:id 冲突，gin 会在注册时 panic，这里提前到测试期暴露。&core.Deps{} 也应能安全注册。
func TestRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}
