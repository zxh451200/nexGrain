package workflow

import (
	"time"

	"nextgrain--git/internal/x/bpmn"
	"nextgrain--git/pkg/idgen"
)

// DefView 是流程定义的接口表示。
type DefView struct {
	ID         idgen.ID        `json:"id"`
	Key        string          `json:"key"`
	Name       string          `json:"name"`
	Status     string          `json:"status"`
	Version    int             `json:"version"`
	Definition bpmn.Definition `json:"definition"`
	CreatedAt  time.Time       `json:"createdAt"`
	UpdatedAt  time.Time       `json:"updatedAt"`
}

// DefForm 是流程定义的请求体。
type DefForm struct {
	Key        string          `json:"key" binding:"max=64"`
	Name       string          `json:"name" binding:"required,max=255"`
	Status     string          `json:"status" binding:"max=32"`
	Definition bpmn.Definition `json:"definition"`
}

// InstView 是流程实例的接口表示（current/done/votes/history 均来自状态快照）。
type InstView struct {
	ID          idgen.ID             `json:"id"`
	DefID       idgen.ID             `json:"defId"`
	DefKey      string               `json:"defKey"`
	Title       string               `json:"title"`
	BizType     string               `json:"bizType"`
	BusinessKey string               `json:"businessKey"`
	Status      string               `json:"status"`
	Current     []string             `json:"current"`
	Done        []string             `json:"done"`
	Vars        map[string]string    `json:"vars"`
	Votes       map[string]bpmn.Vote `json:"votes"`
	History     []bpmn.Event         `json:"history"`
	CreatedAt   time.Time            `json:"createdAt"`
	UpdatedAt   time.Time            `json:"updatedAt"`
}

// InstForm 是发起流程实例的请求体；Vars 是流程变量（排他网关条件用）。
type InstForm struct {
	DefID       string            `json:"defId" binding:"required"`
	Title       string            `json:"title" binding:"required,max=255"`
	BizType     string            `json:"bizType" binding:"max=255"`
	BusinessKey string            `json:"businessKey" binding:"max=255"`
	Vars        map[string]string `json:"vars"`
}

// ActionForm 是审批动作的请求体：comment 通用，approver 用于加签，toNode 用于回退。
type ActionForm struct {
	Comment  string `json:"comment" binding:"max=1000"`
	Approver string `json:"approver" binding:"max=64"`
	ToNode   string `json:"toNode" binding:"max=64"`
}
