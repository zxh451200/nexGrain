package driver

// Modbus CRC16：多项式 0xA001（0x8005 反射），初值 0xFFFF，输入/输出反射，无异或输出。
// 校验值：CRC16([]byte("123456789")) == 0x4B37（CRC-16/MODBUS 标准 check value）。
// 线序：低字节先发（见 appendCRC）。该 CRC 用于 Modbus/RTU 帧。
func CRC16(data []byte) uint16 {
	var crc uint16 = 0xFFFF
	for _, b := range data {
		crc ^= uint16(b)
		for i := 0; i < 8; i++ {
			if crc&1 != 0 {
				crc = (crc >> 1) ^ 0xA001
			} else {
				crc >>= 1
			}
		}
	}
	return crc
}

// appendCRC 在 data 末尾追加 Modbus CRC16（低字节先发），返回新切片，不修改入参。
func appendCRC(data []byte) []byte {
	crc := CRC16(data)
	out := make([]byte, 0, len(data)+2)
	out = append(out, data...)
	out = append(out, byte(crc&0xFF), byte(crc>>8))
	return out
}

// checkCRC 校验整帧（含末尾两字节 CRC，低字节先发）是否正确。
func checkCRC(frame []byte) bool {
	if len(frame) < 3 {
		return false
	}
	body := frame[:len(frame)-2]
	want := uint16(frame[len(frame)-2]) | uint16(frame[len(frame)-1])<<8
	return CRC16(body) == want
}
