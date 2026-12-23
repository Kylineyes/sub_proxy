# justmysocks adapter

## 基本信息

- 类型：`justmysocks`
- 用途：抓取单个订阅 URL，自动识别 v2ray 或 clash 载体格式，并解析为统一订阅结构。
- 通用解析与抓取逻辑位于 `internal/adapter/common`，adapter 之间不相互依赖。
- 当前解析能力：`ss`、`vless`；其他协议处理方式见下文。

## 配置

```yaml
adapters:
  - name: JMS_V2RAY
    type: justmysocks
    url: https://HOST/members/getsub.php?service=SERVICE&id=ID
    sync_frequency: 600
    usage: https://HOST/members/getbwcounter.php?service=SERVICE&id=ID
```

## options

当前没有可配置项。

| 字段 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| — | — | — | 暂未定义 adapter 专属参数；填写未知字段会在启动阶段失败。 |

## 流程图

```mermaid
flowchart LR
    A[adapter 配置] --> B[Factory 构造]
    B --> C[Fetch 抓取 URL]
    C --> D{格式探测}
    D -->|base64/URI| E[v2ray 解析]
    D -->|proxies: YAML| F[clash 解析]
    E --> G[统一 Subscription]
    F --> G
    G --> H[写入状态/后续编码]
```

## 解析行为

- v2ray：整体 base64 解码后逐行解析；坏行或未知协议跳过，不中断整批。
- clash：解析 `proxies`、`proxy-groups`、`rules`；未知 `type` 保留为节点协议值，等待后续协议层处理。
- 抓取与解析错误返回给轮询器；轮询器记录失败并保留上一次成功数据。

## 测试

- `parse_test.go`：v2ray/clash 解析、坏行容错、clash 策略解析与往返。
