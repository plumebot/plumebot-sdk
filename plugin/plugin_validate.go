// 本文件提供插件指令集（PluginResult）的结构校验。
// 校验为只读的结构规则（枚举合法、必填字段非空），非业务逻辑；
// 业务规则（如禁言时长上限、权限判定、定时窗口与数量上限）归宿主 domain/service 层。
package plugin

import (
	"fmt"
	"net/url"
	"strings"
)

// 枚举合法判断：协议类型定义为强类型常量，但 Go 允许强转任意字符串，
// 类型系统并不能兜底，这里做白名单校验。
func validSegmentKind(k SegmentKind) bool {
	switch k {
	case SegmentKindText, SegmentKindImage, SegmentKindFace, SegmentKindAt, SegmentKindMarkdown:
		return true
	}
	return false
}

func validKeyboardButtonStyle(s KeyboardButtonStyle) bool {
	switch s {
	case KeyboardStyleGray, KeyboardStyleBlue:
		return true
	}
	return false
}

func validKeyboardActionType(t KeyboardActionType) bool {
	switch t {
	case KeyboardActionLink, KeyboardActionCallback, KeyboardActionCommand:
		return true
	}
	return false
}

func validKeyboardPermissionType(t KeyboardPermissionType) bool {
	switch t {
	case KeyboardPermissionSpecifyUsers, KeyboardPermissionManagers, KeyboardPermissionAll, KeyboardPermissionSpecifyRoles:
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
//   - proto < ProtoV2 时不允许 at 段与 Schedules；
//   - proto < ProtoV3 时不允许 markdown 段。
//
// 供宿主以旧版本模式运行时兜底。
func ValidateForProto(r PluginResult, proto int) error {
	if err := ValidatePluginResult(r); err != nil {
		return err
	}
	if proto >= ProtoV3 {
		return nil
	}
	if proto < ProtoV2 && len(r.Schedules) > 0 {
		return fmt.Errorf("schedules: 协议版本 %d 不支持定时计划（需 >= %d）", proto, ProtoV2)
	}
	if r.Reply != nil {
		for i, seg := range r.Reply.Segments {
			if proto < ProtoV2 && seg.Kind == SegmentKindAt {
				return fmt.Errorf("reply.segments[%d]: 协议版本 %d 不支持 at 段（需 >= %d）", i, proto, ProtoV2)
			}
			if proto < ProtoV3 && seg.Kind == SegmentKindMarkdown {
				return fmt.Errorf("reply.segments[%d]: 协议版本 %d 不支持 markdown 段（需 >= %d）", i, proto, ProtoV3)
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
	case SegmentKindMarkdown:
		if err := validateMarkdownPayload(seg.Markdown); err != nil {
			return err
		}
	}
	return nil
}

const (
	maxKeyboardRows          = 5
	maxKeyboardButtonsPerRow = 5
)

func validateMarkdownPayload(m *MarkdownPayload) error {
	if m == nil {
		return fmt.Errorf("markdown 段缺少 markdown 载荷")
	}
	hasContent := strings.TrimSpace(m.Content) != ""
	hasTemplate := strings.TrimSpace(m.TemplateID) != ""
	if !hasContent && !hasTemplate {
		return fmt.Errorf("markdown: Content 与 TemplateID 必须填写其一")
	}
	if hasContent && hasTemplate {
		return fmt.Errorf("markdown: Content 与 TemplateID 互斥，不能同时填写")
	}
	if hasContent && len(m.Params) > 0 {
		return fmt.Errorf("markdown: 填写 Content 时不允许同时传 Params")
	}
	if hasTemplate && len(m.Params) > 0 {
		for i, p := range m.Params {
			if strings.TrimSpace(p.Key) == "" {
				return fmt.Errorf("markdown.params[%d]: Key 不能为空", i)
			}
			if len(p.Values) == 0 {
				return fmt.Errorf("markdown.params[%d]: Values 不能为空", i)
			}
			for j, v := range p.Values {
				if strings.TrimSpace(v) == "" {
					return fmt.Errorf("markdown.params[%d].values[%d]: 值不能为空", i, j)
				}
			}
		}
	}
	if m.Keyboard != nil {
		if err := validateKeyboardPayload(m.Keyboard); err != nil {
			return fmt.Errorf("markdown.keyboard: %v", err)
		}
	}
	return nil
}

func validateKeyboardPayload(k *KeyboardPayload) error {
	hasTemplate := strings.TrimSpace(k.TemplateID) != ""
	hasRows := len(k.Rows) > 0
	if !hasTemplate && !hasRows {
		return fmt.Errorf("TemplateID 与 Rows 必须填写其一")
	}
	if hasTemplate && hasRows {
		return fmt.Errorf("TemplateID 与 Rows 互斥，不能同时填写")
	}
	if hasRows {
		if len(k.Rows) > maxKeyboardRows {
			return fmt.Errorf("行数超出上限（%d > %d）", len(k.Rows), maxKeyboardRows)
		}
		for ri, row := range k.Rows {
			if len(row.Buttons) == 0 {
				return fmt.Errorf("rows[%d]: 至少需要 1 个按钮", ri)
			}
			if len(row.Buttons) > maxKeyboardButtonsPerRow {
				return fmt.Errorf("rows[%d]: 按钮数超出上限（%d > %d）", ri, len(row.Buttons), maxKeyboardButtonsPerRow)
			}
			for bi, btn := range row.Buttons {
				if err := validateKeyboardButton(btn); err != nil {
					return fmt.Errorf("rows[%d].buttons[%d]: %v", ri, bi, err)
				}
			}
		}
	}
	return nil
}

func validateKeyboardButton(btn KeyboardButton) error {
	if strings.TrimSpace(btn.Label) == "" {
		return fmt.Errorf("label 不能为空")
	}
	if !validKeyboardButtonStyle(btn.Style) {
		return fmt.Errorf("未知按钮样式 %d", btn.Style)
	}
	if !validKeyboardActionType(btn.Action.Type) {
		return fmt.Errorf("未知动作类型 %d", btn.Action.Type)
	}
	data := strings.TrimSpace(btn.Action.Data)
	if data == "" {
		return fmt.Errorf("action.data 不能为空")
	}
	if btn.Action.Type == KeyboardActionLink && !isHTTPURL(data) {
		return fmt.Errorf("link 动作的 data 必须为 http:// 或 https:// 链接，得到 %q", data)
	}
	if btn.Action.Permission != nil {
		if err := validateKeyboardPermission(btn.Action.Permission); err != nil {
			return fmt.Errorf("action.permission: %v", err)
		}
	}
	return nil
}

func validateKeyboardPermission(p *KeyboardPermission) error {
	if !validKeyboardPermissionType(p.Type) {
		return fmt.Errorf("未知权限类型 %d", p.Type)
	}
	switch p.Type {
	case KeyboardPermissionSpecifyUsers:
		if len(p.SpecifyUserIDs) == 0 {
			return fmt.Errorf("type=0 时 SpecifyUserIDs 不能为空")
		}
		for i, id := range p.SpecifyUserIDs {
			if strings.TrimSpace(id) == "" {
				return fmt.Errorf("specify_user_ids[%d] 不能为空", i)
			}
		}
		if len(p.SpecifyRoleIDs) > 0 {
			return fmt.Errorf("type=0 时不允许填写 SpecifyRoleIDs")
		}
	case KeyboardPermissionManagers, KeyboardPermissionAll:
		if len(p.SpecifyUserIDs) > 0 || len(p.SpecifyRoleIDs) > 0 {
			return fmt.Errorf("type=%d 时不允许填写 SpecifyUserIDs 或 SpecifyRoleIDs", p.Type)
		}
	case KeyboardPermissionSpecifyRoles:
		if len(p.SpecifyRoleIDs) == 0 {
			return fmt.Errorf("type=3 时 SpecifyRoleIDs 不能为空")
		}
		for i, id := range p.SpecifyRoleIDs {
			if strings.TrimSpace(id) == "" {
				return fmt.Errorf("specify_role_ids[%d] 不能为空", i)
			}
		}
		if len(p.SpecifyUserIDs) > 0 {
			return fmt.Errorf("type=3 时不允许填写 SpecifyUserIDs")
		}
	}
	return nil
}

func isHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return scheme == "http" || scheme == "https"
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
