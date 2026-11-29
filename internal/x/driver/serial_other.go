//go:build !linux

package driver

import (
	"fmt"
	"net"
)

// openSerialPort 在非 Linux 平台不提供原生串口：目标平台为麒麟 V10（Linux），
// 其它平台（如开发机上的 Windows/macOS）返回包装了 ErrNotImplemented 的可读错误，绝不 panic。
func openSerialPort(serialConfig) (net.Conn, error) {
	return nil, fmt.Errorf("%w: 原生串口仅支持 Linux（目标平台麒麟 V10）", ErrNotImplemented)
}
