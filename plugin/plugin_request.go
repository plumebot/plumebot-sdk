package plugin

// 协议版本：宿主在 PluginRequest.Proto 中填写自身支持的版本，插件据此做能力降级。
//   - v1：Reply（text/image/face）+ GroupAction；
//   - v2：新增 at 段（SegmentKindAt）、PluginResult.Schedules、PluginRequest.Trigger/ScheduleID；
//   - v3：新增 markdown 段（SegmentKindMarkdown、MarkdownPayload、KeyboardPayload）。
//
// Proto < ProtoV2 时，插件不得返回 at 段或 Schedules；
// Proto < ProtoV3 时，插件不得返回 markdown 段（旧宿主会判为非法指令集）。
const (
	ProtoV1      = 1
	ProtoV2      = 2
	ProtoV3      = 3
	ProtoCurrent = ProtoV3
)

// PluginRequest 是宿主 → 插件的一次调用载荷（插件协议，见架构 §8.6）。
type PluginRequest struct {
	Proto     int      // 协议版本，见 ProtoV1/ProtoV2/ProtoV3
	Command   string   // 命中的命令名（不含 /）；Trigger==schedule 时为空
	Args      []string // 命令参数；Trigger==schedule 时为空
	Session   Session  // 会话身份：GroupID 空 = 私聊
	MessageID string   // 触发消息 ID，供引用回复；Trigger==schedule 时为空

	// v2 新增（旧宿主不会填写，零值即兼容语义）。
	Trigger    TriggerKind // 触发来源：""/"command" = 用户命令；"schedule" = 定时回调
	ScheduleID string      // Trigger==schedule 时为到期计划的 ID（插件创建时给的 ID）
}

// TriggerKind 是一次调用的触发来源。
// 空串视同 TriggerCommand（兼容 v1 宿主）。Trigger==schedule 时 Session 为创建该计划时的会话
// （GroupID + 创建者 UserID），Command/Args/MessageID 为空。
type TriggerKind string

const (
	TriggerCommand  TriggerKind = "command"
	TriggerSchedule TriggerKind = "schedule"
)

// IsSchedule 报告本次调用是否为定时回调。
func (r PluginRequest) IsSchedule() bool { return r.Trigger == TriggerSchedule }
