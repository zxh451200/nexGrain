package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/bpmn"
	"nextgrain--git/pkg/idgen"
)

// 流程定义状态。
const (
	defStatusDraft     = "draft"
	defStatusPublished = "published"
	defStatusDisabled  = "disabled"
)

// ---------- 流程定义 ----------

func (s *Service) defGet(ctx context.Context, id idgen.ID) (*WfDef, error) {
	var m WfDef
	err := s.db.WithContext(ctx).First(&m, "id = ?", int64(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	return &m, err
}

func toDefView(m *WfDef) (DefView, error) {
	v := DefView{
		ID: m.ID, Key: m.DefKey, Name: m.Name, Status: m.Status,
		Version: m.Version, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
	if raw := strings.TrimSpace(m.Definition); raw != "" {
		if err := json.Unmarshal([]byte(raw), &v.Definition); err != nil {
			return DefView{}, response.BadRequest("error.bad_request").WithMsg("流程定义 JSON 损坏")
		}
	}
	return v, nil
}

// DefList 分页列出流程定义。
func (s *Service) DefList(ctx context.Context, q ListQuery) ([]DefView, int64, error) {
	base := s.db.WithContext(ctx).Model(&WfDef{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		base = base.Where("(def_key LIKE ? OR name LIKE ? OR status LIKE ?)", like, like, like)
	}
	for col, v := range q.Filters {
		base = base.Where(col+" = ?", v)
	}
	base = base.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []WfDef
	if err := base.Order("id DESC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]DefView, 0, len(rows))
	for i := range rows {
		v, err := toDefView(&rows[i])
		if err != nil {
			return nil, 0, err
		}
		out = append(out, v)
	}
	return out, total, nil
}

// DefGet 返回流程定义详情。
func (s *Service) DefGet(ctx context.Context, id idgen.ID) (*DefView, error) {
	m, err := s.defGet(ctx, id)
	if err != nil {
		return nil, err
	}
	v, err := toDefView(m)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// DefSave 新增（id=0）或更新流程定义；定义必须先通过 bpmn.Validate。
func (s *Service) DefSave(ctx context.Context, id idgen.ID, f DefForm) (*DefView, error) {
	if errs := bpmn.Validate(f.Definition); len(errs) > 0 {
		return nil, response.BadRequest("error.bad_request").WithMsg("流程定义非法: " + strings.Join(errs, "；"))
	}
	raw, err := json.Marshal(f.Definition)
	if err != nil {
		return nil, err
	}
	var m WfDef
	if id != 0 {
		cur, err := s.defGet(ctx, id)
		if err != nil {
			return nil, err
		}
		m = *cur
	}
	m.Name = strings.TrimSpace(f.Name)
	m.DefKey = strings.TrimSpace(f.Key)
	if m.DefKey == "" {
		m.DefKey = strings.TrimSpace(f.Definition.Key)
	}
	if status := strings.TrimSpace(f.Status); status != "" {
		m.Status = status
	}
	if m.Status == "" {
		m.Status = defStatusDraft
	}
	m.Definition = string(raw)
	db := s.db.WithContext(ctx)
	if id == 0 {
		m.Version = 1
		if err := db.Create(&m).Error; err != nil {
			return nil, err
		}
	} else {
		m.Version++
		if err := db.Save(&m).Error; err != nil {
			return nil, err
		}
	}
	v, err := toDefView(&m)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// DefDelete 删除流程定义（已发起的实例保留自己的状态快照，不受影响）。
func (s *Service) DefDelete(ctx context.Context, id idgen.ID) error {
	return s.db.WithContext(ctx).Where("id = ?", int64(id)).Delete(&WfDef{}).Error
}

// ---------- 流程实例 ----------

func decodeState(m *WfInst) (*bpmn.Instance, error) {
	inst := &bpmn.Instance{}
	if raw := strings.TrimSpace(m.StateJSON); raw != "" {
		if err := json.Unmarshal([]byte(raw), inst); err != nil {
			return nil, err
		}
	}
	return inst, nil
}

func toInstView(m *WfInst, inst *bpmn.Instance) InstView {
	v := InstView{
		ID: m.ID, DefID: m.DefID, DefKey: m.DefKey, Title: m.Title, BizType: m.BizType,
		BusinessKey: m.BusinessKey, Status: m.Status, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
		Current: []string{}, Done: []string{}, Vars: map[string]string{},
		Votes: map[string]bpmn.Vote{}, History: []bpmn.Event{},
	}
	if inst == nil {
		return v
	}
	if len(inst.Current) > 0 {
		v.Current = inst.Current
	}
	if len(inst.Done) > 0 {
		v.Done = inst.Done
	}
	if inst.Vars != nil {
		v.Vars = inst.Vars
	}
	if inst.Votes != nil {
		v.Votes = inst.Votes
	}
	if inst.History != nil {
		v.History = inst.History
	}
	return v
}

func (s *Service) instGet(ctx context.Context, id idgen.ID) (*WfInst, *bpmn.Instance, error) {
	var m WfInst
	err := s.db.WithContext(ctx).First(&m, "id = ?", int64(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, response.NotFound("error.not_found")
	}
	if err != nil {
		return nil, nil, err
	}
	inst, err := decodeState(&m)
	if err != nil {
		return nil, nil, response.BadRequest("error.bad_request").WithMsg("流程实例状态损坏")
	}
	return &m, inst, nil
}

// InstList 分页列出流程实例。
func (s *Service) InstList(ctx context.Context, q ListQuery) ([]InstView, int64, error) {
	base := s.db.WithContext(ctx).Model(&WfInst{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		base = base.Where("(title LIKE ? OR def_key LIKE ? OR business_key LIKE ?)", like, like, like)
	}
	for col, v := range q.Filters {
		base = base.Where(col+" = ?", v)
	}
	base = base.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []WfInst
	if err := base.Order("id DESC").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]InstView, 0, len(rows))
	for i := range rows {
		inst, err := decodeState(&rows[i])
		if err != nil {
			inst = nil
		}
		out = append(out, toInstView(&rows[i], inst))
	}
	return out, total, nil
}

// InstGet 返回流程实例详情。
func (s *Service) InstGet(ctx context.Context, id idgen.ID) (*InstView, error) {
	m, inst, err := s.instGet(ctx, id)
	if err != nil {
		return nil, err
	}
	v := toInstView(m, inst)
	return &v, nil
}

// InstStart 用一份已保存的定义发起实例；流程变量用于排他网关条件。
func (s *Service) InstStart(ctx context.Context, f InstForm, actor string) (*InstView, error) {
	defID, err := idgen.Parse(strings.TrimSpace(f.DefID))
	if err != nil || defID == 0 {
		return nil, response.BadRequest("error.bad_request").WithMsg("defId 无效")
	}
	def, err := s.defGet(ctx, defID)
	if err != nil {
		return nil, err
	}
	var definition bpmn.Definition
	if err := json.Unmarshal([]byte(def.Definition), &definition); err != nil {
		return nil, response.BadRequest("error.bad_request").WithMsg("流程定义 JSON 损坏")
	}
	inst, err := bpmn.Start(definition, f.Vars, actor, time.Now())
	if err != nil {
		return nil, response.BadRequest("error.bad_request").WithMsg(err.Error())
	}
	raw, err := json.Marshal(inst)
	if err != nil {
		return nil, err
	}
	m := WfInst{
		DefID: def.ID, DefKey: def.DefKey,
		Title: strings.TrimSpace(f.Title), BizType: strings.TrimSpace(f.BizType),
		BusinessKey: strings.TrimSpace(f.BusinessKey), Status: inst.Status, StateJSON: string(raw),
	}
	if err := s.db.WithContext(ctx).Create(&m).Error; err != nil {
		return nil, err
	}
	v := toInstView(&m, inst)
	return &v, nil
}

// instAct 是审批动作的公共流程：取实例 -> 取定义 -> 引擎计算 -> 落库。
func (s *Service) instAct(ctx context.Context, id idgen.ID, apply func(def bpmn.Definition, inst *bpmn.Instance, now time.Time) error) (*InstView, error) {
	m, inst, err := s.instGet(ctx, id)
	if err != nil {
		return nil, err
	}
	def, err := s.defGet(ctx, m.DefID)
	if err != nil {
		return nil, err
	}
	var definition bpmn.Definition
	if err := json.Unmarshal([]byte(def.Definition), &definition); err != nil {
		return nil, response.BadRequest("error.bad_request").WithMsg("流程定义 JSON 损坏")
	}
	if err := apply(definition, inst, time.Now()); err != nil {
		return nil, response.BadRequest("error.bad_request").WithMsg(err.Error())
	}
	raw, err := json.Marshal(inst)
	if err != nil {
		return nil, err
	}
	m.Status = inst.Status
	m.StateJSON = string(raw)
	if err := s.db.WithContext(ctx).Save(m).Error; err != nil {
		return nil, err
	}
	v := toInstView(m, inst)
	return &v, nil
}

// InstApprove 通过当前节点（会签需全部同意才推进）。
func (s *Service) InstApprove(ctx context.Context, id idgen.ID, actor, comment string) (*InstView, error) {
	return s.instAct(ctx, id, func(def bpmn.Definition, inst *bpmn.Instance, now time.Time) error {
		return bpmn.Approve(def, inst, actor, comment, now)
	})
}

// InstReject 驳回：整条实例置为 rejected。
func (s *Service) InstReject(ctx context.Context, id idgen.ID, actor, comment string) (*InstView, error) {
	return s.instAct(ctx, id, func(def bpmn.Definition, inst *bpmn.Instance, now time.Time) error {
		return bpmn.Reject(def, inst, actor, comment, now)
	})
}

// InstCountersign 加签：给当前节点追加审批人。
func (s *Service) InstCountersign(ctx context.Context, id idgen.ID, actor, approver, comment string) (*InstView, error) {
	return s.instAct(ctx, id, func(def bpmn.Definition, inst *bpmn.Instance, now time.Time) error {
		return bpmn.Countersign(def, inst, actor, approver, comment, now)
	})
}

// InstRollback 回退到指定审批节点并清空其下游投票。
func (s *Service) InstRollback(ctx context.Context, id idgen.ID, actor, toNode, comment string) (*InstView, error) {
	return s.instAct(ctx, id, func(def bpmn.Definition, inst *bpmn.Instance, now time.Time) error {
		return bpmn.Rollback(def, inst, actor, toNode, comment, now)
	})
}

// InstEscalate 超时升级到当前节点的 EscalateTo。
func (s *Service) InstEscalate(ctx context.Context, id idgen.ID, actor, comment string) (*InstView, error) {
	return s.instAct(ctx, id, func(def bpmn.Definition, inst *bpmn.Instance, now time.Time) error {
		return bpmn.Escalate(def, inst, actor, comment, now)
	})
}
