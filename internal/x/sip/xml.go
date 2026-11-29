package sip

import (
	"encoding/xml"
	"strings"
)

// XML 声明：GB/T 28181 标准示例多以 GB2312 声明，而本包内部一律按 UTF-8 处理字符串
// （Go 原生编码）。**以对接平台实际约定为准**：默认输出 UTF-8 声明；若平台要求 GB2312
// 声明，把 XMLDecl 设为 DeclGB2312 即可（只改声明行，本包不做字符集转码——含中文的
// DeviceName 等字段若非 ASCII，需由调用方按平台要求自行编码）。
const (
	DeclUTF8   = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"
	DeclGB2312 = `<?xml version="1.0" encoding="GB2312"?>` + "\n"
)

// XMLDecl 是编码报文时使用的 XML 声明，默认 UTF-8；可按平台要求调整为 DeclGB2312。
var XMLDecl = DeclUTF8

// Query 是设备 → 平台的查询请求根元素 <Query>（目录 / 状态 / 信息查询共用）。
type Query struct {
	XMLName  xml.Name `xml:"Query"`
	CmdType  string   `xml:"CmdType"`
	SN       int      `xml:"SN"`
	DeviceID string   `xml:"DeviceID,omitempty"`
	// 历史回放查询用：时间窗与记录类型（all / time ...）。其它查询不设置，omitempty 不输出。
	StartTime string `xml:"StartTime,omitempty"`
	EndTime   string `xml:"EndTime,omitempty"`
	Type      string `xml:"Type,omitempty"`
}

// Notify 是设备 → 平台的通知根元素 <Notify>（心跳 / 报警）。
type Notify struct {
	XMLName  xml.Name `xml:"Notify"`
	CmdType  string   `xml:"CmdType"`
	SN       int      `xml:"SN"`
	DeviceID string   `xml:"DeviceID"`
	Status   string   `xml:"Status,omitempty"`
}

// DeviceList 是目录响应里的 <DeviceList>，Num 属性为条目数。
type DeviceList struct {
	Num  int           `xml:"Num,attr,omitempty"`
	Item []CatalogItem `xml:"Item"`
}

// CatalogItem 是目录里的一个设备 / 通道条目。
type CatalogItem struct {
	DeviceID     string `xml:"DeviceID"`
	Name         string `xml:"Name"`
	Manufacturer string `xml:"Manufacturer,omitempty"`
	Model        string `xml:"Model,omitempty"`
	Owner        string `xml:"Owner,omitempty"`
	Status       string `xml:"Status,omitempty"` // ON / OFF
}

// RecordList 是历史回放记录响应里的 <RecordList>，Num 属性为条目数。
type RecordList struct {
	Num  int          `xml:"Num,attr,omitempty"`
	Item []RecordItem `xml:"Item"`
}

// RecordItem 是历史回放里的一个记录条目。字段按 GB/T 28181 常见名解析，缺失时为空串。
type RecordItem struct {
	DeviceID   string `xml:"DeviceID"` // 通道编号
	Name       string `xml:"Name,omitempty"`
	FilePath   string `xml:"FilePath,omitempty"` // 文件路径 / 回放地址
	Address    string `xml:"Address,omitempty"`
	StartTime  string `xml:"StartTime,omitempty"`
	EndTime    string `xml:"EndTime,omitempty"`
	Secrecy    string `xml:"Secrecy,omitempty"`
	Type       string `xml:"Type,omitempty"` // time / alarm / manual ...
	RecorderID string `xml:"RecorderID,omitempty"`
	FileSize   string `xml:"FileSize,omitempty"`
}

// Response 是平台 → 设备 的响应根元素 <Response>（目录 / 状态 / 信息等共用）。
type Response struct {
	XMLName    xml.Name    `xml:"Response"`
	CmdType    string      `xml:"CmdType"`
	SN         int         `xml:"SN"`
	DeviceID   string      `xml:"DeviceID,omitempty"`
	SumNum     int         `xml:"SumNum,omitempty"`
	DeviceList *DeviceList `xml:"DeviceList,omitempty"`
	RecordList *RecordList `xml:"RecordList,omitempty"`
	// DeviceStatus 字段
	Result string `xml:"Result,omitempty"`
	Online string `xml:"Online,omitempty"`
	// DeviceInfo 字段
	DeviceName   string `xml:"DeviceName,omitempty"`
	Manufacturer string `xml:"Manufacturer,omitempty"`
	Model        string `xml:"Model,omitempty"`
	Firmware     string `xml:"Firmware,omitempty"`
}

// statusText 归一化设备状态：优先 Online（ONLINE/OFFLINE），否则 Result。
func (r *Response) statusText() string {
	if s := strings.TrimSpace(r.Online); s != "" {
		return s
	}
	return strings.TrimSpace(r.Result)
}

// EncodeKeepalive 编码心跳报文（Notify + CmdType=Keepalive）。
func EncodeKeepalive(deviceID string, sn int) []byte {
	return marshalXML(Notify{CmdType: "Keepalive", SN: sn, DeviceID: deviceID, Status: "OK"})
}

// EncodeCatalogQuery 编码设备目录查询（Query + CmdType=Catalog）。
func EncodeCatalogQuery(deviceID string, sn int) []byte {
	return marshalXML(Query{CmdType: "Catalog", SN: sn, DeviceID: deviceID})
}

// EncodeDeviceStatusQuery 编码设备状态查询（Query + CmdType=DeviceStatus）。
func EncodeDeviceStatusQuery(deviceID string, sn int) []byte {
	return marshalXML(Query{CmdType: "DeviceStatus", SN: sn, DeviceID: deviceID})
}

// EncodeDeviceInfoQuery 编码设备信息查询（Query + CmdType=DeviceInfo）。
func EncodeDeviceInfoQuery(deviceID string, sn int) []byte {
	return marshalXML(Query{CmdType: "DeviceInfo", SN: sn, DeviceID: deviceID})
}

// EncodeRecordInfoQuery 编码历史回放记录查询（Query + CmdType=RecordInfo），
// 查询体含 StartTime / EndTime / Type（典型为 "all" / "time"）。时间用 GB/T 28181 常见格式
// （2006-01-02T15:04:05），本包不做时区 / 格式转换，由调用方按平台约定给出。
func EncodeRecordInfoQuery(deviceID string, sn int, startTime, endTime, typ string) []byte {
	return marshalXML(Query{
		CmdType:   "RecordInfo",
		SN:        sn,
		DeviceID:  deviceID,
		StartTime: startTime,
		EndTime:   endTime,
		Type:      typ,
	})
}

// DecodeRecordInfo 解析平台回的 <Response>：顶层 SumNum + <RecordList>/<Item>。
// 顶层 SumNum 缺失（0）时退回 RecordList 的 Num 属性；缺失字段留空。
func DecodeRecordInfo(body []byte) (*RecordInfoResult, error) {
	r, err := DecodeResponse(body)
	if err != nil {
		return nil, err
	}
	res := &RecordInfoResult{SumNum: r.SumNum}
	if r.RecordList != nil {
		res.Items = r.RecordList.Item
		if res.SumNum == 0 {
			res.SumNum = r.RecordList.Num
		}
	}
	return res, nil
}

// marshalXML 编码结构体并在前面加上可配置的 XML 声明。
func marshalXML(v any) []byte {
	b, err := xml.Marshal(v)
	if err != nil {
		return nil
	}
	return append([]byte(XMLDecl), b...)
}

// DecodeResponse 解析 <Response> 根元素的响应体；自动去掉 XML 声明与首尾空白。
func DecodeResponse(body []byte) (*Response, error) {
	var r Response
	if err := xml.Unmarshal(stripDecl(body), &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// stripDecl 去掉 XML 声明与首尾空白。
func stripDecl(b []byte) []byte {
	s := strings.TrimSpace(string(b))
	if strings.HasPrefix(s, "<?xml") {
		if i := strings.Index(s, "?>"); i >= 0 {
			s = strings.TrimSpace(s[i+2:])
		}
	}
	return []byte(s)
}
