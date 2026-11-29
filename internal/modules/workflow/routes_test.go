package workflow

import (
	"testing"

	"github.com/gin-gonic/gin"

	"nextgrain--git/core"
)

// TestRoutesRegisterWithoutConflict 路由注册门禁：/wf-* 是独立前缀，避免与 /workflows/:id 冲突。
func TestRoutesRegisterWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	e := gin.New()
	module{}.Register(e.Group("/api/v1"), &core.Deps{})
}
