package tool

import (
	"encoding/binary"
	"hash/crc64"
	"math/rand"
	"time"
)

var dailyTable = crc64.MakeTable(crc64.ISO)

// DailyIntN 同一用户在本地日期相同且上限相同时得到相同的结果。n 非正时返回 0。
func DailyIntN(userID int64, n int) int { return dailyIntN(time.Now(), userID, n) }

func dailyIntN(day time.Time, userID int64, n int) int {
	if n <= 1 {
		return 0
	}
	// 保持原有小端平台的日期和用户 ID 字节布局。
	var data [16]byte
	input := day.AppendFormat(data[:0], "20060102")
	input = binary.LittleEndian.AppendUint64(input, uint64(userID))
	seed := crc64.Checksum(input, dailyTable)
	return rand.New(rand.NewSource(int64(seed))).Intn(n)
}
