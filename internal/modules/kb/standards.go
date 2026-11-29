package kb

import "context"

// standardSeed 是一条内置标准 / 政策摘录（写入当前租户 kb，按 title 幂等判重）。
type standardSeed struct{ Title, Category, Content, Tags string }

// builtinStandards 返回内置标准摘录。内容均为要点摘录（非全文），并逐条注明来源，
// 供新租户快速具备基础领域知识；此处不编造标准条款原文，细节以标准 / 文件原文为准。
func builtinStandards() []standardSeed {
	return []standardSeed{
		{
			Title:    "GB/T 26882《粮油储藏 粮情测控系统》系列标准（摘录）",
			Category: "国家标准",
			Tags:     "粮情测控,储藏,标准",
			Content:  "来源：GB/T 26882 系列国家标准《粮油储藏 粮情测控系统》。摘录要点：规定粮情测控系统的术语、组成与技术要求，用于粮堆温度、湿度（水分）等粮情参数的自动检测与控制，覆盖系统结构、性能指标与试验方法。本条为要点摘录，具体条款以标准原文为准。",
		},
		{
			Title:    "LS/T 1714《粮油储藏 粮情测控 数字式粮情测控分机》（摘录）",
			Category: "行业标准",
			Tags:     "粮情测控,分机,标准",
			Content:  "来源：LS/T 1714 粮食行业标准。摘录要点：规定数字式粮情测控分机的术语和定义、技术要求、试验方法与检验规则，用于粮情测控系统中数字式分机的选型、检测与验收。本条为要点摘录，具体条款以标准原文为准。",
		},
		{
			Title:    "LS/T 1713（粮食储藏行业标准，摘录）",
			Category: "行业标准",
			Tags:     "粮食储藏,标准",
			Content:  "来源：LS/T 1713 粮食行业标准。摘录要点：属于粮食储藏领域行业标准，与粮情测控 / 储藏作业的技术要求相关。本条仅记录标准主题与适用领域，未逐条转述原文，具体内容以标准原文为准。",
		},
		{
			Title:    "LS/T 1715（粮食储藏行业标准，摘录）",
			Category: "行业标准",
			Tags:     "粮食储藏,标准",
			Content:  "来源：LS/T 1715 粮食行业标准。摘录要点：属于粮食储藏领域行业标准，与粮情测控 / 储藏作业的技术要求相关。本条仅记录标准主题与适用领域，未逐条转述原文，具体内容以标准原文为准。",
		},
		{
			Title:    "国粮仓〔2026〕197 号（政策文件要点摘录）",
			Category: "政策文件",
			Tags:     "粮食仓储,政策,质量安全",
			Content:  "来源：国粮仓〔2026〕197 号文件。要点摘录：围绕粮食仓储管理、质量安全与规范化作业提出的政策要求。本条仅记录文件要点，未转述条款原文，具体以文件原文为准。",
		},
	}
}

// SeedStandards 把内置标准摘录写入当前租户 kb，按 title 幂等判重，返回新增条数。
func (s *Service) SeedStandards(ctx context.Context) (int, error) {
	db := s.db.WithContext(ctx)
	created := 0
	for _, std := range builtinStandards() {
		var n int64
		if err := db.Model(&Kb{}).Where("title = ?", std.Title).Count(&n).Error; err != nil {
			return created, err
		}
		if n > 0 {
			continue
		}
		m := Kb{Title: std.Title, Category: std.Category, Content: std.Content, Tags: std.Tags, Status: "1"}
		if err := db.Create(&m).Error; err != nil {
			return created, err
		}
		if err := s.rebuildChunks(ctx, m.ID, m.Content); err != nil {
			return created, err
		}
		created++
	}
	return created, nil
}
