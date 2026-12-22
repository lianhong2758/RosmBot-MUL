package tool

import (
	"encoding/base64"
	"strings"
)

const roomIDWidth = 40
const legacyRoomSize = roomIDWidth * 2

// EncodeRoomKey 保留插件开关、预设和定时任务使用的定长键。长度按字节计算。
func EncodeRoomKey(groupID, guildID string) string {
	if fitsRoomField(groupID) && fitsRoomField(guildID) {
		var buf [legacyRoomSize]byte
		for i := range buf {
			buf[i] = ' '
		}
		copy(buf[:roomIDWidth], groupID)
		copy(buf[roomIDWidth:], guildID)
		return string(buf[:])
	}
	// 两段带填充的 Base64 长度都是 4 的倍数，加入两个分隔符后不会等于 80。
	return "~" + base64.URLEncoding.EncodeToString([]byte(groupID)) + "." + base64.URLEncoding.EncodeToString([]byte(guildID))
}

func fitsRoomField(id string) bool { return len(id) <= roomIDWidth && !strings.HasSuffix(id, " ") }

// DecodeRoomKey 解码房间键。无效输入返回两个空字符串。
func DecodeRoomKey(key string) (groupID, guildID string) {
	if len(key) == legacyRoomSize {
		return strings.TrimRight(key[:roomIDWidth], " "), strings.TrimRight(key[roomIDWidth:], " ")
	}
	raw, ok := strings.CutPrefix(key, "~")
	if !ok {
		return "", ""
	}
	a, b, ok := strings.Cut(raw, ".")
	if !ok {
		return "", ""
	}
	group, err := base64.URLEncoding.Strict().DecodeString(a)
	if err != nil {
		return "", ""
	}
	guild, err := base64.URLEncoding.Strict().DecodeString(b)
	if err != nil {
		return "", ""
	}
	return string(group), string(guild)
}

// JoinPlatformRoomKey 为已编码的房间键添加平台前缀。
func JoinPlatformRoomKey(platform, key string) string { return platform + key }

func SplitPlatformRoomKey(value string) (platform, key string) {
	if i := strings.LastIndexByte(value, '~'); i >= 0 && len(value)-i != legacyRoomSize {
		group, guild := DecodeRoomKey(value[i:])
		if (!fitsRoomField(group) || !fitsRoomField(guild)) && EncodeRoomKey(group, guild) == value[i:] {
			return value[:i], value[i:]
		}
	}
	if len(value) < legacyRoomSize {
		return "", ""
	}
	i := len(value) - legacyRoomSize
	return value[:i], value[i:]
}
