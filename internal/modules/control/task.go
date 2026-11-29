package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/database"
	"nextgrain--git/core/job"
	"nextgrain--git/core/response"
	"nextgrain--git/pkg/idgen"
)

// 下发任务状态机：pending（待下发）→ sent（已下发，设备已受理）→ ack（已回执）；
// 失败置 failed 并写 next_retry_at，由断点续传（DispatchDue / control.dispatch 任务）按退避重试。
const (
	taskPending = "pending"
	taskSent    = "sent"
	taskAck     = "ack"
	taskFailed  = "failed"
)

// jobTypeTaskDispatch 是断点续传的后台任务类型（core/job）：批处理到期的下发任务。
const jobTypeTaskDispatch = "control.dispatch"

// 断点续传：单批最多补发 taskDispatchBatch 条；退避上限见 backoffCap（dispatch.go）。
const taskDispatchBatch = 50

// ControlTask 对应表 control_task：一条控制指令的下发任务。
// P0/P1 只登记与记录（下发器为模拟实现），绝不真正操作设备。
type ControlTask struct {
	database.TenantModel
	ControlID   int64      `gorm:"column:control_id"`
	Warehouse   string     `gorm:"column:warehouse"`
	Action      string     `gorm:"column:action"`
	Payload     string     `gorm:"column:payload"`
	Status      string     `gorm:"column:status"`
	Attempts    int        `gorm:"column:attempts"`
	LastCode    int        `gorm:"column:last_code"`
	LastMessage string     `gorm:"column:last_message"`
	NextRetryAt *time.Time `gorm:"column:next_retry_at"`
	SentAt      *time.Time `gorm:"column:sent_at"`
}

// TableName 返回业务表名（非 sys_ / plg_ 前缀）。
func (ControlTask) TableName() string { return "control_task" }

// TaskView 是下发任务的接口表示（ID 一律字符串）。
type TaskView struct {
	ID          idgen.ID   `json:"id"`
	ControlID   idgen.ID   `json:"controlId"`
	Warehouse   string     `json:"warehouse"`
	Action      string     `json:"action"`
	Payload     string     `json:"payload"`
	Status      string     `json:"status"`
	Attempts    int        `json:"attempts"`
	LastCode    int        `json:"lastCode"`
	LastMessage string     `json:"lastMessage"`
	NextRetryAt *time.Time `json:"nextRetryAt"`
	SentAt      *time.Time `json:"sentAt"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

func toTaskView(t *ControlTask) TaskView {
	return TaskView{
		ID:          t.ID,
		ControlID:   idgen.ID(t.ControlID),
		Warehouse:   t.Warehouse,
		Action:      t.Action,
		Payload:     t.Payload,
		Status:      t.Status,
		Attempts:    t.Attempts,
		LastCode:    t.LastCode,
		LastMessage: t.LastMessage,
		NextRetryAt: t.NextRetryAt,
		SentAt:      t.SentAt,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
	}
}

// TaskQuery 是下发任务的查询条件；字段来自固定查询参数。
type TaskQuery struct {
	Status    string
	ControlID idgen.ID
	Page      int
	PageSize  int
}

// payloadOf 是任务负载（JSON 文本）：记录下发时控制指令的快照，便于追溯与现场核对。
func payloadOf(m *Control) string {
	b, err := json.Marshal(gin.H{
		"controlId": m.ID.String(),
		"name":      m.Name,
		"kind":      m.Kind,
		"warehouse": m.Warehouse,
		"action":    m.Action,
		"decision":  m.Decision,
	})
	if err != nil {
		return "{}"
	}
	return string(b)
}

// newTask 由控制指令生成一条待下发任务（P0/P1 绝不真正下发设备）。
func newTask(m *Control) ControlTask {
	return ControlTask{
		ControlID: int64(m.ID),
		Warehouse: m.Warehouse,
		Action:    m.Action,
		Payload:   payloadOf(m),
		Status:    taskPending,
	}
}

// ListTasks 分页查询下发任务；可按状态 / 关联控制筛选；按 id 倒序（新的在前）。
func (s *Service) ListTasks(ctx context.Context, q TaskQuery) ([]TaskView, int64, error) {
	base := s.db.WithContext(ctx).Model(&ControlTask{})
	if st := strings.TrimSpace(q.Status); st != "" {
		base = base.Where("status = ?", st)
	}
	if q.ControlID != 0 {
		base = base.Where("control_id = ?", int64(q.ControlID))
	}
	base = base.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := make([]ControlTask, 0, q.PageSize)
	err := base.Order("id DESC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	out := make([]TaskView, len(rows))
	for i := range rows {
		out[i] = toTaskView(&rows[i])
	}
	return out, total, nil
}

func (s *Service) getTask(ctx context.Context, id idgen.ID) (*ControlTask, error) {
	var t ControlTask
	err := s.db.WithContext(ctx).First(&t, "id = ?", int64(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	return &t, err
}

// Dispatch 执行一次下发：先读到任务，调用下发器，按反馈推进状态与反馈字段。
// 成功（code=0）置 sent 并写 sent_at；失败或非零 code 置 failed 并按下发次数退避写 next_retry_at。
// 严格模式（WithStrictDispatch(true)）下失败额外返回 502；记录仍已置 failed，断点续传会继续补发。
func (s *Service) Dispatch(ctx context.Context, id idgen.ID, dispatcher string) (*TaskView, error) {
	return s.dispatch(ctx, id, dispatcherOrDefault(strings.TrimSpace(dispatcher)), s.strict)
}

// dispatch 在 dispatchWith 之上叠加可选的严格模式：只作用于单条下发 / 重试（Dispatch / Retry）。
// 批量断点续传（DispatchDue / DispatchDueJob）直接调 dispatchWith，**不**走严格模式，
// 从而保持「单条失败只计入 failed 计数、不中断整批」的既有语义。
func (s *Service) dispatch(ctx context.Context, id idgen.ID, d Dispatcher, strict bool) (*TaskView, error) {
	v, err := s.dispatchWith(ctx, id, d)
	if err != nil {
		return nil, err
	}
	if strict && v.Status == taskFailed {
		return nil, response.New(http.StatusBadGateway, "error.control.dispatch_failed")
	}
	return v, nil
}

func (s *Service) dispatchWith(ctx context.Context, id idgen.ID, d Dispatcher) (*TaskView, error) {
	t, err := s.getTask(ctx, id)
	if err != nil {
		return nil, err
	}
	res, derr := d.Dispatch(ctx, *t)
	now := time.Now()
	t.Attempts++
	switch {
	case derr != nil:
		t.Status = taskFailed
		t.LastMessage = derr.Error()
		next := now.Add(nextBackoff(t.Attempts))
		t.NextRetryAt = &next
	case res.Code == 0:
		t.Status = taskSent
		t.LastCode = res.Code
		t.LastMessage = res.Message
		t.SentAt = &now
		t.NextRetryAt = nil
	default:
		t.Status = taskFailed
		t.LastCode = res.Code
		t.LastMessage = res.Message
		next := now.Add(nextBackoff(t.Attempts))
		t.NextRetryAt = &next
	}
	if err := s.db.WithContext(ctx).Save(t).Error; err != nil {
		return nil, err
	}
	v := toTaskView(t)
	return &v, nil
}

// Retry 重试一条失败 / 待下发的任务（已下发或已回执的任务不允许重试）。
func (s *Service) Retry(ctx context.Context, id idgen.ID, dispatcher string) (*TaskView, error) {
	t, err := s.getTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if t.Status != taskFailed && t.Status != taskPending {
		return nil, badReq("只有「待下发」或「失败」的任务可以重试，当前状态：" + t.Status)
	}
	return s.Dispatch(ctx, id, dispatcher)
}

// DispatchDue 批处理到期的下发任务（断点续传）：取 pending / failed 且 next_retry_at 已到期的任务，
// 按 id 升序逐条下发（单批最多 limit 条），返回（成功, 失败）计数。
func (s *Service) DispatchDue(ctx context.Context, dispatcher string, limit int) (int, int, error) {
	if limit <= 0 || limit > 200 {
		limit = taskDispatchBatch
	}
	d := dispatcherOrDefault(strings.TrimSpace(dispatcher))
	now := time.Now()
	var rows []ControlTask
	err := s.db.WithContext(ctx).
		Where("status IN ?", []string{taskPending, taskFailed}).
		Where("next_retry_at IS NULL OR next_retry_at <= ?", now).
		Order("id ASC").Limit(limit).Find(&rows).Error
	if err != nil {
		return 0, 0, err
	}
	sent, failed := 0, 0
	for i := range rows {
		v, derr := s.dispatchWith(ctx, rows[i].ID, d)
		if derr != nil {
			return sent, failed, derr
		}
		if v.Status == taskSent || v.Status == taskAck {
			sent++
		} else {
			failed++
		}
	}
	return sent, failed, nil
}

// DispatchDueJob 是 control.dispatch 的任务处理器：由任务中心触发一次断点续传补发。
func (s *Service) DispatchDueJob(ctx context.Context, j *job.Job, report job.Report) (job.ResultFile, error) {
	var p struct {
		Dispatcher string `json:"dispatcher,omitempty"`
		Limit      int    `json:"limit,omitempty"`
	}
	if err := j.Decode(&p); err != nil {
		return job.ResultFile{}, job.Errorf("任务参数无效")
	}
	sent, failed, err := s.DispatchDue(ctx, p.Dispatcher, p.Limit)
	if err != nil {
		return job.ResultFile{}, err
	}
	report(100, fmt.Sprintf("补发完成：成功 %d 条、失败 %d 条", sent, failed))
	return job.ResultFile{}, nil
}

// ListTasks GET /controls/tasks
func (h *Handler) ListTasks(c *gin.Context) {
	page, size := response.ParsePage(c)
	q := TaskQuery{
		Status:   strings.TrimSpace(c.Query("status")),
		Page:     page,
		PageSize: size,
	}
	if raw := strings.TrimSpace(c.Query("controlId")); raw != "" {
		id, err := idgen.Parse(raw)
		if err != nil {
			response.Fail(c, response.BadRequest("error.bad_request").WithMsg("controlId 不是合法 ID"))
			return
		}
		q.ControlID = id
	}
	list, total, err := h.svc.ListTasks(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, page, size)
}

// dispatcherFromBody 取请求体里的下发器名（可空）。
func dispatcherFromBody(c *gin.Context) string {
	if c.Request.ContentLength == 0 {
		return ""
	}
	var body struct {
		Dispatcher string `json:"dispatcher"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		return ""
	}
	return strings.TrimSpace(body.Dispatcher)
}

// DispatchOne POST /controls/tasks/:id/dispatch，请求体可选 {"dispatcher":"mock"}。
func (h *Handler) DispatchOne(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.Dispatch(c.Request.Context(), id, dispatcherFromBody(c))
	respond(c, v, err)
}

// RetryOne POST /controls/tasks/:id/retry，请求体可选 {"dispatcher":"mock"}。
func (h *Handler) RetryOne(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, err := h.svc.Retry(c.Request.Context(), id, dispatcherFromBody(c))
	respond(c, v, err)
}

// Dispatchers GET /controls/dispatchers：返回可用下发器名（P0 只有 mock）。
func (h *Handler) Dispatchers(c *gin.Context) {
	response.OK(c, gin.H{"dispatchers": Names()})
}

// CreateDispatchDue POST /controls/tasks/dispatch-due：立即跑一轮「到期任务下发（断点续传）」（手动补跑）。
// 处理器改为调用导出的 DispatchDue（与用户区调度器同一逻辑，逻辑单一来源）；响应体保持
// {"dispatchers": [...], "batch": N} 不变。自动定时由 internal/modules/scheduler 承担，本端点只是手动补跑。
func (h *Handler) CreateDispatchDue(c *gin.Context) {
	if _, err := DispatchDue(h.svc.db, c.Request.Context()); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"dispatchers": Names(), "batch": taskDispatchBatch})
}
