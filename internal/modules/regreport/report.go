package regreport

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/edoc"
	"nextgrain--git/pkg/idgen"
)

// buildPayload 按官方上传报文契约把一条 Regreport 生成上传报文（见 message.go）：
// 外层 id/uid/orderid/access_token/datalength/data/digst，data 为单条记录数组，
// 记录带 czbz（默认 i）与 zhgxsj。uid / orderid / signer 由 Service 配置（P0 可留空，接入平台时注入）。
func (s *Service) buildPayload(m *Regreport) ([]byte, error) {
	at := s.now()
	rec := BuildRecord(m, s.czBz, at)
	return BuildUploadMessage(EnvelopeInput{
		ID:      s.newMessageID(),
		UID:     s.uid,
		OrderID: s.orderID,
		Signer:  s.signer,
		Now:     at,
		Records: []Record{rec},
	})
}

// deliver 生成报文并上传，再按结果落库（上传在数据库事务外进行，避免网络调用占用事务）：
//   - 上传成功：在同一事务里 edoc.Append 落防篡改摘要并把状态推进为 sent（写 sent_at/last_code/last_message）；
//   - 上传失败：置 failed 并记录 last_code/last_message/next_retry_at 供重试队列重发；失败不落 seal（只有成功上传才留痕）。
//   - 严格模式（WithStrictSend(true)）：上传失败在落库后额外返回 502 业务错误，默认关闭（返回 nil error）。
//
// 两种情况都 Attempts++。
func (s *Service) deliver(ctx context.Context, m *Regreport) (edoc.Seal, error) {
	payload, err := s.buildPayload(m)
	if err != nil {
		return edoc.Seal{}, err
	}
	now := time.Now()
	res, upErr := s.uploader.Upload(ctx, s.endpoint, payload)
	m.Attempts++

	db := s.db.WithContext(ctx)
	if upErr != nil {
		m.Status = "failed"
		m.LastCode = failureCode(res)
		m.LastMessage = failureMessage(res, upErr)
		retryAt := now.Add(retryBackoff(m.Attempts))
		m.NextRetryAt = &retryAt
		if err := db.Save(m).Error; err != nil {
			return edoc.Seal{}, err
		}
		if s.strict {
			return edoc.Seal{}, response.New(http.StatusBadGateway, "error.regreport.upload_failed").Wrap(upErr)
		}
		return edoc.Seal{}, nil
	}

	var seal edoc.Seal
	if err := db.Transaction(func(tx *gorm.DB) error {
		sc, e := edoc.Append(ctx, tx, "regreport", m.ID.String(), payload, nil)
		if e != nil {
			return e
		}
		seal = sc
		m.Status = "sent"
		m.SentAt = &now
		m.LastCode = res.Code
		m.LastMessage = truncateMessage(res.Message)
		m.NextRetryAt = nil
		return tx.Save(m).Error
	}); err != nil {
		return edoc.Seal{}, err
	}
	return seal, nil
}

// Send 生成报文并上报：成功推进 sent 并返回 seal；失败置 failed（供重试队列）但不落 seal。
// 严格模式（WithStrictSend(true)）下失败会额外返回 502 业务错误。
// 幂等：已 sent 的记录直接返回，不重复上报。
func (s *Service) Send(ctx context.Context, id idgen.ID) (*View, edoc.Seal, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, edoc.Seal{}, err
	}
	if m.Status == "sent" {
		v := toView(m)
		return &v, edoc.Seal{}, nil
	}
	seal, err := s.deliver(ctx, m)
	if err != nil {
		return nil, edoc.Seal{}, err
	}
	v := toView(m)
	return &v, seal, nil
}

// 重试退避与消息长度上限。
const (
	// retryBaseDelay 首次失败后的重试间隔；每次失败按 2 倍递增，封顶 retryMaxDelay。
	retryBaseDelay = time.Minute
	retryMaxDelay  = 30 * time.Minute
	// messageLimit 与迁移 last_message VARCHAR(255) 对齐。
	messageLimit = 255
)

// retryBackoff 返回第 attempts 次失败后的重试间隔（指数退避，封顶）。
func retryBackoff(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	if attempts > 16 {
		attempts = 16
	}
	d := retryBaseDelay << (attempts - 1)
	if d <= 0 || d > retryMaxDelay {
		return retryMaxDelay
	}
	return d
}

// failureCode 取失败的反馈码；无反馈码时用 -1 表示传输层失败（与成功的 0 区分）。
func failureCode(res Result) int {
	if res.Code != 0 {
		return res.Code
	}
	return -1
}

// failureMessage 取失败的反馈说明；平台未给说明时退回传输错误文本。
func failureMessage(res Result, err error) string {
	if m := strings.TrimSpace(res.Message); m != "" {
		return truncateMessage(m)
	}
	return truncateMessage(err.Error())
}

// truncateMessage 把消息截到迁移列长（按 rune 截断，避免截断多字节字符）。
func truncateMessage(s string) string {
	if len(s) <= messageLimit {
		return s
	}
	r := []rune(s)
	if len(r) <= messageLimit {
		return s
	}
	return string(r[:messageLimit])
}

// Send POST /regreports/:id/send：生成报文并上报（附防篡改摘要）。
func (h *Handler) Send(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	v, seal, err := h.svc.Send(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"report": v, "seal": seal})
}
