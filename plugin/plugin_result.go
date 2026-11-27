package plugin

// PluginResult 是插件 → 宿主的指令集：插件零权限、只声明意图，宿主是唯一执行者。
type PluginResult struct {
	Reply   *Reply        // 单条回复（多段混排）
	Actions []GroupAction // 附加动作（群管理等）

	// v2 新增：定时计划声明（创建/取消），由宿主持久化并执行。Proto < ProtoV2 时不得填写。
	Schedules []ScheduleOp
}

// Reply 表示插件希望宿主发送的一条回复。
type Reply struct {
	Quote    bool      // 引用触发消息
	At       string    // "" = 不 @；"sender" = @ 触发者；否则为具体 user_id（多人 @ 请用 at 段）
	Segments []Segment // 至少 1 段
}

// Segment 是回复的一条内容段，多段可混排（文本/图片/表情/@）。
type Segment struct {
	Kind  SegmentKind // text | image | face | at
	Text  string      // Kind==text 时的文本
	Image *ImageRef   // Kind==image 时必填
	Face  int         // Kind==face 时的 QQ 表情 id

	// v2 新增：Kind==at 时被 @ 用户的 QQ（纯数字）。不支持 @全体；私聊中宿主可降级为文本。
	Target string
}

// ImageRef 描述一张图片的来源。
type ImageRef struct {
	Source ImageSource // path | url | base64
	Value  string      // 按 Source 解释：本地路径 / URL / base64 数据
}

// GroupAction 是插件请求的群管理动作（对齐宿主 domain.GroupManager 能力集，见架构 §8.6）。
type GroupAction struct {
	Op       GroupOp // mute | unmute | kick | set_card
	Target   string  // 目标 user_id，非空
	Duration int     // Op==mute 时的禁言时长（秒），>0
	Card     string  // Op==set_card 时的名片
}

// ScheduleOp 是插件请求的一次定时计划操作（v2）。
//
// 计划归属于「插件名 + ID」命名空间；目标会话由宿主绑定为本次请求的 Session
// （插件不能指定其他群，防越权）。到期时宿主以 Trigger=schedule、ScheduleID=ID、
// Session=创建时会话 回调插件 Execute，并把插件返回的 Reply 发往该会话。
// 计划为一次性：触发后宿主删除。时间窗口、数量上限等业务规则由宿主决定。
type ScheduleOp struct {
	Op     ScheduleOpKind // create | cancel
	ID     string         // 插件内唯一；create 同 ID 视为覆盖（upsert）
	FireAt int64          // Op==create 时必填：触发时间（Unix 秒）
}

// SegmentKind 是回复段类型。
type SegmentKind string

const (
	SegmentKindText  SegmentKind = "text"
	SegmentKindImage SegmentKind = "image"
	SegmentKindFace  SegmentKind = "face"
	SegmentKindAt    SegmentKind = "at" // v2
)

// ImageSource 是图片来源类型。
type ImageSource string

const (
	ImageSourcePath   ImageSource = "path"
	ImageSourceURL    ImageSource = "url"
	ImageSourceBase64 ImageSource = "base64"
)

// GroupOp 是群管理动作类型。
type GroupOp string

const (
	GroupOpMute    GroupOp = "mute"
	GroupOpUnmute  GroupOp = "unmute"
	GroupOpKick    GroupOp = "kick"
	GroupOpSetCard GroupOp = "set_card"
)

// ScheduleOpKind 是定时计划操作类型（v2）。
type ScheduleOpKind string

const (
	ScheduleOpCreate ScheduleOpKind = "create"
	ScheduleOpCancel ScheduleOpKind = "cancel"
)
