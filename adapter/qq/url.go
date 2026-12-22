package qq

const (
	host                = "https://api.bot.qq.com"
	urlAccessToken      = "https://api.bot.qq.com/app/getAppAccessToken"
	urlSendPrivate      = "/v2/users/%v/messages"  //私聊
	urlSendGroup        = "/v2/groups/%v/messages" //群聊
	urlSendGuild        = "/channels/%v/messages"  //子频道
	urlSendGuildPrivate = "/dms/%v/messages"       //频道私聊
	urlUPFileGroup      = "/v2/groups/%v/files"    //群富文本
	urlUPFilePrivate    = "/v2/users/%v/files"     //私聊富文本
	urlGetway           = "/gateway"
	urlGetwayWss        = "/gateway/bot"
	urlDMS              = "/users/@me/dms"
	//频道
	urlGuildGetUser       = "/guilds/%v/members/%v"               //获取成员详情
	urlDeleteMessage      = "/channels/%v/messages/%v?hidetip=%v" //撤回消息 DELETE,参数三为隐藏灰条
	urlDmsDeleteMessage   = "/dms/%v/messages/%v?hidetip=%v"      //撤回频道私信信息,参数同上
	urlDeleteUserMessage  = "/v2/users/%s/messages/%s"            //单聊撤回
	urlDeleteGroupMessage = "/v2/groups/%s/messages/%s"           //群聊撤回
)
