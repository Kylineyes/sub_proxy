# 协议层说明

## 目标

将节点协议类型与 v2ray 链接的解析、生成集中到 `internal/protocol`，避免 adapter、编码器各自维护
协议分支，新增协议时只需扩展该层。

## 分层

| 层 | 位置 | 职责 |
|---|---|---|
| 协议类型 | `internal/model` 的 `Protocol` | 定义 `ss`、`vless` 常量，节点模型持有该类型 |
| 协议编解码 | `internal/protocol` | 类型归一化、链接解析与生成、编解码器注册表 |
| 站点适配 | `internal/adapter/*` | 仅负责抓取与按行分派，不再包含协议语法细节 |
| 输出编码 | `internal/encode` | 负责订阅级封装（base64、YAML），单链接交给协议层 |

## 核心接口

```go
type Codec interface {
    Protocol() Protocol
    Parse(line string) (*model.Node, error)
    Build(node *model.Node) (string, error)
}
```

- `Register` 拒绝空实现、空协议名与重复注册。
- `ParseLink` 按 `scheme://` 归一化后分派到对应编解码器。
- `BuildLink` 按节点 `Protocol` 生成链接，未知协议返回错误。
- `Normalize` 负责别名与大小写归一化，目前支持 `ss`（含 `shadowsocks`）与 `vless`。
- `Supported` 返回已注册协议列表。

## 现有实现

- `ss.go`：兼容 SIP002 userinfo 与旧式整体 base64 两种写法；生成为无填充 base64。
- `vless.go`：解析 query 参数并映射到 TLS、REALITY、传输层；未识别参数进入 `Raw` 并在生成时按字典序回写。

## 新增协议步骤

1. 在 `model` 中增加协议常量。
2. 在 `protocol` 中增加 `Normalize` 分支。
3. 新建 `xxx.go` 实现 `Codec`，并在 `init` 中注册。
4. 补充解析、生成与往返测试。
5. 若 clash 侧也支持该协议，补充类型映射；clash 输出直接使用节点协议值。

## 边界

- 协议层不依赖 adapter，不感知站点差异；站点特有字段应通过 `Node.Raw` 透传。
- clash 解析遇到未知 `type` 时保留原值，不强行归一化，避免丢失信息。
- 订阅级封装（v2ray 整体 base64、clash YAML 结构）仍由 `internal/encode` 负责。
