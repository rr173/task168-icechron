package service

import (
	"time"
)

// nowNano 返回当前纳秒时间戳（可被测试注入）。
var nowNano = func() int64 { return time.Now().UnixNano() }
