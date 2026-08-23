package model

import "encoding/json"

// MarshalStringSlice 将字符串切片序列化为 JSON 文本（存储用）。
// 空切片序列化为 "[]"。
func MarshalStringSlice(s []string) string {
	if s == nil {
		s = []string{}
	}
	b, err := json.Marshal(s)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// UnmarshalStringSlice 将 JSON 文本反序列化为字符串切片。
// 输入为空或非法时返回空切片，不返回错误（存储层宽容处理）。
func UnmarshalStringSlice(s string) []string {
	if s == "" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return []string{}
	}
	if out == nil {
		return []string{}
	}
	return out
}
