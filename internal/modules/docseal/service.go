package docseal

import (
	"context"
	"strings"
	"sync"

	"gorm.io/gorm"

	"nextgrain--git/core/response"
	xedoc "nextgrain--git/internal/x/edoc"
)

// Service 是单证存证只读服务：数据源是留痕表 biz_doc_seal（由 internal/x/edoc.Append 写入）。
type Service struct {
	db       *gorm.DB
	sigOnce  sync.Once
	verifier *xedoc.Signer
}

func NewService(db *gorm.DB) *Service { return &Service{db: db} }

// sigVerifier 懒加载验签器：优先公钥环境变量，其次由私钥推导；都没有时返回 nil（状态记「未校验」）。
func (s *Service) sigVerifier() *xedoc.Signer {
	s.sigOnce.Do(func() { s.verifier = xedoc.VerifierFromEnv() })
	return s.verifier
}

// sigLabel 返回签名算法展示名（空值表示未签名）。
func sigLabel(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "":
		return ""
	case xedoc.SignAlgSM2:
		return "SM2"
	default:
		return strings.ToUpper(strings.TrimSpace(name))
	}
}

// sealSigState 判定单个版本的签名状态：签名与规范化消息（模块/单证/版本/算法/摘要/前驱）绑定。
func (s *Service) sealSigState(module, docKey string, r xedoc.SealRow) string {
	if strings.TrimSpace(r.Signature) == "" {
		return SigNone
	}
	if !strings.EqualFold(strings.TrimSpace(r.SigAlg), xedoc.SignAlgSM2) {
		return SigUnverified
	}
	verifier := s.sigVerifier()
	if verifier == nil {
		return SigUnverified
	}
	if verifier.Verify(xedoc.SignMessage(module, docKey, r.Version, r.HashAlg, r.ContentHash, r.PrevHash), r.Signature) {
		return SigValid
	}
	return SigInvalid
}

// overallSigState 汇总链视图：无签名 / 有无效 / 有未校验 / 部分签名 / 全部有效。
func overallSigState(states []string) (string, int) {
	signed, invalid, unverified := 0, false, false
	for _, st := range states {
		if st == SigNone {
			continue
		}
		signed++
		if st == SigInvalid {
			invalid = true
		}
		if st == SigUnverified {
			unverified = true
		}
	}
	switch {
	case signed == 0:
		return SigNone, 0
	case invalid:
		return SigInvalid, signed
	case unverified:
		return SigUnverified, signed
	case signed < len(states):
		return SigPartial, signed
	default:
		return SigValid, signed
	}
}

func badReq(msg string) error { return response.BadRequest("error.bad_request").WithMsg(msg) }

// chain 是一份单证的全部留痕行（按 version 升序）。
type chain struct {
	module string
	docKey string
	rows   []xedoc.SealRow
}

func (s *Service) loadAll(ctx context.Context) ([]xedoc.SealRow, error) {
	var rows []xedoc.SealRow
	err := s.db.WithContext(ctx).Order("module ASC, doc_key ASC, version ASC").Find(&rows).Error
	return rows, err
}

// groupChains 按（module, docKey）分组；输入已按 module/doc_key/version 升序，故组内天然有序。
func groupChains(rows []xedoc.SealRow) []chain {
	var out []chain
	for _, r := range rows {
		if n := len(out); n > 0 && out[n-1].module == r.Module && out[n-1].docKey == r.DocKey {
			out[n-1].rows = append(out[n-1].rows, r)
			continue
		}
		out = append(out, chain{module: r.Module, docKey: r.DocKey, rows: []xedoc.SealRow{r}})
	}
	return out
}

func sealsOf(rows []xedoc.SealRow) []xedoc.Seal {
	out := make([]xedoc.Seal, len(rows))
	for i, r := range rows {
		out[i] = xedoc.Seal{Hash: r.ContentHash, Prev: r.PrevHash, Version: r.Version, Alg: r.HashAlg}
	}
	return out
}

// headAlgorithm 返回链头版本的摘要算法展示名（旧数据 hash_alg 为空时按 SHA-256 处理）。
func headAlgorithm(rows []xedoc.SealRow) string {
	if len(rows) == 0 {
		return ""
	}
	return xedoc.LabelFor(rows[len(rows)-1].HashAlg)
}

// chainAlgorithms 返回一份单证出现过的算法（按版本顺序去重）。
func chainAlgorithms(rows []xedoc.SealRow) []string {
	out := make([]string, 0, 2)
	seen := map[string]bool{}
	for _, r := range rows {
		label := xedoc.LabelFor(r.HashAlg)
		if !seen[label] {
			seen[label] = true
			out = append(out, label)
		}
	}
	return out
}

// List 分页列出单证台账（关键字匹配 module / docKey）。
func (s *Service) List(ctx context.Context, q ListQuery) ([]DocSummary, int64, error) {
	rows, err := s.loadAll(ctx)
	if err != nil {
		return nil, 0, err
	}
	all := make([]DocSummary, 0, len(rows))
	kw := strings.ToLower(strings.TrimSpace(q.Keyword))
	for _, c := range groupChains(rows) {
		if kw != "" && !strings.Contains(strings.ToLower(c.module), kw) && !strings.Contains(strings.ToLower(c.docKey), kw) {
			continue
		}
		last := c.rows[len(c.rows)-1]
		all = append(all, DocSummary{
			Module:    c.module,
			DocKey:    c.docKey,
			Versions:  len(c.rows),
			HeadHash:  last.ContentHash,
			Algorithm: headAlgorithm(c.rows),
			SigAlg:    sigLabel(last.SigAlg),
			SigState:  s.sealSigState(c.module, c.docKey, last),
			ChainOk:   xedoc.Verify(sealsOf(c.rows)),
			UpdatedAt: last.UpdatedAt,
		})
	}
	total := int64(len(all))
	page, size := q.Page, q.PageSize
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 10
	}
	start := (page - 1) * size
	if start >= len(all) {
		return []DocSummary{}, total, nil
	}
	end := start + size
	if end > len(all) {
		end = len(all)
	}
	return all[start:end], total, nil
}

// Chain 返回一份单证的完整留痕链 + 自洽校验。
func (s *Service) Chain(ctx context.Context, module, docKey string) (*ChainView, error) {
	module = strings.TrimSpace(module)
	docKey = strings.TrimSpace(docKey)
	if module == "" || docKey == "" {
		return nil, badReq("module 与 docKey 不能为空")
	}
	var rows []xedoc.SealRow
	if err := s.db.WithContext(ctx).Where("module = ? AND doc_key = ?", module, docKey).Order("version ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, response.NotFound("error.not_found")
	}
	algorithms := chainAlgorithms(rows)
	states := make([]string, 0, len(rows))
	view := &ChainView{Module: module, DocKey: docKey, Algorithm: strings.Join(algorithms, " / "), Algorithms: algorithms, Verified: xedoc.Verify(sealsOf(rows))}
	for _, r := range rows {
		st := s.sealSigState(module, docKey, r)
		states = append(states, st)
		view.Versions = append(view.Versions, VersionView{
			Version:   r.Version,
			Hash:      r.ContentHash,
			Prev:      r.PrevHash,
			Alg:       xedoc.LabelFor(r.HashAlg),
			SigAlg:    sigLabel(r.SigAlg),
			Signature: r.Signature,
			SigState:  st,
			CreatedAt: r.CreatedAt,
		})
	}
	view.SigState, view.SignedCount = overallSigState(states)
	return view, nil
}

// Verify 对「校验器」提交的任意链条做离线自洽校验（只读，不落库、不写审计）。
func (s *Service) Verify(req VerifyRequest) VerifyResult {
	seals := make([]xedoc.Seal, 0, len(req.Seals))
	for _, in := range req.Seals {
		seals = append(seals, xedoc.Seal{Hash: strings.TrimSpace(in.Hash), Prev: strings.TrimSpace(in.Prev), Version: in.Version})
	}
	return VerifyResult{Algorithm: "按每环记录（缺省 SHA-256）", Verified: len(seals) > 0 && xedoc.Verify(seals), Seals: req.Seals}
}

// SpecDoc 返回留痕 / 防篡改口径。
func SpecDoc() Spec {
	return Spec{
		Source:    "电子单证防篡改与留痕（跨模块统一能力 internal/x/edoc）",
		Algorithm: "SHA-256（默认）/ SM3（NEXADMIN_EDOC_HASH_ALG=sm3 时新写入版本使用，逐版本记录）",
		Rule: []string{
			"每份单证按（module, docKey）串接：本版本摘要 = hash(内容)，并记录上一版本摘要 prev。",
			"每个版本记录摘要算法（hash_alg）：切换算法只影响新版本，旧链保留原算法，混合链逐环重算校验。",
			"版本号自 1 起连续；首环 prev 为空。",
			"任一版本内容 / 摘要被改写都会断链（Verify 检出链内改写与首环篡改）。",
			"关键环节双人复核由 edoc.Review 校验（提交人与复核人须为不同账号且已通过）。",
			"开启 NEXADMIN_EDOC_SIGN=sm2 后，新版本用 SM2 私钥对规范化消息（模块 / 单证 / 版本 / 摘要算法 / 摘要 / 前驱）签名，签名与公钥指纹随版本落库。",
			"台账按版本展示签名状态：有效 / 无效 / 未校验（缺少验签公钥）/ 未签名；签名开关只影响新写入版本。",
		},
		Note: "留痕由各业务模块在写操作时经 edoc.Append 落库（药剂 / 质检 / 监管上报等）；本页只读展示与校验，不产生新留痕。签名密钥走 NEXADMIN_EDOC_SM2_KEY(_FILE)（未配置时回退监管上报密钥），验签可用 NEXADMIN_EDOC_SM2_PUB(_FILE)。",
	}
}
