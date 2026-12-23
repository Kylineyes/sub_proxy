# oneclash adapter

## 基本信息

- 类型：`oneclash`
- 用途：抓取单个订阅 URL，复用通用 v2ray/clash 解析流程，并支持按协议白名单过滤节点。
- 当前解析能力：`ss`、`vless`；协议层未实现的协议按过滤规则处理。

## 配置

```yaml
adapters:
  - name: ONECLASH
    type: oneclash
    url: https://oss.oneclash.cc/2026/11/20261110.txt
    sync_frequency: 600
    options:
      protocols:
        - ss
        - vless
```

## options

| 字段 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| `protocols` | 字符串数组 | 空 | 协议白名单；为空表示不过滤。仅保留列表中的协议。 |

协议过滤规则：

| 情况 | 行为 | 日志 |
|---|---|---|
| 协议不在 `protocols` 中 | 静默过滤，不进入节点集合 | 无 |
| 协议在 `protocols` 中且当前支持 | 保留并进入后续流程 | 无 |
| 协议在 `protocols` 中但当前不支持 | 跳过，不进入节点集合 | ERROR |
| 未配置 `protocols` 且协议不支持 | 跳过，不进入节点集合 | ERROR |

当前支持协议：`ss`、`vless`。`trojan`、`ssr`、`hysteria`、`anytls` 尚未实现，若未过滤会记录错误日志。

## 流程图

```mermaid
flowchart LR
    A[adapter 配置 options.protocols] --> B[Factory 校验选项]
    B --> C[Fetch 抓取 URL]
    C --> D{格式探测}
    D -->|v2ray| E[逐行解析]
    D -->|clash YAML| F[逐 proxy 解析]
    E --> G{协议通过过滤且受支持?}
    F --> G
    G -->|是| H[加入节点集合]
    G -->|否且未过滤| I[ERROR 日志并跳过]
    G -->|否且已过滤| J[静默跳过]
    H --> K[统一 Subscription]
    K --> L[写入状态/后续编码]
```

## 说明

- `oneclash` 复用 `internal/adapter/common` 的通用订阅格式探测与解析实现；adapter 之间不相互依赖。
- 过滤发生在解析阶段，被过滤协议不会进入状态，也不会参与后续编码。
- 未知的 `options` 字段会在 Factory 构造阶段失败。

## 测试

- `oneclash_test.go`：类型、v2ray/clash 解析、协议白名单与不支持协议日志。
