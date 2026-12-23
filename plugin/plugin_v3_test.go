package plugin

import (
	"reflect"
	"testing"
)

func mdResult(m *MarkdownPayload) PluginResult {
	return PluginResult{Reply: &Reply{Segments: []Segment{{Kind: SegmentKindMarkdown, Markdown: m}}}}
}

func validButton(label, data string) KeyboardButton {
	return KeyboardButton{
		Label: label,
		Style: KeyboardStyleBlue,
		Action: KeyboardAction{
			Type:  KeyboardActionCommand,
			Data:  data,
			Enter: true,
		},
	}
}

// TestValidateV3Markdown 表驱动校验 v3 MarkdownPayload 各类合法与非法场景。
func TestValidateV3Markdown(t *testing.T) {
	tests := []struct {
		name string
		md   *MarkdownPayload
		want bool
	}{
		{"原生 Markdown 合法", &MarkdownPayload{Content: "# 标题\n正文"}, true},
		{"原生 Markdown 带 FallbackText", &MarkdownPayload{Content: "**加粗**", FallbackText: "加粗"}, true},
		{"模板 Markdown 合法（无 Params）", &MarkdownPayload{TemplateID: "tpl_123"}, true},
		{"模板 Markdown 合法（带 Params）", &MarkdownPayload{
			TemplateID: "tpl_123",
			Params: []MarkdownParam{
				{Key: "title", Values: []string{"战绩报告"}},
				{Key: "items", Values: []string{"K/D: 1.5", "Rating: 1.2"}},
			},
		}, true},
		{"Markdown 为 nil", nil, false},
		{"Content 与 TemplateID 均为空", &MarkdownPayload{}, false},
		{"Content 与 TemplateID 均为空白", &MarkdownPayload{Content: "   ", TemplateID: "\t\n"}, false},
		{"Content 与 TemplateID 互斥冲突", &MarkdownPayload{Content: "hi", TemplateID: "tpl_123"}, false},
		{"Content 不允许同时传 Params", &MarkdownPayload{
			Content: "hi",
			Params:  []MarkdownParam{{Key: "k", Values: []string{"v"}}},
		}, false},
		{"Params Key 为空", &MarkdownPayload{
			TemplateID: "tpl_123",
			Params:     []MarkdownParam{{Key: "", Values: []string{"v"}}},
		}, false},
		{"Params Key 纯空白", &MarkdownPayload{
			TemplateID: "tpl_123",
			Params:     []MarkdownParam{{Key: "   ", Values: []string{"v"}}},
		}, false},
		{"Params Values 为空切片", &MarkdownPayload{
			TemplateID: "tpl_123",
			Params:     []MarkdownParam{{Key: "k", Values: nil}},
		}, false},
		{"Params Values 含空串", &MarkdownPayload{
			TemplateID: "tpl_123",
			Params:     []MarkdownParam{{Key: "k", Values: []string{"ok", ""}}},
		}, false},
		{"Params Values 含纯空白", &MarkdownPayload{
			TemplateID: "tpl_123",
			Params:     []MarkdownParam{{Key: "k", Values: []string{"  "}}},
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidatePluginResult(mdResult(tt.md)); (err == nil) != tt.want {
				t.Fatalf("ValidatePluginResult() = %v，期望 valid=%v", err, tt.want)
			}
		})
	}
}

// TestValidateV3Keyboard 表驱动校验 KeyboardPayload、行列上限与按钮字段。
func TestValidateV3Keyboard(t *testing.T) {
	withKB := func(kb *KeyboardPayload) PluginResult {
		return mdResult(&MarkdownPayload{Content: "hello", Keyboard: kb})
	}
	makeRow := func(n int) KeyboardRow {
		btns := make([]KeyboardButton, n)
		for i := range btns {
			btns[i] = validButton("按钮", "/ping")
		}
		return KeyboardRow{Buttons: btns}
	}
	makeRows := func(rows, cols int) []KeyboardRow {
		rs := make([]KeyboardRow, rows)
		for i := range rs {
			rs[i] = makeRow(cols)
		}
		return rs
	}

	tests := []struct {
		name string
		kb   *KeyboardPayload
		want bool
	}{
		{"模板 Keyboard 合法", &KeyboardPayload{TemplateID: "kb_tpl_1"}, true},
		{"自定义 1x1 合法", &KeyboardPayload{Rows: makeRows(1, 1)}, true},
		{"自定义 5x5 满配合法", &KeyboardPayload{Rows: makeRows(5, 5)}, true},
		{"覆盖所有样式与动作类型", &KeyboardPayload{
			Rows: []KeyboardRow{{Buttons: []KeyboardButton{
				{
					ID:           "btn_link",
					Label:        "官网",
					VisitedLabel: "已访问",
					Style:        KeyboardStyleGray,
					Action: KeyboardAction{
						Type:          KeyboardActionLink,
						Data:          "https://example.com/path?a=1",
						UnsupportTips: "请升级客户端",
					},
				},
				{
					ID:    "btn_http",
					Label: "HTTP",
					Style: KeyboardStyleGray,
					Action: KeyboardAction{
						Type: KeyboardActionLink,
						Data: "http://example.com",
					},
				},
				{
					ID:    "btn_cb",
					Label: "回调",
					Style: KeyboardStyleBlue,
					Action: KeyboardAction{
						Type: KeyboardActionCallback,
						Data: "action:confirm",
					},
				},
				{
					ID:    "btn_cmd",
					Label: "指令",
					Style: KeyboardStyleBlue,
					Action: KeyboardAction{
						Type:  KeyboardActionCommand,
						Data:  "/help",
						Enter: true,
						Reply: true,
					},
				},
			}}},
		}, true},
		{"空 KeyboardPayload", &KeyboardPayload{}, false},
		{"空白 TemplateID 且无 Rows", &KeyboardPayload{TemplateID: "   "}, false},
		{"TemplateID 与 Rows 互斥冲突", &KeyboardPayload{TemplateID: "kb_1", Rows: makeRows(1, 1)}, false},
		{"超过 5 行", &KeyboardPayload{Rows: makeRows(6, 1)}, false},
		{"空行", &KeyboardPayload{Rows: []KeyboardRow{{Buttons: nil}}}, false},
		{"单行超过 5 个按钮", &KeyboardPayload{Rows: makeRows(1, 6)}, false},
		{"Label 为空", &KeyboardPayload{Rows: []KeyboardRow{{Buttons: []KeyboardButton{validButton("", "/ping")}}}}, false},
		{"Label 纯空白", &KeyboardPayload{Rows: []KeyboardRow{{Buttons: []KeyboardButton{validButton("   ", "/ping")}}}}, false},
		{"Style 非法负值", &KeyboardPayload{Rows: []KeyboardRow{{Buttons: []KeyboardButton{
			{Label: "a", Style: -1, Action: KeyboardAction{Type: KeyboardActionCommand, Data: "/a"}},
		}}}}, false},
		{"Style 非法枚举 2", &KeyboardPayload{Rows: []KeyboardRow{{Buttons: []KeyboardButton{
			{Label: "a", Style: 2, Action: KeyboardAction{Type: KeyboardActionCommand, Data: "/a"}},
		}}}}, false},
		{"Action.Type 非法负值", &KeyboardPayload{Rows: []KeyboardRow{{Buttons: []KeyboardButton{
			{Label: "a", Style: KeyboardStyleGray, Action: KeyboardAction{Type: -1, Data: "/a"}},
		}}}}, false},
		{"Action.Type 非法枚举 3", &KeyboardPayload{Rows: []KeyboardRow{{Buttons: []KeyboardButton{
			{Label: "a", Style: KeyboardStyleGray, Action: KeyboardAction{Type: 3, Data: "/a"}},
		}}}}, false},
		{"Action.Data 为空", &KeyboardPayload{Rows: []KeyboardRow{{Buttons: []KeyboardButton{validButton("a", "")}}}}, false},
		{"Action.Data 纯空白", &KeyboardPayload{Rows: []KeyboardRow{{Buttons: []KeyboardButton{validButton("a", " \t ")}}}}, false},
		{"Link 非 http/https 协议 ftp", &KeyboardPayload{Rows: []KeyboardRow{{Buttons: []KeyboardButton{
			{Label: "a", Style: KeyboardStyleGray, Action: KeyboardAction{Type: KeyboardActionLink, Data: "ftp://example.com"}},
		}}}}, false},
		{"Link 非 http/https 协议 javascript", &KeyboardPayload{Rows: []KeyboardRow{{Buttons: []KeyboardButton{
			{Label: "a", Style: KeyboardStyleGray, Action: KeyboardAction{Type: KeyboardActionLink, Data: "javascript:alert(1)"}},
		}}}}, false},
		{"Link 缺少 scheme", &KeyboardPayload{Rows: []KeyboardRow{{Buttons: []KeyboardButton{
			{Label: "a", Style: KeyboardStyleGray, Action: KeyboardAction{Type: KeyboardActionLink, Data: "example.com"}},
		}}}}, false},
		{"Link 缺少 host", &KeyboardPayload{Rows: []KeyboardRow{{Buttons: []KeyboardButton{
			{Label: "a", Style: KeyboardStyleGray, Action: KeyboardAction{Type: KeyboardActionLink, Data: "https://"}},
		}}}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidatePluginResult(withKB(tt.kb)); (err == nil) != tt.want {
				t.Fatalf("ValidatePluginResult() = %v，期望 valid=%v", err, tt.want)
			}
		})
	}
}

// TestValidateV3KeyboardPermission 表驱动校验 KeyboardPermission 各分支及混填冲突。
func TestValidateV3KeyboardPermission(t *testing.T) {
	withPerm := func(p *KeyboardPermission) PluginResult {
		btn := validButton("执行", "/run")
		btn.Action.Permission = p
		return mdResult(&MarkdownPayload{
			Content:  "test",
			Keyboard: &KeyboardPayload{Rows: []KeyboardRow{{Buttons: []KeyboardButton{btn}}}},
		})
	}
	tests := []struct {
		name string
		perm *KeyboardPermission
		want bool
	}{
		{"nil 合法（默认所有人）", nil, true},
		{"Type=0 指定用户合法", &KeyboardPermission{Type: KeyboardPermissionSpecifyUsers, SpecifyUserIDs: []string{"u1", "u2"}}, true},
		{"Type=0 缺 SpecifyUserIDs", &KeyboardPermission{Type: KeyboardPermissionSpecifyUsers}, false},
		{"Type=0 SpecifyUserIDs 含空白", &KeyboardPermission{Type: KeyboardPermissionSpecifyUsers, SpecifyUserIDs: []string{"u1", " "}}, false},
		{"Type=0 混填 SpecifyRoleIDs", &KeyboardPermission{Type: KeyboardPermissionSpecifyUsers, SpecifyUserIDs: []string{"u1"}, SpecifyRoleIDs: []string{"r1"}}, false},
		{"Type=1 仅管理员合法", &KeyboardPermission{Type: KeyboardPermissionManagers}, true},
		{"Type=1 混填 SpecifyUserIDs", &KeyboardPermission{Type: KeyboardPermissionManagers, SpecifyUserIDs: []string{"u1"}}, false},
		{"Type=1 混填 SpecifyRoleIDs", &KeyboardPermission{Type: KeyboardPermissionManagers, SpecifyRoleIDs: []string{"r1"}}, false},
		{"Type=2 所有人合法", &KeyboardPermission{Type: KeyboardPermissionAll}, true},
		{"Type=2 混填 SpecifyUserIDs", &KeyboardPermission{Type: KeyboardPermissionAll, SpecifyUserIDs: []string{"u1"}}, false},
		{"Type=2 混填 SpecifyRoleIDs", &KeyboardPermission{Type: KeyboardPermissionAll, SpecifyRoleIDs: []string{"r1"}}, false},
		{"Type=3 指定身份组合法", &KeyboardPermission{Type: KeyboardPermissionSpecifyRoles, SpecifyRoleIDs: []string{"r1"}}, true},
		{"Type=3 缺 SpecifyRoleIDs", &KeyboardPermission{Type: KeyboardPermissionSpecifyRoles}, false},
		{"Type=3 SpecifyRoleIDs 含空串", &KeyboardPermission{Type: KeyboardPermissionSpecifyRoles, SpecifyRoleIDs: []string{""}}, false},
		{"Type=3 混填 SpecifyUserIDs", &KeyboardPermission{Type: KeyboardPermissionSpecifyRoles, SpecifyRoleIDs: []string{"r1"}, SpecifyUserIDs: []string{"u1"}}, false},
		{"非法枚举 -1", &KeyboardPermission{Type: -1}, false},
		{"非法枚举 4", &KeyboardPermission{Type: 4}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidatePluginResult(withPerm(tt.perm)); (err == nil) != tt.want {
				t.Fatalf("ValidatePluginResult() = %v，期望 valid=%v", err, tt.want)
			}
		})
	}
}

// TestValidateForProtoV3 验证 ProtoV3 版本控制及向下兼容校验。
func TestValidateForProtoV3(t *testing.T) {
	if ProtoCurrent != ProtoV3 {
		t.Fatalf("ProtoCurrent = %d，期望 %d", ProtoCurrent, ProtoV3)
	}
	withMD := mdResult(&MarkdownPayload{
		Content:  "**hello**",
		Keyboard: &KeyboardPayload{Rows: []KeyboardRow{{Buttons: []KeyboardButton{validButton("再查一次", "/query")}}}},
	})
	withTplMD := mdResult(&MarkdownPayload{
		TemplateID: "tpl_1",
		Params:     []MarkdownParam{{Key: "k", Values: []string{"v"}}},
		Keyboard:   &KeyboardPayload{TemplateID: "kb_1"},
	})
	withAtAndSch := PluginResult{
		Reply:     &Reply{Segments: []Segment{{Kind: SegmentKindAt, Target: "123456"}}},
		Schedules: []ScheduleOp{{Op: ScheduleOpCreate, ID: "a", FireAt: 1}},
	}
	badMD := mdResult(&MarkdownPayload{})

	tests := []struct {
		name  string
		res   PluginResult
		proto int
		want  bool
	}{
		{"proto 0 拒绝 markdown", withMD, 0, false},
		{"v1 拒绝 markdown", withMD, ProtoV1, false},
		{"v2 拒绝 markdown", withMD, ProtoV2, false},
		{"v3 允许原生 markdown + keyboard", withMD, ProtoV3, true},
		{"v3 允许模板 markdown + 模板 keyboard", withTplMD, ProtoV3, true},
		{"v3 兼容 v2 at + schedules", withAtAndSch, ProtoV3, true},
		{"结构非法在 v2 下报错", badMD, ProtoV2, false},
		{"结构非法在 v3 下报错", badMD, ProtoV3, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateForProto(tt.res, tt.proto); (err == nil) != tt.want {
				t.Fatalf("ValidateForProto() = %v，期望 valid=%v", err, tt.want)
			}
		})
	}
}

// v2 结构的本地副本（字段名与 v0.2.0 一致），用于验证 gob 跨版本兼容。
type v2Segment struct {
	Kind   SegmentKind
	Text   string
	Image  *ImageRef
	Face   int
	Target string
}
type v2Reply struct {
	Quote    bool
	At       string
	Segments []v2Segment
}
type v2Result struct {
	Reply     *v2Reply
	Actions   []GroupAction
	Schedules []ScheduleOp
}

// TestGobCompatV3 验证 v3 全量往返编解码以及与 v1/v2 的 gob 双向兼容性。
func TestGobCompatV3(t *testing.T) {
	full := PluginResult{
		Reply: &Reply{
			Quote: true,
			At:    "sender",
			Segments: []Segment{
				{Kind: SegmentKindText, Text: "hi"},
				{Kind: SegmentKindAt, Target: "123456"},
				{
					Kind: SegmentKindMarkdown,
					Markdown: &MarkdownPayload{
						Content:      "# 战绩\n- K/D: **1.42**",
						FallbackText: "战绩：K/D 1.42",
						Keyboard: &KeyboardPayload{
							Rows: []KeyboardRow{
								{Buttons: []KeyboardButton{
									{
										ID:           "b1",
										Label:        "刷新战绩",
										VisitedLabel: "已刷新",
										Style:        KeyboardStyleBlue,
										Action: KeyboardAction{
											Type:          KeyboardActionCommand,
											Data:          "/csstats refresh",
											Enter:         true,
											Reply:         true,
											Permission:    &KeyboardPermission{Type: KeyboardPermissionSpecifyUsers, SpecifyUserIDs: []string{"123456"}},
											UnsupportTips: "请升级 QQ",
										},
									},
									{
										ID:    "b2",
										Label: "详情页",
										Style: KeyboardStyleGray,
										Action: KeyboardAction{
											Type:       KeyboardActionLink,
											Data:       "https://example.com/stats",
											Permission: &KeyboardPermission{Type: KeyboardPermissionAll},
										},
									},
								}},
								{Buttons: []KeyboardButton{
									{
										Label: "管理确认",
										Style: KeyboardStyleGray,
										Action: KeyboardAction{
											Type:       KeyboardActionCallback,
											Data:       "cb:ok",
											Permission: &KeyboardPermission{Type: KeyboardPermissionSpecifyRoles, SpecifyRoleIDs: []string{"role_1"}},
										},
									},
								}},
							},
						},
					},
				},
				{
					Kind: SegmentKindMarkdown,
					Markdown: &MarkdownPayload{
						TemplateID: "tpl_stats",
						Params:     []MarkdownParam{{Key: "name", Values: []string{"plumebot"}}},
						Keyboard:   &KeyboardPayload{TemplateID: "kb_tpl_1"},
					},
				},
			},
		},
		Actions:   []GroupAction{{Op: GroupOpKick, Target: "1"}},
		Schedules: []ScheduleOp{{Op: ScheduleOpCreate, ID: "a", FireAt: 99}},
	}

	var decoded PluginResult
	roundTrip(t, full, &decoded)
	if !reflect.DeepEqual(full, decoded) {
		t.Fatalf("v3 gob 往返不一致:\n got=%+v\nwant=%+v", decoded, full)
	}

	// v3 → v2 → v3
	var oldV2 v2Result
	roundTrip(t, full, &oldV2)
	if oldV2.Reply == nil || len(oldV2.Reply.Segments) != 4 || oldV2.Reply.Segments[2].Kind != SegmentKindMarkdown || oldV2.Reply.Segments[1].Target != "123456" {
		t.Fatalf("v3→v2 结果不符：%+v", oldV2.Reply)
	}
	var backFromV2 PluginResult
	roundTrip(t, oldV2, &backFromV2)
	if backFromV2.Reply == nil || backFromV2.Reply.Segments[2].Markdown != nil || backFromV2.Reply.Segments[1].Target != "123456" {
		t.Fatalf("v2→v3 新增字段应为零值：%+v", backFromV2.Reply)
	}

	// v3 → v1 → v3
	var oldV1 v1Result
	roundTrip(t, full, &oldV1)
	if oldV1.Reply == nil || len(oldV1.Reply.Segments) != 4 || oldV1.Reply.Segments[0].Text != "hi" || oldV1.Reply.Segments[2].Kind != SegmentKindMarkdown {
		t.Fatalf("v3→v1 结果不符：%+v", oldV1.Reply)
	}
	var backFromV1 PluginResult
	roundTrip(t, oldV1, &backFromV1)
	if backFromV1.Reply == nil || backFromV1.Reply.Segments[2].Markdown != nil || backFromV1.Schedules != nil {
		t.Fatalf("v1→v3 新增字段应为零值：%+v", backFromV1)
	}
}
