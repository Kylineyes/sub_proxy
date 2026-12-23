# channels 插件

## 用途

根据节点服务标识、Session 中的地理信息和通道配置，生成展示名，并记录节点旧名到新名的映射，供编码阶段修正上游代理组引用。

## 配置

```yaml
plugins:
  - name: channels
    channels:
      - name: s1
        rate: "1x"
        note: GT线路

subscriptions:
  - name: SUBSCRIPTION
    plugins:
      - ip_translate
      - channels
```

## 工作流程

```mermaid
flowchart LR
    A[请求 enhance_extra=1] --> B[channels.Apply]
    B --> C{用量提示节点?}
    C -->|是| D[跳过，保留用量文案]
    C -->|否| E[从节点名提取服务标识]
    E --> F[按服务标识读取 Session.Geo]
    F --> G[查通道表得到费率/备注]
    G --> H[拼接展示名]
    H --> I[写回节点 Name]
    I --> J[Session.AddRename 记录旧名→新名]
    J --> K[编码器按映射修正代理组引用]
```

## 展示名规则

格式：`服务名|国家·城市|费率+系数|通道备注`

| 片段 | 规则 |
|---|---|
| 服务名 | 取节点名最后一个 `@` 后主机首段，再截取尾部 `s+数字`；取不到时回退原值 |
| 所在地 | 国家与城市都有时为 `国家·城市`；域名无位置时为 `域名，地址未知`；IP 无位置时省略 |
| 费率 | 通道命中且 `rate` 非空时输出 `费率+系数` |
| 备注 | 通道命中且 `note` 非空时追加 |

## 行为说明

- 用量提示节点带内部标记，插件跳过，避免覆盖用量文案。
- 改名只作用于响应副本，不写回状态。
- 旧名到新名映射仅用于本次响应，供编码器更新 `proxy-groups` 内的节点引用。
