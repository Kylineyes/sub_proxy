# 工程重构计划：jms_proxy → Go

## 1. 背景与目标

本工程为 `jms_proxy` 的重构实现，采用 Go 语言重新编写，目标是保留其对外可用的订阅聚合能力与关键行为语义，
同时以「网点 adapter + 可插拔 plugin」的结构提升可扩展性。原工程来源信息仅记录于本地未跟踪文件，不进入远端仓库。

目标：

- 以 Go 实现可构建、可运行、可测试的完整工程。
- 不同网点以独立 adapter 目录承载，各自实现解析规则，输出统一订阅结构。
- 统一结构中缺失字段以指针表达，不以零值代替缺失。
- plugin 以有序链形式在响应阶段执行，用于翻译与改名。
- 保留原工程日志、映射、轮询、失败保旧等核心语义。

## 2. 范围

纳入范围：

- `GET /ping`、`GET /nodes` 两个接口，路径、参数、响应类型与错误判定顺序保持不变。
- 配置加载与校验、日志、状态管理、轮询、GeoIP 查询、用量统计、编码输出。
- 首批 adapter：`justmysocks` 站点族；`oneclash` 适配器复用通用 v2ray/clash 解析。
- 两个 plugin：`ip_translate`、`channels`。

不纳入范围：

- `/generate_code` 路由及其 `verify_code` 校验、`err_code` 1001/1002/1003 语义、etag 生成逻辑，整体删除。
- 旧 `config.yaml`（`subscription` 结构）的自动兼容；仅提供迁移对照。
- 其他网点 adapter，待契约验证后按同一接口扩展。

## 3. 已决设计决策

| 编号 | 决策 | 结论 |
|---|---|---|
| D1 | 技术栈 | Go 1.22+，标准库 `net/http`，依赖仅限配置解析、日志轮转、YAML 处理 |
| D2 | 接口兼容 | 保留 `/ping`、`/nodes`；删除 `/generate_code` |
| D3 | adapter 粒度 | 一个实例绑定一个 URL，多域名写多项配置 |
| D4 | 格式识别 | adapter 按响应内容探测 v2ray/clash，配置不声明 `format` |
| D5 | 统一结构 | `Subscription` 为 adapter 唯一输出，也是 plugin 唯一输入输出 |
| D6 | 缺失表达 | 可选字段一律使用指针，区分「缺失」与「零值」 |
| D7 | 节点模型 | 以 Clash 代理语义为规范字段，额外保留 `raw` 原样透传 |
| D8 | plugin 唯一性 | 每个 plugin 类型全局仅出现一次，顺序取顶层数组顺序 |
| D9 | plugin 执行 | 仅在 `enhance_extra=1` 的响应阶段执行，作用于状态副本 |
| D10 | 数据来源 | 普通请求从状态读取合并结果，轮询独立刷新 |
| D11 | 失败语义 | 单源失败保留旧值，用量失败独立，全部源失败才标记实例异常 |
| D12 | 日志 | `log/slog` + `lumberjack`，按名多实例，文件 JSON、终端文本 |

## 4. 总体架构与数据流

```
配置加载与校验 → 日志初始化 → GeoIP 客户端 → adapter 注册表 → plugin 注册表
        ↓
轮询（每 adapter 实例一个 goroutine）
  adapter.Fetch(url) → adapter.Parse(body) → Subscription
  → GeoIP 标注（入库前） → 写入状态槽位（失败保旧）
        ↓
HTTP 请求 GET /nodes
  mapping 校验 etag → 读取状态合并结果
  → 若 enhance_extra=1：复制节点 → plugin 链按序执行
  → encoder 输出 v2ray base64 / clash YAML（text/plain）
```

## 5. 目录结构

```
cmd/sub_proxy/main.go            程序入口，装配依赖并启动服务
internal/config/                 配置结构、加载、校验
internal/model/                  Subscription、Node 及可选字段类型
internal/adapter/                adapter 接口、注册表
internal/adapter/common/         共用抓取与解析工具
internal/adapter/justmysocks/    首批网点实现（抓取、格式探测、解析）
internal/plugin/                 plugin 接口、注册表、执行器
internal/plugin/iptranslate/     翻译 plugin
internal/plugin/channels/        通道改名 plugin
internal/encode/                 v2ray 与 clash 编码器
internal/geo/                    GeoIP 客户端与 7 天缓存
internal/state/                  按 access_tag 的状态与并发控制
internal/mapping/                etag 精确映射与过期过滤
internal/poller/                 轮询调度与同步
internal/server/                 HTTP 路由与处理器
internal/logger/                 多命名 logger 与轮转
internal/mask/                   凭证脱敏
testdata/                        脱敏后的固定样本
docs/                            技术细则文档
config.yaml.example              配置示例（不含真实凭证）
README.md                       项目说明
HANDOFF.md                      交接状态
```

## 6. 配置模型

```yaml
host: 0.0.0.0
port: 20010

adapters:
  - name: jms_v2ray            # 实例名，唯一
    type: justmysocks          # adapter 类型
    url: https://HOST/members/getsub.php?service=SERVICE&id=ID
    sync_frequency: 600        # 秒，0 表示不更新
    usage: https://HOST/members/getbwcounter.php?service=SERVICE&id=ID

subscriptions:
  - name: sub_jms_v1           # 订阅名，唯一
    access_tag: jms_v1         # 状态聚合标识
    adapters:                  # adapter 名称列表
      - jms_v2ray
    plugins:                   # 插件名称列表，顺序即执行顺序
      - ip_translate
      - channels

plugins:
  - name: ip_translate
    file: ./ip_translate.json
  - name: channels
    channels:
      - name: s1
        rate: "1x"        # 费率
        note: CHANNEL_NOTE

mapping:
  - etag: ETAG
    subscription: sub_jms_v1
    expired_at: "2099-12-31 23:59:59"

geoip:
  endpoint: http://ip-api.com/batch
  batch_size: 100
  batch_interval_seconds: 4
  cache_ttl_hours: 168

log:
  - name: default
    path: ./logs
    level: info
    file_count: 7
    file_size: 10485760
```

字段约束：

- `adapters[].name` 非空且唯一；`type` 必须已注册；`url` 必须为 https 且含主体。
- `sync_frequency` 为非负整数；`usage` 可空。
- `subscriptions[].name` 非空且唯一；`access_tag` 非空；`adapters` 非空且元素存在、不重复；每个 adapter 只属于一个订阅。
- `subscriptions[].plugins` 元素须在 `plugins` 中存在且不重复；未引用插件不执行。
- 同一 `access_tag` 下 `usage` 最多配置一处；多个 etag 可指向同一 subscription，过期时间各自独立。
- `plugins` 每项 `name` 全局唯一，定义与订阅解耦。
- `log` 非空，`name` 唯一，`level` 取 `off/error/warn/info/debug/trace`，`file_count`、`file_size` 为正整数。
- `mapping` 必填可为空；`expired_at` 支持 `YYYY-MM-DD[ HH:mm:ss]`，仅日期按当日 23:59:59 计。

## 7. 数据模型

```go
type Format string // "v2ray" | "clash"

type Subscription struct {
    Adapter   string
    AccessTag string
    FetchedAt time.Time
    Format    Format
    Nodes     []*Node
    Usage     *Usage
}

type Node struct {
    Name        string
    Protocol    Protocol    // ss / vless，定义于 model
    Server      string
    Port        uint16
    Credentials Credentials // Cipher、Password、UUID 均为 *string
    Transport   *Transport  // Type、Header
    TLS         *TLSConfig  // Enabled、SNI、Fingerprint、Reality
    Flow        *string
    UDP         *bool
    Raw         map[string]any // clash 原始字段透传
    Source      string      // adapter 实例名
}

type GeoTable map[string]GeoInfo // 按服务器地址索引，保存在状态中
```

规则：

- 未出现的字段保持 `nil`，编码时不输出；`Raw` 中与规范字段同名的键以规范字段为准。
- `Geo` 仅用于展示名生成，不进入 v2ray 链接或 clash 代理字段。

## 8. Adapter 契约

```go
type Adapter interface {
    Type() string
    Fetch(ctx context.Context, url string) (string, error)
    Parse(body string) (*model.Subscription, error)
}
```

- 注册表按 `type` 查找实现，配置校验阶段即完成类型存在性检查。
- `Parse` 内部探测格式：整体 base64 且逐行 URI 判为 v2ray；含 `proxies:` 顶层键判为 clash。
- v2ray 解析保留原语义：自动补 padding、容忍空白、逐行容错并统计跳过数、坏行不整批失败。
- clash 解析保留 `raw`，并按原工程去重规则：同名同址丢弃、同名一域名一 IP 保留 IP、同名同类加序号后缀。

## 9. Plugin 契约

```go
type Context struct {
    EnhanceExtra bool
    AccessTag    string
    Session      *Session // 请求级插件共享数据
}

type Plugin interface {
    Name() string
    Apply(ctx context.Context, pc Context, in []*model.Node) ([]*model.Node, error)
}
```

- 执行条件：仅当 `enhance_extra=1`；否则不进入 plugin 链。
- 作用于节点副本，不回写状态。
- 顺序按 subscription 的 `plugins` 列表；单个 plugin 返回错误时记录日志并跳过，响应继续输出，不返回 5xx。
- `ip_translate`：从 `Session` 读取国家与城市，按 `ip_translate.json` 替换为中文，未命中原样保留并记 warn。
- `channels`：按 `Session` 中的地理信息与服务名生成展示名，格式为 `服务名|国家·城市|费率+系数|通道备注`，
  并把旧名到新名的映射写入 `Session`。

## 10. 编码与输出

- v2ray：整体标准 base64（含 `=` 填充）；ss 单节点用无填充 base64，fragment 原样；vless 按固定参数序输出，未知参数按字典序追加，值与名称做百分号编码。
- clash：输出 `proxies`；保留上游 `proxy-groups` 与 `rules`，组内节点引用按 `Session` 改名映射替换；
  无上游组时回退为 `PROXY` 选择组与 `MATCH,PROXY`；不同来源的 MATCH 目标冲突时报错。
- 两种输出均为 `text/plain`。

## 11. HTTP 接口契约

| 方法与路径 | 参数 | 成功 | 失败 |
|---|---|---|---|
| POST /ping | 无 | 200 JSON `{"data":"pong"}` | — |
| GET /nodes | `etag`、`format`（旧参数 `protocol` 作为兼容别名）、`enhance_extra` | 200 `text/plain` | 见下 |

`/nodes` 判定顺序：`format` 缺失或非 `v2ray`/`clash` 返回 404；`format` 优先，未提供时回退读取旧参数 `protocol` → `etag` 缺失或为空返回 400 → 映射未命中返回 404 → 状态缺失或对应格式无数据返回 404。

## 12. 状态与并发

- `map[access_tag]*State`，每个 `access_tag` 一把读写锁；adapter 通过所属 subscription 解析 access_tag，每个 adapter 实例一个写者，多请求并发读。
- `State` 按格式保存两条合并列表（v2ray 节点、clash 代理），按配置顺序拼接；单源失败仅更新错误字段，不动数据。
- `State` 另存最近同步时间、最近错误、用量数据；不保存原始链接与凭证。

## 13. GeoIP 与翻译

- 入库前只对 IP 字面量查询；域名地址不写入地理信息表。
- 进程级缓存 7 天，仅缓存成功结果；按 `batch_size` 分批，批间等待 `batch_interval_seconds`。
- 任一批失败整轮不标注，仅 warn，不标记订阅失败。
- 英文国家/城市写入状态中的 `model.GeoTable`，同时按服务标识建立索引，域名节点复用同标识 IP 的结果；
  请求时复制到插件 Session，中文替换由 `ip_translate` 完成。

## 14. 用量监控

- 由 adapter 实例的 `usage` 字段启用；抓取 `getbwcounter.php` 后解析为用量记录写入状态，失败独立处理，不影响订阅错误字段。
- 仅在 `enhance_extra=1` 时，复制最后一个节点、替换名称为流量文案后追加至末尾；文案格式与原工程一致，GiB 保留两位小数。
- plugin 链可对该流量节点继续改写。

## 15. 日志

- 每个配置项一个独立 `slog.Logger`；`name=default` 之外的实例按名取用，不注册为全局。
- 文件输出 JSON 逐行，终端输出文本；目录须预先存在，程序不创建。
- 轮转按大小，`MaxBackups = file_count - 1`；`file_size` 换算为 MB 时向上取整。
- 级别映射：`off` 关闭输出，`trace` 使用自定义低级别。

## 16. 错误处理与脱敏

- 所有错误信息经 `mask` 处理，`service`、`id`、`xid` 等参数值仅保留首尾 4 位。
- 解析坏行不输出行内容，避免泄露密码与 UUID。
- 配置错误在启动阶段直接失败并输出明确原因。

## 17. 测试与验收

每个里程碑验收命令：

```
go build ./...
go vet ./...
gofmt -l .            # 必须无输出
go test ./...         # 全绿
```

测试要求：

- 解析与编码使用表驱动测试，样本置于 `testdata/`，凭证字段一律替换为占位值。
- 网络、GeoIP、用量抓取通过接口注入替身，不依赖真实上游。
- `/nodes` 使用 `httptest` 覆盖全部错误码顺序与 `enhance_extra` 分支。
- 单文件不超过 300 行，超出需在计划评审中说明原因。

## 18. 里程碑与分支

| 里程碑 | 内容 | 验收 |
|---|---|---|
| M1 | 模块骨架、配置加载与校验、日志、脱敏 | 示例配置可加载，非法配置有明确报错，构建与测试通过 |
| M2 | 节点模型、`justmysocks` adapter、v2ray/clash 编码器 | 四份本地样本解析正确，编码往返一致，表驱动测试全绿 |
| M3 | plugin 注册表、`ip_translate`、`channels` | enhance 场景展示名与翻译符合规则，未命中回退正确 |
| M4 | 状态、映射、轮询、HTTP 服务 | 路由与错误顺序测试覆盖，并发同步与失败保旧验证通过 |
| M5 | 端到端联调、README、HANDOFF、配置迁移对照 | 全量测试通过，真实 URL 手工验证两种格式输出 |

每个里程碑使用独立分支，前缀取 `feat`、`fix`、`refactor`、`docs`、`chore`，斜杠后接英文与下划线主旨；验收通过后合并。

## 19. 文档交付

- `README.md`：项目简介、已实现与计划功能、技术栈、构建教程、快速起步、目录结构。
- `HANDOFF.md`：当前业务状态、已完成项、下一步计划；不描述历史阶段。
- `docs/`：配置字段说明、编码规则、plugin 开发指南、日志与轮转说明。
- `LOCAL_NOTES.md`：仅本地记录本工程与 `jms_proxy` 的重构关系，纳入 `.git/info/exclude`，不提交远端。
- 本地临时解析产物 `local_*`（四份订阅样本与结构样张）保留在根目录，已由 `.gitignore` 排除。

## 20. 风险与对策

| 风险 | 对策 |
|---|---|
| 编码字节级差异导致客户端不识别 | 以原工程输出为基准做往返比对，覆盖 ss 无填充与 vless 参数序 |
| clash `raw` 透传丢失字段 | 保留原始映射，规范字段优先；以真实样本做快照测试 |
| ip-api 免费额度不足 | 7 天缓存 + 分批限速 + endpoint 可配置 |
| 日志轮转语义偏差 | 以 `MaxBackups = file_count - 1` 与 MB 向上取整固定口径，测试覆盖保留份数 |
| etag 匹配口径 | 仅做配置态精确匹配与 `expired_at` 过滤，配固定用例 |
| 多实例同 `access_tag` 的用量冲突 | 配置校验阶段拒绝重复配置 |

## 21. 已确认事项

1. `usage` 在同一 `access_tag` 下仅允许配置一处，重复配置在校验阶段报错。
2. 同一 `access_tag` 下多个同格式实例按 `adapters` 数组顺序依次合并。
3. 某格式无任何成功数据时，`/nodes` 返回 404。
4. 用量节点在插件链之前生成并标记，插件可对其二次改写，内部标记不进入编码输出。