# 配置说明

## 加载与校验口径

- 配置文件为 YAML，启动时读取并解析；解析开启严格模式，出现未定义字段直接报错。
- 解析完成后先补齐默认值，再执行校验；校验返回首个错误，并在错误信息中指明具体字段。
- 校验失败时进程启动失败并输出明确原因，不进入服务阶段。

## 顶层字段

- `host`（字符串）：监听地址，可为空，为空时监听全部网卡。
- `port`（整数）：监听端口，取值 1..65535，为 0 视为非法。
- `adapters`、`subscriptions`、`plugins`、`mapping`、`geoip`、`log`：见下文各节说明。

## adapters（网点实例）

- `name`：实例名，非空且全局唯一。
- `type`：adapter 类型，非空；启动时须在 adapter 注册表中存在，否则启动失败。
- `url`：订阅地址，必须是 https 且包含主机名。
- `sync_frequency`：轮询周期（秒），无符号整数，0 表示不轮询。
- `usage`：用量统计地址，可空；非空时必须是 https，且同一 access_tag 下最多配置一处。
- `options`：adapter 专属参数，可空；各 adapter 自行定义并严格校验字段，未知字段启动失败。
  `oneclash` 支持 `protocols` 白名单，仅保留列出的协议；被过滤的协议不报错，
  未过滤但协议层不支持的协议记录错误日志。
- `adapters` 列表不能为空。
- 每个 adapter 必须且只能被一个 subscription 引用。

## subscriptions（订阅）

- `name`：订阅名，非空且全局唯一，供 mapping 引用。
- `access_tag`：聚合标识，非空；相同 access_tag 的 adapter 数据合并为同一状态。
- `adapters`：adapter 名称列表，非空，元素须存在且不可重复；同一 adapter 不得被多个订阅引用。
- `plugins`：插件名称列表，可为空；元素须在 plugins 中存在且不可重复，列表顺序即该订阅的插件执行顺序。
- 两个及以上 etag 可映射到同一 subscription，各自维护独立的 `expired_at`。

## plugins（响应插件）

- `name`：插件名，非空且全局唯一；数组顺序即执行顺序。
- `file`：`ip_translate` 专用，数据文件路径，非空。
- `channels`：`channels` 专用列表；每项含 `name`（非空且本插件内唯一）、
  `rate`（费率，即计费系数，可空）、`note`（通道备注，可空）。
- 插件名须在插件注册表中存在，否则启动失败。
- 插件是否生效由 subscription 的 `plugins` 列表决定；未被子订阅引用的插件不会执行。

## mapping（etag 映射）

- 可为空列表。
- `etag`、`subscription`：均非空；`subscription` 必须指向已定义的订阅。
- `expired_at`：必填，支持 `YYYY-MM-DD` 与 `YYYY-MM-DD HH:mm:ss` 两种格式，按本地时区解析；
  仅写日期时按当日 23:59:59 计。
- etag 仅做精确匹配，未命中返回 404；不再做结构解析与有效期窗口推导。

## geoip（地理标注）

- `endpoint`：批量查询地址，默认 `http://ip-api.com/batch`。
- `batch_size`：每批节点数，小于等于 0 时取 100。
- `batch_interval_seconds`：批间等待秒数，小于 0 时取 0。
- `cache_ttl_hours`：缓存有效期（小时），小于等于 0 时取 168。

## log（日志实例）

- 列表非空。
- `name`：非空且唯一；`default` 作为基准实例。
- `path`：日志目录，非空，须提前存在，程序不创建目录。
- `level`：取 `off`、`error`、`warn`、`info`、`debug`、`trace`。
- `file_count`：保留文件总数，须大于 0。
- `file_size`：单文件字节上限，须大于 0。

## 常见校验错误

- `port 必须在 1..65535 之间`
- `adapters 名称重复: NAME`
- `adapters[NAME].url 非法: 必须使用 https`
- `subscriptions[NAME] 引用了不存在的 adapter: NAME`
- `adapter NAME 同时被 A 与 B 引用`
- `adapter NAME 未被任何 subscription 引用`
- `subscriptions[NAME] 引用了不存在的 plugin: NAME`
- `access_tag TAG 的 usage 重复配置: A 与 B`
- `plugins 名称重复: NAME`
- `mapping[ETAG] 引用了不存在的 subscription: NAME`
- `mapping[0] 的 expired_at 格式非法: VALUE`
- `log[NAME].level 非法: VALUE`

## 配置样例

完整字段样例见仓库根目录 `config.yaml.example`，其中全部取值均为占位符。
