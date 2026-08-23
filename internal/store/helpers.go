package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
)

// sqlErrNoRows 是 sql.ErrNoRows 的本地别名。
var sqlErrNoRows = sql.ErrNoRows

// isUniqueViolation 判断 SQLite 错误是否为唯一约束冲突。
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed")
}

// isFKViolation 判断是否为外键约束冲突。
func isFKViolation(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "FOREIGN KEY constraint failed")
}

// wrapErrNoRows 把 sql.ErrNoRows 包装为领域错误。
func wrapErrNoRows(err error, notFound error) error {
	if errors.Is(err, sqlErrNoRows) {
		return notFound
	}
	return err
}

// hasher 是内部使用的轻量哈希器（基于 sha256）。
type hasher struct {
	acc []byte
}

// newHasher 构造空哈希器。
func newHasher() *hasher { return &hasher{} }

// Write 追加内容。
func (h *hasher) Write(p []byte) (int, error) {
	h.acc = append(h.acc, p...)
	return len(p), nil
}

// Hex 对累积输入计算 sha256 十六进制摘要。
func (h *hasher) Hex() string {
	sum := sha256.Sum256(h.acc)
	return hex.EncodeToString(sum[:])
}
