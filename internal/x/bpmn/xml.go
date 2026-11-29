package bpmn

import (
	"encoding/xml"
	"fmt"
	"strings"
)

// ExportXML 把定义序列化为 BPMN 2.0 XML（本引擎可表达的子集），便于与 bpmn-js /
// Camunda Modeler 等标准建模工具互换。只导出 start/end/userTask/exclusiveGateway 与顺序流。
func ExportXML(def Definition) (string, error) {
	if errs := Validate(def); len(errs) > 0 {
		return "", fmt.Errorf("流程定义非法: %s", strings.Join(errs, "；"))
	}
	var b strings.Builder
	b.WriteString(xml.Header)
	b.WriteString(`<bpmn:definitions xmlns:bpmn="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" id="Definitions_nexgrain" targetNamespace="http://nexgrain.local/bpmn">`)
	b.WriteString("\n")
	fmt.Fprintf(&b, "  <bpmn:process id=\"%s\" name=\"%s\" isExecutable=\"true\">\n", xmlAttr(def.Key), xmlAttr(def.Name))
	for _, n := range def.Nodes {
		id, name := xmlAttr(n.Key), xmlAttr(n.Name)
		switch n.Kind {
		case KindStart:
			fmt.Fprintf(&b, "    <bpmn:startEvent id=\"%s\" name=\"%s\"/>\n", id, name)
		case KindEnd:
			fmt.Fprintf(&b, "    <bpmn:endEvent id=\"%s\" name=\"%s\"/>\n", id, name)
		case KindApproval:
			fmt.Fprintf(&b, "    <bpmn:userTask id=\"%s\" name=\"%s\"/>\n", id, name)
		case KindExclusive:
			fmt.Fprintf(&b, "    <bpmn:exclusiveGateway id=\"%s\" name=\"%s\"/>\n", id, name)
		}
	}
	for i, e := range def.Edges {
		fid, from, to := fmt.Sprintf("flow_%d_%s_%s", i, e.From, e.To), xmlAttr(e.From), xmlAttr(e.To)
		if strings.TrimSpace(e.When) == "" {
			fmt.Fprintf(&b, "    <bpmn:sequenceFlow id=\"%s\" sourceRef=\"%s\" targetRef=\"%s\"/>\n", xmlAttr(fid), from, to)
			continue
		}
		fmt.Fprintf(&b, "    <bpmn:sequenceFlow id=\"%s\" sourceRef=\"%s\" targetRef=\"%s\">\n", xmlAttr(fid), from, to)
		fmt.Fprintf(&b, "      <bpmn:conditionExpression xsi:type=\"bpmn:tFormalExpression\">%s</bpmn:conditionExpression>\n", xmlText(e.When))
		b.WriteString("    </bpmn:sequenceFlow>\n")
	}
	b.WriteString("  </bpmn:process>\n")
	b.WriteString("</bpmn:definitions>\n")
	return b.String(), nil
}

// xmlAttr 转义 XML 属性值。
func xmlAttr(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;").Replace(s)
}

// xmlText 转义 XML 文本内容。
func xmlText(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}
