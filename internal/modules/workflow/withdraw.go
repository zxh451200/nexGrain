package workflow

import (
	"github.com/gin-gonic/gin"
)

// Withdraw POST /workflows/:id/withdraw：撤回已提交的审批（pending -> draft）。
func (h *Handler) Withdraw(c *gin.Context) { h.doAction(c, "withdraw") }
