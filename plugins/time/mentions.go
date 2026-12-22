package time

import (
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/lianhong2758/RosmBot-MUL/tool"
)

// 保留原有纯文本任务键。含 At 的任务用独立的键保存目标，避免不同目标覆盖彼此。
const mentionPrefix = "at-v1:"

type mentionKey struct {
	Room    rosm.SessionKey
	Word    string
	Targets []string
}

func commandKey(ctx *rosm.Ctx, word string, ids []string) string {
	if len(ids) == 0 {
		return tool.MergePadString(ctx.GroupID, ctx.GuildID) + word
	}
	data, _ := json.Marshal(mentionKey{ctx.RoomKey(), word, ids})
	return mentionPrefix + base64.RawURLEncoding.EncodeToString(data)
}

func restoreCommand(ctx *rosm.Ctx, m mode) {
	ctx.Text = m.Word
	if encoded, ok := strings.CutPrefix(m.Key, mentionPrefix); ok {
		data, err := base64.RawURLEncoding.DecodeString(encoded)
		var key mentionKey
		if err == nil && json.Unmarshal(data, &key) == nil && key.Word == m.Word && len(key.Targets) == strings.Count(m.Word, rosm.AtPlaceholder) {
			ctx.AtList = key.Targets
			ctx.IsPrivate = key.Room.Private
		}
	}
	ctx.Message = ctx.AtSegments(m.Word)
}
