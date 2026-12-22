package qq

// 键值对data结构
type KV = struct {
	Key   string   `json:"key"`
	Value []string `json:"values"`
}

// 消息模板,content, embed, ark, image/file_image, markdown 至少需要有一个字段，否则无法下发消息
type Content struct {
	//通用
	Text      string      `json:"content,omitempty"`
	Ark       *ArkS       `json:"ark,omitempty"`               //ark
	Reference *ReferenceS `json:"message_reference,omitempty"` //消息引用
	Image     string      `json:"image,omitempty"`             //图片URL
	MsgID     string      `json:"msg_id,omitempty"`            //前置收到的消息ID，用于发送被动消息
	EventID   string      `json:"event_id,omitempty"`          //前置收到的事件ID，用于发送被动消息
	MarkDown  *MarkDownS  `json:"markdown,omitempty"`          //markDown
	//私聊/群聊
	Types    int        `json:"msg_type,omitempty"` // 0 文本，2 Markdown，6 输入状态，7 媒体，8 图文卡片
	Keyboard *KeyboardS `json:"keyboard,omitempty"` //消息按钮
	//群聊
	Media  *Media `json:"media,omitempty"`   //富文本
	MsgSeq int    `json:"msg_seq,omitempty"` //富文本
	//子频道
	Embed *Embed `json:"embed,omitempty"` //一种特殊的 ark
}

// 消息引用
type ReferenceS struct {
	ID        string `json:"message_id,omitempty"`
	NeedError bool   `json:"ignore_get_message_error,omitempty"`
}

// embed
type Embed = H

// 消息按钮
type KeyboardS = H

// MarkDown Object
type MarkDownS struct {
	VerifyImage bool   `json:"force_verify_image_resource,omitempty"`
	Content     string `json:"content,omitempty"`
	ID          string `json:"custom_template_id,omitempty"` //模板ID
	Params      []KV   `json:"params,omitempty"`
}

// ark
type ArkS struct {
	ID int `json:"template_id"` //模板ID
	KV []H `json:"kv"`
}

type SendState struct {
	MsgID string `json:"id"`
	Time  int64  `json:"timestamp"` //时间戳
}
type Media struct {
	FileInfo string `json:"file_info"`
}
