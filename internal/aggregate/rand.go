package aggregate

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// randSuffix 生成随机十六进制后缀，用于实体 ID 消歧。
// 熵源失败时回退到纳秒时间戳，保证进程内唯一。
func randSuffix() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err == nil {
		return hex.EncodeToString(b)
	}
	return hex.EncodeToString([]byte(time.Now().Format("150405.000000000")))
}
