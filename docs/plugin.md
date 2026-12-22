# 插件开发指南

## 契约

```go
// Context 携带本次请求的上下文。
type Context struct {
    EnhanceExtra bool
    AccessTag    string
    Session      *Session
}

// Plugin 表示一个响应阶段的加工插件。
type Plugin interface {
    Name() string
    Apply(ctx context.Context, pc Context, in []*model.Node) ([]*model.Node, error)
}
```

- `Apply` 的输入与输出均为节点列表；插件只依赖 `model.Node` 中已文档化的字段。
- 注册方式：实现 `plugin.Factory` 并在插件注册表登记名称；配置中的 `name` 必须与注册名一致。

## 请求级 Session

```go
type Session struct {
    // 内部按 server 保存 model.GeoTable 与插件自定义值
}

func NewSession(geo model.GeoTable) *Session
func (s *Session) Geo(server string) (model.GeoInfo, bool)
func (s *Session) SetGeo(server string, info model.GeoInfo)
func (s *Session) Set(key Key, value any)
func (s *Session) Get(key Key) (any, bool)
```

- 每次请求创建一次，仅在该次响应内有效，不写入状态、不参与编码。
- 地理信息按服务器地址索引，插件通过 Session 读取与写回。
- 插件间交换自定义结果使用类型化 `Key`，不使用裸字符串键。

## 执行条件

- 仅在请求参数 `enhance_extra=1` 时进入插件链；否则不执行任何插件。
- 每个插件类型全局唯一：配置数组内 `name` 重复即校验失败。
- 按配置数组顺序串行执行，前一个插件的输出作为后一个插件的输入。
- 作用于节点副本：请求时先复制状态中的节点，插件改写只影响本次响应，不回写状态。
- 单个插件返回错误时记录日志并跳过该插件，响应继续输出，不返回 5xx。

## ip_translate

- 配置：`name: ip_translate`，`file` 指向 JSON 数据文件，缺失即校验失败。
- 数据文件结构：顶层两个对象 `country` 与 `city`，均为英文名到中文名的映射。
- 行为：从 `Session` 读取国家与城市，查表替换为中文后写回；未命中时保留原文并记录 warn 日志。
- 示例数据见仓库根目录 `ip_translate.json`。

## channels

- 配置：`name: channels`，`channels` 列表给出通道名、计费系数与备注。
- 行为：按 `Session` 中的地理信息与服务名生成展示名，格式为 `服务名|国家·城市|费率+系数|通道备注`。
- 缺项省略对应片段；未命中任何通道时仅保留服务名。
- 每次改名通过 `Session.AddRename(old, new)` 记录，供编码阶段修正上游代理组中的节点引用。

## 新增插件步骤

1. 在 `internal/plugin/<名称>` 新建包，实现 `Plugin` 接口与 `Factory` 函数。
2. 在插件注册表中登记名称，确保与配置 `name` 一致。
3. 在 `config.yaml` 的 `plugins` 中按执行顺序追加一项。
4. 补充表驱动测试，覆盖命中、未命中与错误跳过三条路径。
