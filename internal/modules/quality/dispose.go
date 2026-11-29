package quality

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nextgrain--git/core/response"
	"nextgrain--git/internal/x/edoc"
	"nextgrain--git/pkg/idgen"
)

// DispositionDoc 是质检单处置摘要，作为内容落 edoc 防篡改哈希链。
type DispositionDoc struct {
	QualityID   string `json:"qualityId"`
	SampleNo    string `json:"sampleNo"`
	GrainType   string `json:"grainType"`
	Grade       string `json:"grade"`
	Disposition string `json:"disposition"`
}

// disposeDoc 生成本次质检处置的留痕报文（JSON 字节）。
func disposeDoc(m *Quality) ([]byte, error) {
	return json.Marshal(DispositionDoc{
		QualityID:   m.ID.String(),
		SampleNo:    m.SampleNo,
		GrainType:   m.GrainType,
		Grade:       m.Grade,
		Disposition: m.Result,
	})
}

// Dispose 处置一条质检记录：disposition 只接受 qualified|degraded|rejected，
// 写入 Result 并用 edoc.Append 落一条质检单摘要（哈希链），非法取值报 badReq。
func (s *Service) Dispose(ctx context.Context, id idgen.ID, disposition string) (*View, edoc.Seal, error) {
	m, err := s.get(ctx, id)
	if err != nil {
		return nil, edoc.Seal{}, err
	}
	switch disposition {
	case "qualified", "degraded", "rejected":
	default:
		return nil, edoc.Seal{}, badReq("非法的质检处置: " + disposition)
	}
	m.Result = disposition
	payload, err := disposeDoc(m)
	if err != nil {
		return nil, edoc.Seal{}, err
	}
	var seal edoc.Seal
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		sc, e := edoc.Append(ctx, tx, "quality", m.ID.String(), payload, nil)
		if e != nil {
			return e
		}
		seal = sc
		return tx.Save(m).Error
	}); err != nil {
		return nil, edoc.Seal{}, err
	}
	v := toView(m)
	return &v, seal, nil
}

// Dispose POST /qualities/:id/dispose，body {"disposition":"qualified|degraded|rejected"}。
func (h *Handler) Dispose(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var body struct {
		Disposition string `json:"disposition" binding:"required"`
	}
	if !response.BindJSON(c, &body) {
		return
	}
	v, seal, err := h.svc.Dispose(c.Request.Context(), id, strings.TrimSpace(body.Disposition))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"quality": v, "seal": seal})
}
