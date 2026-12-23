# plumebot-sdk

`plumebot-sdk` 是为 **plumebot**（QQ 机器人宿主）编写第三方插件的官方 Go SDK。

它基于 HashiCorp [`go-plugin`](https://github.com/hashicorp/go-plugin) 的 **net/rpc 变体**，把插件做成**独立子进程**：宿主与插件是隔离的进程，二者只通过本地管道通信（`net/rpc` + `gob` 序列化）。插件写好、编译成一个可执行文件，宿主用一条命令就能拉起并调用它。

```
宿主 (宿主进程)                 插件 (独立子进程)
┌──────────────────┐           ┌──────────────────┐
│ NewClient(exePath)│──spawn──▶│ main 里 Serve()   │
│  client.Execute()  │──rpc──▶│  Impl.Execute()   │
│     ...            │◀──gob──│  return Result    │
│  client.Close()    │──kill──▶│   退出            │
└──────────────────┘           └──────────────────┘
```

插件侧**零权限**：它只声明「我想要的指令集」（`PluginResult`），真正执行的是宿主。宿主是唯一的执行者。

---

## 1. 快速开始（插件侧）

第三方插件只需要依赖本 module，不需要 import 宿主的任何 internal 包。

### 1.1 初始化插件工程

```bash
go mod init github.com/yourname/my-plugin
go get github.com/plumebot/plumebot-sdk
```

### 1.2 实现插件

插件要实现 `plugin.Plugin` 接口，并在 `main` 里调用 `plugin.Serve` 把自己注册成插件服务端。

```go
package main

import (
	"context"
	"fmt"

	"github.com/plumebot/plumebot-sdk/plugin"
)

// myPlugin 实现 plugin.Plugin 接口。
type myPlugin struct{}

// Execute 收到一次命令调用，返回宿主需要执行的指令集。
func (m *myPlugin) Execute(ctx context.Context, req plugin.PluginRequest) (plugin.PluginResult, error) {
	// req.Command 是命中的命令名（不含 /），req.Args 是命令参数。
	switch req.Command {
	case "ping":
		return plugin.PluginResult{
			Reply: &plugin.Reply{
				Quote: true, // 引用触发消息
				Segments: []plugin.Segment{
					{Kind: plugin.SegmentKindText, Text: "pong!"},
				},
			},
		}, nil
	default:
		return plugin.PluginResult{}, nil // 未命中，不回复
	}
}

func main() {
	// 注册并阻塞运行，直到宿主断开。
	plugin.Serve(&myPlugin{})
}
```

> 从 `main` 你只需要理解三件事：
> 1. 实现 `Execute` —— 你的业务逻辑；
> 2. 返回 `PluginResult` —— 你「想要的」指令集；
> 3. 调用 `Serve(impl)` —— 交给 SDK 处理握手与 RPC。

### 1.3 编译成可执行文件

```bash
go build -o my-plugin.exe .
```

编译产物就是宿主要拉起的那个 `exePath`。宿主不关心插件是不是 Go 写的——只要它按 SDK 的握手协议工作就行。

---

## 2. 宿主侧接入

宿主侧调用 `plugin.NewClient` 拉起插件子进程，得到可调用的客户端句柄。

```go
client, err := plugin.NewClient("./my-plugin.exe")
if err != nil {
	panic(err)
}
defer client.Close() // 停止插件子进程

res, err := client.Execute(ctx, plugin.PluginRequest{
	Proto:   1,
	Command: "ping",
	Args:    []string{},
})
if err != nil {
	// 插件宕机 / 超时等
	log.Println("调用失败:", err)
}

// 校验插件返回的指令集（可选，宿主也应做白名单校验）。
if err := plugin.ValidatePluginResult(res); err != nil {
	log.Println("插件返回非法指令集:", err)
}

// res.Reply 就是插件希望宿主发送的回复。
```

### 客户端句柄的约定

| 方法 | 说明 |
| --- | --- |
| `NewClient(exePath string) (*Client, error)` | 按路径拉起插件子进程，返回客户端句柄 |
| `(*Client).Execute(ctx, req) (PluginResult, error)` | 单次调用，带默认超时兜底（`30s`） |
| `(*Client).Close()` | 停止插件子进程 |

`Client` 实现了 `plugin.Plugin`，因此宿主可以把它当普通插件接口使用。

---

## 3. 协议详解

### 3.1 `PluginRequest` —— 宿主 → 插件

```go
type PluginRequest struct {
	Proto     int      // 协议版本：ProtoV1=1 / ProtoV2=2 / ProtoV3=3
	Command   string   // 命中的命令名（不含 /）；定时回调时为空
	Args      []string // 命令参数；定时回调时为空
	Session   Session  // 会话身份：GroupID 空 = 私聊
	MessageID string   // 触发消息 ID，供引用回复

	// v2
	Trigger    TriggerKind // "" / "command" = 用户命令；"schedule" = 定时回调
	ScheduleID string      // Trigger=="schedule" 时为到期计划 ID
}
```

**协议版本与能力降级**：宿主在 `Proto` 中填写自身支持的版本。插件应据此降级——`Proto < ProtoV2` 时**不得**返回 at 段或 `Schedules`，`Proto < ProtoV3` 时**不得**返回 markdown 段（旧宿主会判为非法指令集）。

| 版本 | 能力 |
| --- | --- |
| `ProtoV1` | text / image / face 段、`Reply.At`（单人）、`GroupAction` |
| `ProtoV2` | 新增 at 段（多人 @ 混排）、`Schedules`（定时计划）、`Trigger` / `ScheduleID`（定时回调） |
| `ProtoV3` | 新增 markdown 段（原生/模板 Markdown + 降级纯文本 + 底部交互按钮 `KeyboardPayload`） |

### 3.2 `Session` —— 会话身份

```go
type Session struct {
	GroupID string // 群 ID（私聊时为空）
	UserID  string // 当前说话人 QQ 号
}
```

- `GroupID` 非空 → 群聊；`GroupID` 为空 → 私聊。
- 插件可以据此区分群聊/私聊场景。

### 3.3 `PluginResult` —— 插件 → 宿主的指令集

插件**零权限**，它只声明意图，宿主是唯一执行者。

```go
type PluginResult struct {
	Reply     *Reply        // 单条回复（多段混排）
	Actions   []GroupAction // 附加动作（群管理等）
	Schedules []ScheduleOp  // v2：定时计划（创建/取消）
}
```

可以都返回，也可以都不返回（空 `PluginResult{}` = 不回复也不动作）。

### 3.4 `Reply` —— 一条回复

```go
type Reply struct {
	Quote    bool      // 引用触发消息
	At       string    // "" = 不 @；"sender" = @ 触发者；否则为具体 user_id
	Segments []Segment // 至少 1 段
}
```

### 3.5 `Segment` —— 回复内容段（可混排）

多段可混排文本/图片/表情：

```go
type Segment struct {
	Kind     SegmentKind      // text | image | face | at | markdown
	Text     string           // Kind==text 时的文本
	Image    *ImageRef        // Kind==image 时必填
	Face     int              // Kind==face 时的 QQ 表情 id
	Target   string           // v2：Kind==at 时被 @ 的 QQ（5-12 位纯数字）
	Markdown *MarkdownPayload // v3：Kind==markdown 时必填
}
```

| `SegmentKind` | 说明 | 需填字段 |
| --- | --- | --- |
| `SegmentKindText` | 纯文本 | `Text` |
| `SegmentKindImage` | 图片 | `Image`（指向 `*ImageRef`） |
| `SegmentKindFace` | QQ 表情 | `Face`（表情 id） |
| `SegmentKindAt`（v2） | @ 某人，可多个、可与文本混排 | `Target`（QQ 号；不支持 @全体，私聊中宿主降级为文本） |
| `SegmentKindMarkdown`（v3） | Markdown 富文本及可选底部交互按钮 | `Markdown`（指向 `*MarkdownPayload`） |

### 3.6 `ImageRef` —— 图片来源

```go
type ImageRef struct {
	Source ImageSource // path | url | base64
	Value  string      // 按 Source 解释
}
```

| `ImageSource` | `Value` 的解释 |
| --- | --- |
| `ImageSourcePath` | 本地图片路径 |
| `ImageSourceURL` | 图片 URL |
| `ImageSourceBase64` | base64 编码的图片数据 |

### 3.7 `GroupAction` —— 群管理动作

对齐宿主群管理能力集：

```go
type GroupAction struct {
	Op       GroupOp // mute | unmute | kick | set_card
	Target   string  // 目标 user_id，非空
	Duration int     // Op==mute 时的禁言时长（秒），>0
	Card     string  // Op==set_card 时的名片
}
```

| `GroupOp` | 说明 | 附加字段 |
| --- | --- | --- |
| `GroupOpMute` | 禁言 | `Duration`（秒，`>0`） |
| `GroupOpUnmute` | 解除禁言 | — |
| `GroupOpKick` | 踢出 | — |
| `GroupOpSetCard` | 改群名片 | `Card`（新名片内容） |

### 3.8 `ScheduleOp` —— 定时计划（v2）

插件只**声明**计划，宿主负责持久化与到点执行：

```go
type ScheduleOp struct {
	Op     ScheduleOpKind // create | cancel
	ID     string         // 插件内唯一，≤64 字符，仅 [A-Za-z0-9_:.-]；create 同 ID 覆盖
	FireAt int64          // create 必填：触发时间（Unix 秒）
}
```

- 计划归属「插件名 + ID」命名空间；**目标会话由宿主绑定为创建时请求的 Session**，插件不能指定其他群。
- 到期时宿主以 `Trigger=schedule`、`ScheduleID=ID`、`Session=创建时会话` 回调插件 `Execute`，并把返回的 `Reply` 发往该会话。
- 一次性：触发后宿主删除。时间窗口、数量上限、错过补发等业务规则由宿主决定。

```go
func (p *myPlugin) Execute(_ context.Context, req plugin.PluginRequest) (plugin.PluginResult, error) {
	if req.IsSchedule() {
		return remind(req.ScheduleID), nil // 到点回调
	}
	if req.Proto >= plugin.ProtoV2 {
		return plugin.PluginResult{
			Reply:     &plugin.Reply{Segments: []plugin.Segment{{Kind: plugin.SegmentKindText, Text: "已预约"}}},
			Schedules: []plugin.ScheduleOp{{Op: plugin.ScheduleOpCreate, ID: "remind:1", FireAt: time.Now().Add(time.Hour).Unix()}},
		}, nil
	}
	// 旧宿主：降级为不提醒
	...
}
```

> Go 虽然有这些强类型常量，但允许把任意字符串强转成 `SegmentKind`/`GroupOp` 等。所以宿主**不要**只依赖类型系统，应调用 `ValidatePluginResult` 或自己做白名单校验（见第 4 节、第 6 节）。

### 3.9 `MarkdownPayload` 与 `KeyboardPayload` —— Markdown 与底部交互按钮（v3）

```go
type MarkdownPayload struct {
	Content      string           // 原生 Markdown 正文（与 TemplateID 互斥二选一）
	TemplateID   string           // 可选：QQ 官方模板 Markdown（custom_template_id），与 Content 互斥二选一
	Params       []MarkdownParam  // 可选：模板参数，仅与 TemplateID 搭配使用
	FallbackText string           // 可选：不支持 Markdown 渲染的平台（如 OneBot）降级纯文本；原生模式下留空由宿主回退到 Content
	Keyboard     *KeyboardPayload // 可选：QQ Markdown 底部交互按钮（仅作用于该 Markdown 消息）
}

type MarkdownParam struct {
	Key    string   // 参数键，非空
	Values []string // 参数值列表，非空且元素均非空
}

type KeyboardPayload struct {
	TemplateID string        // 可选：QQ 官方 keyboard.id，与 Rows 互斥二选一
	Rows       []KeyboardRow // 可选：QQ 官方 keyboard.content.rows（1..5 行），与 TemplateID 互斥二选一
}

type KeyboardRow struct {
	Buttons []KeyboardButton // 1..5 个按钮
}

type KeyboardButton struct {
	ID           string              // 可选：按钮 ID
	Label        string              // 必填：按钮展示文案（render_data.label）
	VisitedLabel string              // 可选：点击后展示文案（留空由宿主回退为 Label）
	Style        KeyboardButtonStyle // 0=KeyboardStyleGray / 1=KeyboardStyleBlue
	Action       KeyboardAction      // 交互动作
}

type KeyboardAction struct {
	Type          KeyboardActionType  // 0=KeyboardActionLink / 1=KeyboardActionCallback / 2=KeyboardActionCommand
	Data          string              // 必填：跳转 URL / 回调数据 / 指令文本
	Enter         bool                // 指令按钮点击后是否直接发送（否则填入输入框）
	Reply         bool                // 指令按钮是否带引用回复
	Permission    *KeyboardPermission // 可选：nil 时宿主默认按「所有人可操作（Type=2）」发送
	UnsupportTips string              // 可选：客户端不支持时的提示文案
}

type KeyboardPermission struct {
	Type           KeyboardPermissionType // 0=SpecifyUsers / 1=Managers / 2=All / 3=SpecifyRoles
	SpecifyUserIDs []string               // Type=0 时必填
	SpecifyRoleIDs []string               // Type=3 时必填
}
```

带底部指令按钮的 Markdown 回复示例：

```go
func (p *myPlugin) Execute(_ context.Context, req plugin.PluginRequest) (plugin.PluginResult, error) {
	if req.Proto >= plugin.ProtoV3 {
		return plugin.PluginResult{
			Reply: &plugin.Reply{
				Segments: []plugin.Segment{{
					Kind: plugin.SegmentKindMarkdown,
					Markdown: &plugin.MarkdownPayload{
						Content:      "# 今日状态\n- 在线：**正常**\n- 延迟：`23ms`",
						FallbackText: "今日状态：在线正常，延迟 23ms",
						Keyboard: &plugin.KeyboardPayload{
							Rows: []plugin.KeyboardRow{{
								Buttons: []plugin.KeyboardButton{{
									ID:    "refresh",
									Label: "刷新状态",
									Style: plugin.KeyboardStyleBlue,
									Action: plugin.KeyboardAction{
										Type:  plugin.KeyboardActionCommand,
										Data:  "/status",
										Enter: true,
									},
								}},
							}},
						},
					},
				}},
			},
		}, nil
	}
	// 旧宿主：降级为纯文本
	return plugin.PluginResult{
		Reply: &plugin.Reply{
			Segments: []plugin.Segment{{Kind: plugin.SegmentKindText, Text: "今日状态：在线正常，延迟 23ms"}},
		},
	}, nil
}
```

---

## 4. 校验插件返回的指令集

`ValidatePluginResult` 做只读的结构校验（枚举合法、必填字段非空），**不是**业务逻辑。业务规则（如禁言时长上限、权限判定）归宿主领域层。

```go
if err := plugin.ValidatePluginResult(res); err != nil {
	log.Println("非法指令集:", err) // 带位置描述，如 actions[0]: 缺少目标用户
}
```

校验项包括：

- 段类型必须是 `text` / `image` / `face` / `at` / `markdown` 之一；
- `reply` 至少要有 1 段；
- `image` 段必须带 `Image` 引用，且 `Source` 合法、`Value` 非空；
- `face` 段的 `Face > 0`；
- 群动作的 `Op` 合法、`Target` 非空；
- `mute` 的 `Duration > 0`；`set_card` 的 `Card` 非空；
- （v2）`at` 段的 `Target` 为 5-12 位纯数字；
- （v2）计划的 `Op` 合法、`ID` 非空且字符合法、`create` 的 `FireAt > 0`；
- （v3）`markdown` 段必须带 `Markdown` 载荷；`Content` 与 `TemplateID`（`TrimSpace` 后）互斥二选一；`Content` 模式下禁止传 `Params`；`TemplateID` 模式下每项 `Param` 的 `Key` 与 `Values` 元素均非空；
- （v3）`Keyboard` 非空时，`TemplateID` 与 `Rows` 互斥二选一；`Rows` 满足 1–5 行且每行 1–5 个按钮；每个按钮 `Label` 与 `Action.Data` 非空、`Style` / `Action.Type` 枚举合法、`KeyboardActionLink` 的 `Data` 必须为 `http://` 或 `https://` 链接；
- （v3）`Permission` 非空时，`Type` 为 0–3 合法枚举；`Type=0` 仅允许填写非空 `SpecifyUserIDs`，`Type=3` 仅允许填写非空 `SpecifyRoleIDs`，`Type=1/2` 不允许填写任何 `Specify*IDs`。

宿主按协议版本兜底时使用 `ValidateForProto(res, proto)`：`proto < ProtoV2` 时额外拒绝 at 段与 `Schedules`，`proto < ProtoV3` 时额外拒绝 markdown 段。

---

## 5. 完整示例

### 5.1 插件端：一个带图片和群管理的综合插件

```go
package main

import (
	"context"
	"strings"

	"github.com/plumebot/plumebot-sdk/plugin"
)

type pingPlugin struct{}

func (p *pingPlugin) Execute(_ context.Context, req plugin.PluginRequest) (plugin.PluginResult, error) {
	name := req.Command + " " + strings.Join(req.Args, " ")

	switch req.Command {
	case "say":
		// 回显 + @ 触发者 + 引用消息
		return plugin.PluginResult{
			Reply: &plugin.Reply{
				Quote:    true,
				At:       "sender",
				Segments: []plugin.Segment{{Kind: plugin.SegmentKindText, Text: name}},
			},
		}, nil

	case "pic":
		// 发一张本地图片
		return plugin.PluginResult{
			Reply: &plugin.Reply{
				Segments: []plugin.Segment{{
					Kind:  plugin.SegmentKindImage,
					Image: &plugin.ImageRef{Source: plugin.ImageSourcePath, Value: "/tmp/cat.png"},
				}},
			},
		}, nil

	case "mute":
		// 禁言触发者 60 秒 + 回复
		return plugin.PluginResult{
			Reply: &plugin.Reply{
				Segments: []plugin.Segment{{Kind: plugin.SegmentKindText, Text: "已禁言"}},
			},
			Actions: []plugin.GroupAction{
				{Op: plugin.GroupOpMute, Target: req.Session.UserID, Duration: 60},
			},
		}, nil
	}

	return plugin.PluginResult{}, nil
}

func main() {
	plugin.Serve(&pingPlugin{})
}
```

### 5.2 宿主端：按命令分发到对应插件进程

```go
package host

import (
	"context"
	"log"

	"github.com/plumebot/plumebot-sdk/plugin"
)

// 每个命令对应一个插件进程。
var be = map[string]string{
	"ping":  "./plugins/ping-plugin.exe",
	"mute":  "./plugins/mod-plugin.exe",
}

func dispatch(ctx context.Context, req plugin.PluginRequest) {
	exe, ok := be[req.Command]
	if !ok {
		return // 没有插件处理这个命令
	}

	client, err := plugin.NewClient(exe)
	if err != nil {
		log.Println("拉起插件失败:", err)
		return
	}
	defer client.Close() // 用完即杀，避免常驻

	res, err := client.Execute(ctx, req)
	if err != nil {
		log.Println("调用插件失败:", err)
		return
	}
	if err := plugin.ValidatePluginResult(res); err != nil {
		log.Println("插件返回非法指令集:", err)
		return
	}

	// 这里把 res.Reply 发给群里，把 res.Actions 执行的群管理动作。
	sendAndApply(req.MessageID, res)
}
```

---

## 6. 工作原理（go-plugin net/rpc 变体）

宿主与插件都 import 本包，但角色不同：

- **插件侧**：`main` 里调用 `Serve(impl)`。`Serve` 启动 go-plugin 服务端并阻塞，直到宿主断开。真实的 `impl` 通过 `RPCServer` 翻译层接收 `net/rpc` 调用。
- **宿主侧**：调用 `NewClient(exePath)` 拉起插件子进程，`Client` 经过 `RPCClient` 翻译层把带 `ctx` 的惯用调用包装成 `net/rpc` 消息。

由于 `net/rpc` 的方法签名是 `(args, *reply) error` 且**不支持 ctx**，SDK 做了两件手工翻译：

1. `RPCServer.Execute`：把 `net/rpc` 调用翻译回真实方法；
2. `RPCClient.Execute`：用 `goroutine + select` 模拟 ctx 超时/取消，宿主侧再用 `defaultCallTimeout`（`30s`）兜底。

### 握手配置

```go
var Handshake = goplugin.HandshakeConfig{
	ProtocolVersion:  1,
	MagicCookieKey:   "PLUMEBOT_PLUGIN",
	MagicCookieValue: "pb1",
}
```

握手是**防误执行非插件程序**的 UX 特性、非安全特性。go-plugin 会把 RPC 服务端注册为固定名 `"pb"`，客户端统一调用 `"pb.Execute"`。

---

## 7. 开发与测试

插件协议包内自带了往返测试（`go-plugin` 的 helper 进程模式）：以 `TestHelperProcess` 作为「插件进程」被测试子进程方式拉起，验证 gob 往返还原。

```bash
go test ./...
```

新增插件实现时，可以仿照 `plugin_test.go`：

```go
// TestHelperProcess 不是普通测试：GO_WANT_HELPER_PROCESS=1 时以插件身份 Serve 并阻塞。
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	Serve(&echoImpl{})
	os.Exit(0)
}
```

---

## 8. 约定与约束

- **多回复**：`PluginResult.Reply` 是**单条回复**（多段混排）。宿主若需要发送多条独立消息，由宿主把多个 `Reply` 分别发送，或由宿主在 sender 层面扩展。
- **协议版本**：`PluginRequest.Proto` 当前为 `3`（`ProtoCurrent`）。新增字段均为追加，gob 按字段名编解码，新旧两端混跑时多出的字段被忽略；插件按 `Proto` 降级即可兼容旧宿主。
- **最小依赖**：第三方插件只需依赖本 module（`plugin` 包），无需 `import` 宿主 internal 包。协议类型经 gob 序列化，类型名 = 包路径 + 类型名，因此**宿主与插件必须引用同一 module 路径**（宿主内 `replace` 到本地目录即可）。
- **超时**：单次调用默认超时 `30s`（`csstats` 类插件需要真实 HTTP 查询 + LLM 点评）。宿主 B-019 的 per-plugin 超时策略后置。调用方传入的 ctx 更紧则优先。
