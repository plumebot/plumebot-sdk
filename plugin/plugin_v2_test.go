package plugin

import (
	"bytes"
	"encoding/gob"
	"strings"
	"testing"
)

// TestValidateV2 表驱动校验 v2 新增结构：at 段与 Schedules。
func TestValidateV2(t *testing.T) {
	at := func(target string) PluginResult {
		return PluginResult{Reply: &Reply{Segments: []Segment{{Kind: SegmentKindText, Text: "hi"}, {Kind: SegmentKindAt, Target: target}}}}
	}
	sch := func(ops ...ScheduleOp) PluginResult { return PluginResult{Schedules: ops} }
	tests := []struct {
		name string
		res  PluginResult
		want bool
	}{
		{"at 合法", at("123456789"), true},
		{"at 空目标", at(""), false},
		{"at 非数字", at("12345a"), false},
		{"at 全体", at("all"), false},
		{"at 过短", at("1234"), false},
		{"at 过长", at("1234567890123"), false},
		{"create 合法", sch(ScheduleOp{Op: ScheduleOpCreate, ID: "team:123:1", FireAt: 1795700000}), true},
		{"create 缺 FireAt", sch(ScheduleOp{Op: ScheduleOpCreate, ID: "x"}), false},
		{"cancel 无 FireAt 合法", sch(ScheduleOp{Op: ScheduleOpCancel, ID: "team:123:1"}), true},
		{"未知操作", sch(ScheduleOp{Op: "pause", ID: "x", FireAt: 1}), false},
		{"空 ID", sch(ScheduleOp{Op: ScheduleOpCancel}), false},
		{"ID 过长", sch(ScheduleOp{Op: ScheduleOpCancel, ID: strings.Repeat("a", 65)}), false},
		{"ID 64 字符合法", sch(ScheduleOp{Op: ScheduleOpCancel, ID: strings.Repeat("a", 64)}), true},
		{"ID 非法字符", sch(ScheduleOp{Op: ScheduleOpCancel, ID: "team/1"}), false},
		{"ID 中文非法", sch(ScheduleOp{Op: ScheduleOpCancel, ID: "组队"}), false},
		{"多个计划第二个非法", sch(ScheduleOp{Op: ScheduleOpCancel, ID: "a"}, ScheduleOp{Op: ScheduleOpCreate, ID: "b"}), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidatePluginResult(tt.res); (err == nil) != tt.want {
				t.Fatalf("ValidatePluginResult() = %v，期望 valid=%v", err, tt.want)
			}
		})
	}
}

// TestValidateForProto 验证按协议版本的能力校验。
func TestValidateForProto(t *testing.T) {
	withAt := PluginResult{Reply: &Reply{Segments: []Segment{{Kind: SegmentKindAt, Target: "123456"}}}}
	withSch := PluginResult{Schedules: []ScheduleOp{{Op: ScheduleOpCreate, ID: "a", FireAt: 1}}}
	plain := PluginResult{Reply: &Reply{Segments: []Segment{{Kind: SegmentKindText, Text: "x"}}}}
	bad := PluginResult{Reply: &Reply{}}
	tests := []struct {
		name  string
		res   PluginResult
		proto int
		want  bool
	}{
		{"v1 拒绝 at", withAt, ProtoV1, false},
		{"v1 拒绝 schedules", withSch, ProtoV1, false},
		{"v1 纯文本通过", plain, ProtoV1, true},
		{"v2 at 通过", withAt, ProtoV2, true},
		{"v2 schedules 通过", withSch, ProtoV2, true},
		{"proto 0 视同旧版", withAt, 0, false},
		{"结构非法优先报错", bad, ProtoV2, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateForProto(tt.res, tt.proto); (err == nil) != tt.want {
				t.Fatalf("ValidateForProto() = %v，期望 valid=%v", err, tt.want)
			}
		})
	}
}

// v1 结构的本地副本（字段名与 v0.1.0 一致），用于验证 gob 跨版本兼容。
type v1Segment struct {
	Kind  SegmentKind
	Text  string
	Image *ImageRef
	Face  int
}
type v1Reply struct {
	Quote    bool
	At       string
	Segments []v1Segment
}
type v1Result struct {
	Reply   *v1Reply
	Actions []GroupAction
}
type v1Request struct {
	Proto     int
	Command   string
	Args      []string
	Session   Session
	MessageID string
}

// TestGobCompat 验证新旧结构经 gob 双向编解码互不报错，且公共字段值保持一致。
func TestGobCompat(t *testing.T) {
	newRes := PluginResult{
		Reply: &Reply{At: "sender", Segments: []Segment{
			{Kind: SegmentKindText, Text: "hi"},
			{Kind: SegmentKindAt, Target: "123456"},
		}},
		Actions:   []GroupAction{{Op: GroupOpKick, Target: "1"}},
		Schedules: []ScheduleOp{{Op: ScheduleOpCreate, ID: "a", FireAt: 99}},
	}
	var old v1Result
	roundTrip(t, newRes, &old)
	if old.Reply == nil || old.Reply.At != "sender" || len(old.Reply.Segments) != 2 || old.Reply.Segments[0].Text != "hi" || old.Reply.Segments[1].Kind != SegmentKindAt {
		t.Fatalf("新→旧 结果不符：%+v", old.Reply)
	}
	if len(old.Actions) != 1 || old.Actions[0].Target != "1" {
		t.Fatalf("新→旧 actions 不符：%+v", old.Actions)
	}

	var back PluginResult
	roundTrip(t, old, &back)
	if back.Reply == nil || back.Reply.Segments[1].Target != "" || back.Schedules != nil {
		t.Fatalf("旧→新 新增字段应为零值：%+v", back)
	}

	newReq := PluginRequest{Proto: ProtoV2, Command: "x", Trigger: TriggerSchedule, ScheduleID: "a", Session: Session{GroupID: "g", UserID: "u"}}
	var oldReq v1Request
	roundTrip(t, newReq, &oldReq)
	if oldReq.Proto != ProtoV2 || oldReq.Session.GroupID != "g" {
		t.Fatalf("请求 新→旧 不符：%+v", oldReq)
	}
	var backReq PluginRequest
	roundTrip(t, v1Request{Proto: ProtoV1, Command: "ping"}, &backReq)
	if backReq.Trigger != "" || backReq.IsSchedule() || backReq.Command != "ping" {
		t.Fatalf("请求 旧→新 不符：%+v", backReq)
	}
}

func roundTrip(t *testing.T, in, out any) {
	t.Helper()
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(in); err != nil {
		t.Fatalf("encode: %v", err)
	}
	if err := gob.NewDecoder(&buf).Decode(out); err != nil {
		t.Fatalf("decode: %v", err)
	}
}
