package sip

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Config 是信令客户端配置。PlatformIP/PlatformPort 为对接平台的 SIP 地址；
// PlatformID 为平台 SIP 域（国标 20 位编码）；DeviceID 为本设备/网关的国标编码。
type Config struct {
	PlatformID     string
	PlatformIP     string
	PlatformPort   int
	DeviceID       string
	DeviceUser     string
	DevicePassword string
	LocalPort      int
	Expires        time.Duration
	Timeout        time.Duration
}

// normalized 填默认值：端口 5060、注册有效期 1 小时、读写超时 5s。
func (c Config) normalized() Config {
	if c.PlatformPort == 0 {
		c.PlatformPort = defaultPort
	}
	if c.Expires <= 0 {
		c.Expires = defaultExpires
	}
	if c.Timeout <= 0 {
		c.Timeout = defaultTimeout
	}
	return c
}

// Client 是 GB/T 28181 信令客户端。零值不可用，请用 New 装配；Close 释放底层连接。
type Client struct {
	cfg   Config
	conn  net.Conn
	owned bool // conn 是否由本客户端建立（注入的 conn 不由本客户端关闭）
	sn    atomic.Uint32
	mu    sync.Mutex
}

// New 装配客户端（配置缺省项在此补齐）。
func New(cfg Config) *Client { return &Client{cfg: cfg.normalized()} }

// WithConn 注入一条已建立的连接（测试用）；传 nil 时恢复为默认 UDP dialer。
// 注入的连接由调用方负责关闭，Client.Close 不会关闭它。
func (c *Client) WithConn(conn net.Conn) *Client {
	c.conn, c.owned = conn, false
	return c
}

// Close 关闭本客户端建立的连接（注入的连接不关）。
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil && c.owned {
		err := c.conn.Close()
		c.conn = nil
		return err
	}
	return nil
}

// dialLocked 在持锁前提下建立 UDP 连接；已注入连接时直接返回。
func (c *Client) dialLocked() error {
	if c.conn != nil {
		return nil
	}
	conn, err := dialUDP(c.cfg.PlatformIP, c.cfg.PlatformPort, c.cfg.LocalPort)
	if err != nil {
		return err
	}
	c.conn, c.owned = conn, true
	return nil
}

// localAddr 返回本地 IP / 端口（用于 Via 与 Contact）。
func (c *Client) localAddr() (string, int) {
	if c.conn != nil {
		if a, ok := c.conn.LocalAddr().(*net.UDPAddr); ok {
			ip := a.IP.String()
			if ip == "" || ip == "<nil>" || ip == "0.0.0.0" || ip == "::" {
				ip = "127.0.0.1"
			}
			return ip, a.Port
		}
	}
	return "127.0.0.1", c.cfg.LocalPort
}

// platformURI 返回面向平台的 Request-URI（平台编码同时用作 SIP 域）。
func (c *Client) platformURI() string {
	return "sip:" + c.cfg.PlatformID + "@" + c.cfg.PlatformID
}

// via 生成 Via 头值（含 rport 与唯一 branch）。
func (c *Client) via() string {
	ip, port := c.localAddr()
	return fmt.Sprintf("SIP/2.0/UDP %s:%d;rport;branch=%s", ip, port, newBranch())
}

// contact 生成本设备 Contact 头值。
func (c *Client) contact() string {
	ip, port := c.localAddr()
	return fmt.Sprintf("<sip:%s@%s:%d>", c.cfg.DeviceID, ip, port)
}

// fromHeader 生成 From 头值（设备身份 + tag）。
func (c *Client) fromHeader() string {
	return fmt.Sprintf("<sip:%s@%s>;tag=%s", c.cfg.DeviceID, c.cfg.PlatformID, newTag())
}

// toDevice 生成面向设备的 To 头值。
func (c *Client) toDevice() string {
	return fmt.Sprintf("<sip:%s@%s>", c.cfg.DeviceID, c.cfg.PlatformID)
}

// toPlatform 生成面向平台的 To 头值。
func (c *Client) toPlatform() string {
	return fmt.Sprintf("<sip:%s@%s>", c.cfg.PlatformID, c.cfg.PlatformID)
}

// buildRegister 构造 REGISTER 请求；auth 非空时附加 Authorization 头。
func (c *Client) buildRegister(cseq uint32, callID, auth string) *Request {
	headers := []Header{
		{Name: "Via", Value: c.via()},
		{Name: "From", Value: c.fromHeader()},
		{Name: "To", Value: c.toDevice()},
		{Name: "Call-ID", Value: callID},
		{Name: "CSeq", Value: fmt.Sprintf("%d REGISTER", cseq)},
		{Name: "Contact", Value: c.contact()},
		{Name: "Max-Forwards", Value: maxForwards},
		{Name: "User-Agent", Value: userAgent},
		{Name: "Expires", Value: strconv.Itoa(int(c.cfg.Expires.Seconds()))},
	}
	if auth != "" {
		headers = append(headers, Header{Name: "Authorization", Value: auth})
	}
	headers = append(headers, Header{Name: "Content-Length", Value: "0"})
	return &Request{Method: "REGISTER", URI: c.platformURI(), Headers: headers}
}

// buildMessage 构造携带 XML 体的 MESSAGE 请求。
func (c *Client) buildMessage(cseq uint32, callID string, body []byte) *Request {
	return &Request{
		Method: "MESSAGE",
		URI:    c.platformURI(),
		Headers: []Header{
			{Name: "Via", Value: c.via()},
			{Name: "From", Value: c.fromHeader()},
			{Name: "To", Value: c.toPlatform()},
			{Name: "Call-ID", Value: callID},
			{Name: "CSeq", Value: fmt.Sprintf("%d MESSAGE", cseq)},
			{Name: "Contact", Value: c.contact()},
			{Name: "Max-Forwards", Value: maxForwards},
			{Name: "User-Agent", Value: userAgent},
			{Name: "Content-Type", Value: ContentTypeXML},
			{Name: "Content-Length", Value: strconv.Itoa(len(body))},
		},
		Body: body,
	}
}

// writeLocked 在持锁前提下发送一条请求，并把读超时设为 deadline（与读写共用同一窗口）。
func (c *Client) writeLocked(r *Request, deadline time.Time) error {
	_ = c.conn.SetReadDeadline(deadline)
	if _, err := c.conn.Write(r.Bytes()); err != nil {
		return fmt.Errorf("sip: 发送失败: %w", err)
	}
	return nil
}

// readResponseLocked 读取下一条属于 (callID,cseq) 的响应：忽略解析失败与非响应报文；
// 超时 / ctx 结束归一为 ErrTimeout。分片聚合时可重复调用，共用同一 deadline。
func (c *Client) readResponseLocked(ctx context.Context, callID string, cseq uint32, deadline time.Time) (*Message, error) {
	buf := make([]byte, 64*1024)
	for {
		_ = c.conn.SetReadDeadline(deadline)
		n, err := c.conn.Read(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				return nil, ErrTimeout
			}
			if ctx.Err() != nil {
				return nil, ErrTimeout
			}
			return nil, err
		}
		msg, perr := ParseMessage(buf[:n])
		if perr != nil || msg.IsRequest {
			continue
		}
		if matches(msg, callID, cseq) {
			return msg, nil
		}
	}
}

// exchangeLocked 在持锁前提下发送请求并读取匹配的响应（Call-ID 与 CSeq 一致）。
func (c *Client) exchangeLocked(ctx context.Context, r *Request, callID string, cseq uint32) (*Message, error) {
	deadline := deadlineFrom(ctx, c.cfg.Timeout)
	if err := c.writeLocked(r, deadline); err != nil {
		return nil, err
	}
	return c.readResponseLocked(ctx, callID, cseq, deadline)
}

// Register 向平台注册：先发一次无认证的 REGISTER，若返回 401/407 则按 Digest 挑战重发一次。
func (c *Client) Register(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.dialLocked(); err != nil {
		return err
	}
	callID := newCallID()
	cseq := c.sn.Add(1)
	resp, err := c.exchangeLocked(ctx, c.buildRegister(cseq, callID, ""), callID, cseq)
	if err != nil {
		return err
	}
	switch resp.StatusCode {
	case 200:
		return nil
	case 401, 407:
		chal, cerr := ParseChallenge(resp.Get("WWW-Authenticate"))
		if cerr != nil {
			chal, cerr = ParseChallenge(resp.Get("Proxy-Authenticate"))
		}
		if cerr != nil {
			return ErrUnauthorized
		}
		cseq = c.sn.Add(1)
		auth := chal.Authorization(c.cfg.DeviceUser, c.cfg.DevicePassword, "REGISTER", c.platformURI())
		resp, err = c.exchangeLocked(ctx, c.buildRegister(cseq, callID, auth), callID, cseq)
		if err != nil {
			return err
		}
		switch resp.StatusCode {
		case 200:
			return nil
		case 401, 407:
			return ErrUnauthorized
		default:
			return fmt.Errorf("%w: REGISTER 返回 %d", ErrPlatform, resp.StatusCode)
		}
	default:
		return fmt.Errorf("%w: REGISTER 返回 %d", ErrPlatform, resp.StatusCode)
	}
}

// sendMessageLocked 发送一条 MESSAGE（cseq 同时用于 CSeq 头与报文 SN）并返回响应。
func (c *Client) sendMessageLocked(ctx context.Context, cseq uint32, body []byte) (*Message, error) {
	callID := newCallID()
	resp, err := c.exchangeLocked(ctx, c.buildMessage(cseq, callID, body), callID, cseq)
	if err != nil {
		return nil, err
	}
	if err := messageStatus(resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// messageStatus 归一 MESSAGE 响应状态：200 成功；401/407 → ErrUnauthorized；其余 → ErrPlatform。
func messageStatus(resp *Message) error {
	switch resp.StatusCode {
	case 200:
		return nil
	case 401, 407:
		return ErrUnauthorized
	default:
		return fmt.Errorf("%w: MESSAGE 返回 %d", ErrPlatform, resp.StatusCode)
	}
}

// Keepalive 发送一次心跳（MESSAGE + CmdType=Keepalive），返回 200 且 SN 一致视为成功。
func (c *Client) Keepalive(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.dialLocked(); err != nil {
		return err
	}
	cseq := c.sn.Add(1)
	resp, err := c.sendMessageLocked(ctx, cseq, EncodeKeepalive(c.cfg.DeviceID, int(cseq)))
	if err != nil {
		return err
	}
	return checkSN(resp.Body, int(cseq))
}

// Catalog 查询设备目录（MESSAGE + CmdType=Catalog）。平台可分多次回分片（每片带自己的
// SumNum 与部分 Item），本方法持续接收直到累计 Item 数达到 SumNum 或超时；单响应
// （一次就够）时与之前行为一致。超时归一为 ErrTimeout，SN 不匹配归一为 ErrPlatform。
func (c *Client) Catalog(ctx context.Context) (*CatalogResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.dialLocked(); err != nil {
		return nil, err
	}
	cseq := c.sn.Add(1)
	callID := newCallID()
	deadline := deadlineFrom(ctx, c.cfg.Timeout)
	body := EncodeCatalogQuery(c.cfg.DeviceID, int(cseq))
	if err := c.writeLocked(c.buildMessage(cseq, callID, body), deadline); err != nil {
		return nil, err
	}
	return c.collectCatalogLocked(ctx, callID, cseq, deadline)
}

// collectCatalogLocked 聚合目录分片：读匹配响应、累计 Item，收全（complete）即返回；
// 读超时归一为 ErrTimeout。任一响应状态非 200 / SN 不匹配 / 解析失败都立即报错。
func (c *Client) collectCatalogLocked(ctx context.Context, callID string, cseq uint32, deadline time.Time) (*CatalogResult, error) {
	res := &CatalogResult{}
	for {
		resp, err := c.readResponseLocked(ctx, callID, cseq, deadline)
		if err != nil {
			return nil, err
		}
		if err := messageStatus(resp); err != nil {
			return nil, err
		}
		if err := checkSN(resp.Body, int(cseq)); err != nil {
			return nil, err
		}
		r, err := DecodeResponse(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("%w: 解析目录响应失败: %v", ErrPlatform, err)
		}
		if res.DeviceID == "" {
			res.DeviceID = r.DeviceID
		}
		if r.SumNum > res.SumNum {
			res.SumNum = r.SumNum
		}
		if r.DeviceList != nil {
			res.Items = append(res.Items, r.DeviceList.Item...)
		}
		if res.complete() {
			return res, nil
		}
	}
}

// RecordInfo 查询历史回放记录（MESSAGE + CmdType=RecordInfo）：查询体含 StartTime / EndTime / Type。
// 解析平台回的 <Response> 顶层 SumNum 与 <RecordList>/<Item>；recordType 为空时按 "all" 处理。
func (c *Client) RecordInfo(ctx context.Context, startTime, endTime, recordType string) (*RecordInfoResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.dialLocked(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(recordType) == "" {
		recordType = "all"
	}
	cseq := c.sn.Add(1)
	body := EncodeRecordInfoQuery(c.cfg.DeviceID, int(cseq), startTime, endTime, recordType)
	resp, err := c.sendMessageLocked(ctx, cseq, body)
	if err != nil {
		return nil, err
	}
	if err := checkSN(resp.Body, int(cseq)); err != nil {
		return nil, err
	}
	res, err := DecodeRecordInfo(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%w: 解析回放记录响应失败: %v", ErrPlatform, err)
	}
	return res, nil
}

// DeviceStatus 查询设备状态（MESSAGE + CmdType=DeviceStatus），返回状态串（优先 Online）。
func (c *Client) DeviceStatus(ctx context.Context, deviceID string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.dialLocked(); err != nil {
		return "", err
	}
	cseq := c.sn.Add(1)
	resp, err := c.sendMessageLocked(ctx, cseq, EncodeDeviceStatusQuery(deviceID, int(cseq)))
	if err != nil {
		return "", err
	}
	if err := checkSN(resp.Body, int(cseq)); err != nil {
		return "", err
	}
	r, err := DecodeResponse(resp.Body)
	if err != nil {
		return "", fmt.Errorf("%w: 解析状态响应失败: %v", ErrPlatform, err)
	}
	return r.statusText(), nil
}

// checkSN 校验响应体的 SN 与请求一致（体为空放行，兼容不回体的平台）。
func checkSN(body []byte, want int) error {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	r, err := DecodeResponse(body)
	if err != nil {
		return nil // 平台回了非标准体：以状态码为准，不因解析失败报错。
	}
	if r.SN != 0 && r.SN != want {
		return fmt.Errorf("%w: SN 不匹配（期望 %d 得到 %d）", ErrPlatform, want, r.SN)
	}
	return nil
}

// CatalogResult 是设备目录查询的结果。
type CatalogResult struct {
	DeviceID string
	SumNum   int
	Items    []CatalogItem
}

// RecordInfoResult 是历史回放记录查询的结果。
type RecordInfoResult struct {
	SumNum int
	Items  []RecordItem
}

// complete 判断目录是否已收全：未上报 SumNum（<=0）时单次响应即视为完整，
// 否则累计 Item 数达到 SumNum 即完整。
func (r *CatalogResult) complete() bool {
	if r.SumNum <= 0 {
		return true
	}
	return len(r.Items) >= r.SumNum
}

// Total 返回通道总数：优先用平台上报的 SumNum，缺失时退回条目数。
func (r *CatalogResult) Total() int {
	if r.SumNum > 0 {
		return r.SumNum
	}
	return len(r.Items)
}

// Online 返回在线通道数（Status == "ON"，大小写不敏感）。
func (r *CatalogResult) Online() int {
	n := 0
	for _, it := range r.Items {
		if strings.EqualFold(strings.TrimSpace(it.Status), "ON") {
			n++
		}
	}
	return n
}
