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

// Segment 是回复的一条内容段，多段可混排（文本/图片/表情/@/Markdown）。
type Segment struct {
	Kind  SegmentKind // text | image | face | at | markdown
	Text  string      // Kind==text 时的文本
	Image *ImageRef   // Kind==image 时必填
	Face  int         // Kind==face 时的 QQ 表情 id

	// v2 新增：Kind==at 时被 @ 用户的 QQ（纯数字）。不支持 @全体；私聊中宿主可降级为文本。
	Target string

	// v3 新增：Kind==markdown 时必填。Proto < ProtoV3 时不得使用。
	Markdown *MarkdownPayload
}

// MarkdownPayload 描述一条 Markdown 回复段（v3）。
// Content 与 TemplateID 互斥二选一；Params 仅与 TemplateID 搭配使用。
type MarkdownPayload struct {
	Content      string           // 原生 Markdown 正文（与 TemplateID 互斥二选一）
	TemplateID   string           // 可选：QQ 官方模板 Markdown（custom_template_id），与 Content 互斥二选一
	Params       []MarkdownParam  // 可选：模板参数，仅与 TemplateID 搭配使用
	FallbackText string           // 可选：不支持 Markdown 渲染的平台（如 OneBot）降级纯文本；原生模式下留空由宿主回退到 Content
	Keyboard     *KeyboardPayload // 可选：QQ Markdown 底部交互按钮（仅作用于该 Markdown 消息）
}

// MarkdownParam 是 QQ 官方模板 Markdown 的单项参数（v3）。
type MarkdownParam struct {
	Key    string   // 参数键，TrimSpace 后非空
	Values []string // 参数值列表，非空且每项 TrimSpace 后非空
}

// KeyboardPayload 描述 QQ Markdown 底部交互按钮（v3，对齐 QQ 官方 OpenAPI v2 keyboard 规范）。
// TemplateID 与 Rows 互斥二选一。
type KeyboardPayload struct {
	TemplateID string        // 可选：对应 QQ 官方 keyboard.id（审核通过的按钮模板 ID），与 Rows 互斥二选一
	Rows       []KeyboardRow // 可选：对应 QQ 官方 keyboard.content.rows（自定义内联按钮行列表），与 TemplateID 互斥二选一
}

// KeyboardRow 是底部交互按钮的一行（v3）。
type KeyboardRow struct {
	Buttons []KeyboardButton // 1..5 个按钮
}

// KeyboardButton 描述单个底部交互按钮（v3）。
type KeyboardButton struct {
	ID           string              // 可选：按钮 ID
	Label        string              // 必填：按钮展示文案（render_data.label）
	VisitedLabel string              // 可选：点击后展示文案（render_data.visited_label；留空由宿主回退为 Label）
	Style        KeyboardButtonStyle // 按钮样式：0=灰线框，1=蓝线框
	Action       KeyboardAction      // 按钮交互动作
}

// KeyboardAction 描述按钮点击后的交互动作（v3）。
type KeyboardAction struct {
	Type          KeyboardActionType  // 0=跳转链接，1=回调按钮，2=输入/发送指令按钮
	Data          string              // 必填：跳转 URL / 回调数据 / 指令文本
	Enter         bool                // 指令按钮点击后是否直接发送（否则填入输入框）
	Reply         bool                // 指令按钮是否带引用回复
	Permission    *KeyboardPermission // 可选：为 nil 时宿主默认按「所有人可操作（Type=2）」发送
	UnsupportTips string              // 可选：客户端不支持时的提示文案
}

// KeyboardPermission 描述按钮的可操作权限（v3）。
type KeyboardPermission struct {
	Type           KeyboardPermissionType // 0=指定用户，1=仅管理员，2=所有人，3=指定身份组
	SpecifyUserIDs []string               // Type=0 时使用
	SpecifyRoleIDs []string               // Type=3 时使用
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
	SegmentKindText     SegmentKind = "text"
	SegmentKindImage    SegmentKind = "image"
	SegmentKindFace     SegmentKind = "face"
	SegmentKindAt       SegmentKind = "at"       // v2
	SegmentKindMarkdown SegmentKind = "markdown" // v3
)

// KeyboardButtonStyle 是底部交互按钮样式（v3）。
type KeyboardButtonStyle int

const (
	KeyboardStyleGray KeyboardButtonStyle = 0 // 灰线框
	KeyboardStyleBlue KeyboardButtonStyle = 1 // 蓝线框
)

// KeyboardActionType 是底部交互按钮动作类型（v3）。
type KeyboardActionType int

const (
	KeyboardActionLink     KeyboardActionType = 0 // 跳转链接
	KeyboardActionCallback KeyboardActionType = 1 // 回调按钮（供后续 INTERACTION_CREATE 扩展）
	KeyboardActionCommand  KeyboardActionType = 2 // 输入/发送指令按钮
)

// KeyboardPermissionType 是底部交互按钮权限类型（v3）。
type KeyboardPermissionType int

const (
	KeyboardPermissionSpecifyUsers KeyboardPermissionType = 0 // 指定用户
	KeyboardPermissionManagers     KeyboardPermissionType = 1 // 仅管理员
	KeyboardPermissionAll          KeyboardPermissionType = 2 // 所有人
	KeyboardPermissionSpecifyRoles KeyboardPermissionType = 3 // 指定身份组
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
