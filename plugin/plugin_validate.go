// 本文件提供插件指令集（PluginResult）的结构校验。
// 校验为只读的结构规则（枚举合法、必填字段非空），非业务逻辑；
// 业务规则（如禁言时长上限、权限判定、定时窗口与数量上限）归宿主 domain/service 层。
package plugin

import "fmt"

// 枚举合法判断：协议类型定义为强类型常量，但 Go 允许强转任意字符串，
// 类型系统并不能兜底，这里做白名单校验。
func validSegmentKind(k SegmentKind) bool {
	switch k {
	case SegmentKindText, SegmentKindImage, SegmentKindFace, SegmentKindAt:
		return true
	}
	return false
}

func validImageSource(s ImageSource) bool {
	switch s {
	case ImageSourcePath, ImageSourceURL, ImageSourceBase64:
		return true
	}
	return false
}

func validGroupOp(op GroupOp) bool {
	switch op {
	case GroupOpMute, GroupOpUnmute, GroupOpKick, GroupOpSetCard:
		return true
	}
	return false
}

func validScheduleOp(op ScheduleOpKind) bool {
	switch op {
	case ScheduleOpCreate, ScheduleOpCancel:
		return true
	}
	return false
}

// ValidatePluginResult 校验插件返回的指令集：枚举合法、必填字段非空。
// 返回带位置的描述性 error（调用方仅记录），无对应哨兵。
func ValidatePluginResult(r PluginResult) error {
	if r.Reply != nil {
		if err := validateReply(*r.Reply); err != nil {
			return err
		}
	}
	for i, a := range r.Actions {
		if err := validateGroupAction(a); err != nil {
			return fmt.Errorf("actions[%d]: %v", i, err)
		}
	}
	for i, s := range r.Schedules {
		if err := validateScheduleOp(s); err != nil {
			return fmt.Errorf("schedules[%d]: %v", i, err)
		}
	}
	return nil
}

// ValidateForProto 在 ValidatePluginResult 基础上按协议版本校验能力：
// proto < ProtoV2 时不允许 at 段与 Schedules（供宿主以旧版本模式运行时兜底）。
func ValidateForProto(r PluginResult, proto int) error {
	if err := ValidatePluginResult(r); err != nil {
		return err
	}
	if proto >= ProtoV2 {
		return nil
	}
	if len(r.Schedules) > 0 {
		return fmt.Errorf("schedules: 协议版本 %d 不支持定时计划（需 >= %d）", proto, ProtoV2)
	}
	if r.Reply != nil {
		for i, seg := range r.Reply.Segments {
			if seg.Kind == SegmentKindAt {
				return fmt.Errorf("reply.segments[%d]: 协议版本 %d 不支持 at 段（需 >= %d）", i, proto, ProtoV2)
			}
		}
	}
	return nil
}

func validateReply(r Reply) error {
	if len(r.Segments) == 0 {
		return fmt.Errorf("reply: 至少需要 1 段")
	}
	for i, seg := range r.Segments {
		if err := validateSegment(seg); err != nil {
			return fmt.Errorf("reply.segments[%d]: %v", i, err)
		}
	}
	return nil
}

func validateSegment(seg Segment) error {
	if !validSegmentKind(seg.Kind) {
		return fmt.Errorf("未知段类型 %q", seg.Kind)
	}
	switch seg.Kind {
	case SegmentKindImage:
		if seg.Image == nil {
			return fmt.Errorf("image 段缺少 image 引用")
		}
		if !validImageSource(seg.Image.Source) {
			return fmt.Errorf("未知图片来源 %q", seg.Image.Source)
		}
		if seg.Image.Value == "" {
			return fmt.Errorf("image 值不能为空")
		}
	case SegmentKindFace:
		if seg.Face <= 0 {
			return fmt.Errorf("face 段缺少有效表情 id")
		}
	case SegmentKindAt:
		if !isQQ(seg.Target) {
			return fmt.Errorf("at 段目标必须为 5-12 位纯数字 QQ，得到 %q", seg.Target)
		}
	}
	return nil
}

func validateGroupAction(a GroupAction) error {
	if !validGroupOp(a.Op) {
		return fmt.Errorf("未知动作 %q", a.Op)
	}
	if a.Target == "" {
		return fmt.Errorf("缺少目标用户")
	}
	switch a.Op {
	case GroupOpMute:
		if a.Duration <= 0 {
			return fmt.Errorf("mute 时长必须 > 0")
		}
	case GroupOpSetCard:
		if a.Card == "" {
			return fmt.Errorf("set_card 缺少名片内容")
		}
	}
	return nil
}

// maxScheduleIDLen 是计划 ID 的最大长度。
const maxScheduleIDLen = 64

func validateScheduleOp(s ScheduleOp) error {
	if !validScheduleOp(s.Op) {
		return fmt.Errorf("未知计划操作 %q", s.Op)
	}
	if s.ID == "" {
		return fmt.Errorf("缺少计划 ID")
	}
	if len(s.ID) > maxScheduleIDLen {
		return fmt.Errorf("计划 ID 过长（%d > %d）", len(s.ID), maxScheduleIDLen)
	}
	for _, c := range s.ID {
		if !isScheduleIDChar(c) {
			return fmt.Errorf("计划 ID 含非法字符 %q（仅允许 A-Z a-z 0-9 _ : . -）", c)
		}
	}
	if s.Op == ScheduleOpCreate && s.FireAt <= 0 {
		return fmt.Errorf("create 缺少触发时间 FireAt")
	}
	return nil
}

func isScheduleIDChar(c rune) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	case c == '_', c == ':', c == '.', c == '-':
		return true
	}
	return false
}

// isQQ 判断是否为 5-12 位纯 ASCII 数字。
func isQQ(s string) bool {
	if len(s) < 5 || len(s) > 12 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
