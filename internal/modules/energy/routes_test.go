package energy

import (
	"testing"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core"
)

// TestRoutesRegisterWithoutConflict 路由注册门禁：静态路径 /energies/summary、/energies/export-async
// 若与 /energies/:id 冲突，gin 会在注册时 panic；这里提前到测试期暴露。
func TestRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}
