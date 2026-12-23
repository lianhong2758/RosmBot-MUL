// Package tool 提供跨适配器使用的基础工具。
package tool

import (
	"os"
	"strconv"
	"strings"
)

// PathExists 在路径可访问且存在时返回 true。权限错误不代表路径不存在。
func PathExists(path string) bool { _, err := os.Stat(path); return err == nil }

// Int64OrZero 解析十进制整数，格式错误和溢出均返回 0。
func Int64OrZero(s string) int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// PackUint32 将两个无符号数按低位、高位顺序组合。
func PackUint32(low, high uint32) uint64 { return uint64(high)<<32 | uint64(low) }

func UnpackUint32(value uint64) (low, high uint32) { return uint32(value), uint32(value >> 32) }

var urlReplacer = strings.NewReplacer("https://", "🔗🔒:", "http://", "🔗📄:", ".", "…")

// MaskURLs 沿用 QQ 消息显示规则，替换协议前缀及正文中的所有英文句点。
func MaskURLs(text string) string { return urlReplacer.Replace(text) }
