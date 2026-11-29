package regreport

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"gorm.io/gorm"

	"nextgrain--git/core/job"
	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/edoc"
	"nextgrain--git/pkg/idgen"
)

// Service 是 Regreport 的业务层：只经 gorm 参数化查询，租户隔离由 TenantModel 自动追加。
type Service struct {
	db       *gorm.DB
	uploader Uploader
	endpoint string
	strict   bool
	// 官方上报报文参数（见 message.go）：P0 可留空走占位，接入省级/国家平台时注入。
	uid     string           // 省份行政区划代码 uid（String(6)）
	orderID string           // 国家平台下发的指令 ID orderid
	signer  Signer           // 身份签名器（默认 PlainSigner，2020 兼容明文）
	czBz    string           // 每条记录的 czbz（默认 i 新增）
	clock   func() time.Time // 报文时间源（默认 time.Now，单测可注入）
	msgID   func() string    // 报文标识生成器（默认 NewMessageID）
}

// NewService 构造业务层，默认使用 P0 的 MockUploader（接入真实平台时用 WithUploader 替换）。
// 身份签名器由 NEXADMIN_REGPREPORT_SIGNER 选择：sm2 用 SM2Signer，未设置/plain/未知值用 PlainSigner。
func NewService(db *gorm.DB) *Service {
	s := &Service{db: db, uploader: MockUploader{}, czBz: CzbzInsert, clock: time.Now, signer: DefaultSigner}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("NEXADMIN_REGPREPORT_SIGNER")), "sm2") {
		s.signer = SM2Signer{}
	}
	return s
}

// WithUploader 替换上传器（接入真实平台或单测注入失败钩子）；nil 时保持不变。
func (s *Service) WithUploader(u Uploader) *Service {
	if u != nil {
		s.uploader = u
	}
	return s
}

// WithEndpoint 设置上报地址（省级/国家平台接入地址；真实地址为阻塞项，见 docs-biz/10 §5.3）。
func (s *Service) WithEndpoint(endpoint string) *Service {
	s.endpoint = endpoint
	return s
}

// WithStrictSend 开关「严格上报」。默认关闭：上传失败仍返回 nil error，靠 status=failed + 重试队列表达；
// 开启后上传失败在落库（置 failed / 记录 last_code、last_message、next_retry_at）之后，额外返回 502 业务错误，
// 便于调用方与前端直接感知失败。无论开关，失败都不落 seal、都会进入重试队列。
func (s *Service) WithStrictSend(on bool) *Service {
	s.strict = on
	return s
}

// WithUID 设置省份行政区划代码（报文 uid，String(6)）。
func (s *Service) WithUID(uid string) *Service {
	s.uid = uid
	return s
}

// WithOrderID 设置国家平台下发的指令 ID（报文 orderid）。
func (s *Service) WithOrderID(id string) *Service {
	s.orderID = id
	return s
}

// WithSigner 设置身份签名器（默认 PlainSigner；2022 国密用 SM2Signer）；nil 时保持不变。
func (s *Service) WithSigner(sg Signer) *Service {
	if sg != nil {
		s.signer = sg
	}
	return s
}

// WithCzbz 设置每条记录的操作标志 czbz（i/u/d）；空值保持默认 i。
func (s *Service) WithCzbz(v string) *Service {
	if strings.TrimSpace(v) != "" {
		s.czBz = v
	}
	return s
}

// WithClock 注入报文时间源（签名日期与 zhgxsj 缺省值）；nil 时保持不变。
func (s *Service) WithClock(fn func() time.Time) *Service {
	if fn != nil {
		s.clock = fn
	}
	return s
}

// WithMessageID 注入报文标识生成器（默认 NewMessageID 生成 32 位 uuid）；nil 时保持不变。
func (s *Service) WithMessageID(fn func() string) *Service {
	if fn != nil {
		s.msgID = fn
	}
	return s
}

// now 返回报文时间源当前时间（clock 未设置时用 time.Now）。
func (s *Service) now() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now()
}

// newMessageID 生成一个报文标识（msgID 未设置时用 NewMessageID）。
func (s *Service) newMessageID() string {
	if s.msgID != nil {
		return s.msgID()
	}
	return NewMessageID()
}

func badReq(msg string) error { return response.BadRequest("error.bad_request").WithMsg(msg) }

func ids64(ids []idgen.ID) []int64 {
	out := make([]int64, len(ids))
	for i, v := range ids {
		out[i] = int64(v)
	}
	return out
}

func toView(m *Regreport) View {
	return View{
		ID:         m.ID,
		ReportType: m.ReportType,
		Period:     m.Period,
		Status:     m.Status,
		SentAt:     m.SentAt,
		CreatedAt:  m.CreatedAt,
		UpdatedAt:  m.UpdatedAt,
	}
}

// apply 把请求体写到模型上。
func (f Form) apply(m *Regreport) error {
	m.ReportType = strings.TrimSpace(f.ReportType)
	m.Period = strings.TrimSpace(f.Period)
	m.Status = strings.TrimSpace(f.Status)
	tSentAt, err := parseTime(f.SentAt)
	if err != nil {
		return badReq("invalid sentAt")
	}
	m.SentAt = tSentAt
	return nil
}

func (s *Service) get(ctx context.Context, id idgen.ID) (*Regreport, error) {
	var m Regreport
	err := s.db.WithContext(ctx).First(&m, "id = ?", int64(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, response.NotFound("error.not_found")
	}
	return &m, err
}

// List 分页列表，支持关键字与筛选；按 id 倒序（新的在前）。
func (s *Service) List(ctx context.Context, q ListQuery) ([]View, int64, error) {
	base := s.db.WithContext(ctx).Model(&Regreport{})
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := likeArg(kw)
		base = base.Where("(report_type LIKE ? OR period LIKE ? OR status LIKE ?)", like, like, like)
	}
	for col, v := range q.Filters {
		base = base.Where(col+" = ?", v)
	}
	base = base.Session(&gorm.Session{})
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []Regreport
	err := base.Order("id DESC").
		Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize).Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	out := make([]View, len(rows))
	for i := range rows {
		out[i] = toView(&rows[i])
	}
	return out, total, nil
}

// Get 返回详情。
func (s *Service) Get(ctx context.Context, id idgen.ID) (*View, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	v := toView(m)
	return &v, nil
}

// Save 新增（id 为 0）或修改。
func (s *Service) Save(ctx context.Context, id idgen.ID, f Form) (*View, error) {
	var m Regreport
	if id != 0 {
		cur, err := s.get(ctx, id)
		if err != nil {
			return nil, err
		}
		m = *cur
	}
	if err := f.apply(&m); err != nil {
		return nil, err
	}
	db := s.db.WithContext(ctx)
	if id == 0 {
		if err := db.Create(&m).Error; err != nil {
			return nil, err
		}
	} else if err := db.Save(&m).Error; err != nil {
		return nil, err
	}
	v := toView(&m)
	return &v, nil
}

// Delete 删除（不存在的 ID 忽略）。
func (s *Service) Delete(ctx context.Context, ids []idgen.ID) error {
	return s.db.WithContext(ctx).Where("id IN ?", ids64(ids)).Delete(&Regreport{}).Error
}

// Retry 重发一条记录：failed 走上传（成功后置 sent），sent 幂等直接返回。
func (s *Service) Retry(ctx context.Context, id idgen.ID) (*View, edoc.Seal, error) {
	return s.Send(ctx, id)
}

// retryJobBatch 单次重试的批量上限。
const retryJobBatch = 50

// RetryJob 是 regreport.retry 的任务处理器：扫描到期的失败记录，限批量逐条重试并汇报结果。
func (s *Service) RetryJob(ctx context.Context, _ *job.Job, report job.Report) (job.ResultFile, error) {
	report(0, "开始重试到期的上报")
	attempted, succeeded, failed, err := s.retryDue(ctx, retryJobBatch)
	if err != nil {
		return job.ResultFile{}, err
	}
	report(100, fmt.Sprintf("重试 %d 条，成功 %d 条，仍失败 %d 条", attempted, succeeded, failed))
	return job.ResultFile{}, nil
}

// retryDue 扫描 status='failed' 且 next_retry_at 为空或已到期的记录（单次最多 limit 条），逐条重试。
// limit 非法（<=0 或 >200）时回落到 retryJobBatch。
func (s *Service) retryDue(ctx context.Context, limit int) (attempted, succeeded, failed int, err error) {
	if limit <= 0 || limit > 200 {
		limit = retryJobBatch
	}
	var rows []Regreport
	if err = s.db.WithContext(ctx).
		Where("status = ? AND (next_retry_at IS NULL OR next_retry_at <= ?)", "failed", time.Now()).
		Order("id ASC").Limit(limit).Find(&rows).Error; err != nil {
		return 0, 0, 0, err
	}
	for i := range rows {
		attempted++
		if _, e := s.deliver(ctx, &rows[i]); e != nil || rows[i].Status != "sent" {
			failed++
			continue
		}
		succeeded++
	}
	return attempted, succeeded, failed, nil
}
