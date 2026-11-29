package patrol

// 内置巡仓检查项模板：覆盖外观、密闭、粮面、测温、虫害、防潮、消防、标识等常规巡检点。
// 纯函数，不落库；每次返回全新的切片，调用方修改不会互相影响。
var builtinTemplates = []Template{
	{Point: "仓房外观", Items: []string{"仓顶无破损、无漏雨", "墙体无裂缝、无渗水", "散水坡与排水沟完好畅通"}},
	{Point: "门窗密闭", Items: []string{"门窗关闭严密、密封条完好", "防鼠板、挡鼠板完好", "通风口密闭良好"}},
	{Point: "粮面", Items: []string{"粮面平整无结露", "无结顶、无发热点", "无霉变、无异味"}},
	{Point: "测温点", Items: []string{"测温电缆完好、读数正常", "各层测温点无离线", "粮温在安全范围内"}},
	{Point: "虫害", Items: []string{"无活虫、无虫孽生", "仓内无鼠迹、无鸟粪", "诱虫灯、诱捕器正常"}},
	{Point: "防潮", Items: []string{"仓内地坪干燥无积水", "防潮层完好", "挡水墙、防潮门完好"}},
	{Point: "消防", Items: []string{"灭火器在有效期内、压力正常", "消防通道畅通", "电气线路无老化、无裸露"}},
	{Point: "标识", Items: []string{"仓房标识、货位卡信息正确", "安全警示标识齐全清晰", "出入库记录完整"}},
}

// templates 返回内置巡仓检查项模板的副本。
func templates() []Template {
	out := make([]Template, len(builtinTemplates))
	for i, t := range builtinTemplates {
		items := make([]string, len(t.Items))
		copy(items, t.Items)
		out[i] = Template{Point: t.Point, Items: items}
	}
	return out
}
