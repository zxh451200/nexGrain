	const fs = require("fs");
	// handler.go：追加 Validate 处理器
	let p = "internal/modules/regreport/handler.go";
	let s = fs.readFileSync(p, "utf8");
	const anchor = "// Uploaders GET /regreports/uploaders";
	const block = [
		"// Validate POST /regreports/interfaces/:number/validate：按官方接口字段表预检一批待上报记录",
		"// （只读：不落库、不写审计）。请求体 { \"version\": \"2020\"|\"2022\"|\"\", \"data\": [ ... ] }；",
		"// 编号不在内置目录中时 404（error.not_found）。问题清单见 ValidateResult。",
		"func (h *Handler) Validate(c *gin.Context) {",
		"\tvar body struct {",
		"\t\tVersion string   `json:\"version\"`",
		"\t\tData    []Record `json:\"data\"`",
		"\t}",
		"\tif !response.BindJSON(c, &body) {",
		"\t\treturn",
		"\t}",
		"\tres, err := ValidateRecords(c.Param(\"number\"), body.Version, body.Data)",
		"\tif err != nil {",
		"\t\tresponse.Fail(c, response.NotFound(\"error.not_found\"))",
		"\t\treturn",
		"\t}",
		"\tresponse.OK(c, res)",
		"}",
		"",
		""
	].join("\n");
	if (s.indexOf(anchor) < 0) throw new Error("handler anchor");
	s = s.replace(anchor, block + anchor);
	fs.writeFileSync(p, s);

	// module.go：注册路由（静态段先于 /regreports/:id）
	p = "internal/modules/regreport/module.go";
	s = fs.readFileSync(p, "utf8");
	const rAnchor = "\tr.GET(\"/regreports/interfaces/:number/template\", core.Perm(\"regreport:list\"), h.InterfaceTemplate)\n";
	if (s.indexOf(rAnchor) < 0) throw new Error("route anchor");
	s = s.replace(rAnchor, rAnchor + "\tr.POST(\"/regreports/interfaces/:number/validate\", core.Perm(\"regreport:list\"), h.Validate)\n");
	fs.writeFileSync(p, s);
	console.log("handler + route added");
