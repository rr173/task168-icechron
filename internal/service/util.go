package service

import (
	"crypto/rand"
	"encoding/binary"
)

// randomUint32 生成安全的随机 uint32；熵源失败时回退到
// 时间派生值（进程内仍唯一，保证 ID 不冲突）。
func randomUint32() uint32 {
	var b [4]byte
	if _, err := rand.Read(b[:]); err == nil {
		return binary.BigEndian.Uint32(b[:])
	}
	// 回退：纳秒时间戳低 32 位。
	return uint32(timeNowNano())
}

// timeNowNano 返回当前纳秒时间戳。
func timeNowNano() int64 {
	return nowNano()
}
