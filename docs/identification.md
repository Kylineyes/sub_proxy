# 识别分层

## 1. 层次图

### 1.1 请求处理链路

```mermaid
flowchart LR
    U[用户] --> API[接口层<br/>api]
    API --> BIZ[订阅识别层<br/>subscriptions]
    BIZ -->|读取| STATE[(状态<br/>state)]
    BIZ -->|节点集合| ENC[响应编码器<br/>encoder]
    ENC -->|订阅正文| API
    API -->|响应| U
```

### 1.2 识别与同步链路

```mermaid
flowchart LR
    SCH[调度器] --> AD[来源适配层<br/>adapters]
    AD -->|原始正文| FM[载体识别层<br/>format]
    FM -->|节点记录| PR[协议识别层<br/>protocol]
    PR -->|统一节点| ST[(状态<br/>state)]
```

说明：上图仅示识别顺序与主数据流向，各层解析结果按调用栈逐级返回。

## 2. 层次键

| 层 | Key | 配置对应 | 识别依据 | 输入 | 输出 |
|---|---|---|---|---|---|
| 订阅识别层 | `subscriptions` | `subscriptions`、`mapping` | 请求标识命中的订阅 | 请求标识 | 订阅上下文 |
| 来源适配层 | `adapters` | `adapters[].type` | 配置声明的来源类型 | 来源地址、来源类型 | 原始正文 |
| 载体识别层 | `format` | 无显式配置，由来源层探测 | 正文结构特征 | 原始正文 | 节点记录、格式标记 |
| 协议识别层 | `protocol` | 无显式配置，取自节点数据 | 协议标识或链接前缀 | 单条节点记录 | 统一节点 |
| 响应编码器 | `output.format` | 请求参数 `format`（输出格式） | 请求的输出格式 | 统一节点集合 | 订阅正文 |

辅助组件：`state` 保存聚合结果，`plugin` 对响应副本做可选加工。

## 3. 时序图：用户请求一份订阅

### 3.1 请求路径

```mermaid
sequenceDiagram
    autonumber
    participant U as 用户
    participant A as 接口层 api
    participant B as 订阅层 subscriptions
    participant S as 状态 state
    participant P as 插件链 plugin
    participant E as 编码器 encoder

    U->>A: 请求订阅（标识、输出格式）
    A->>B: 识别订阅
    B->>S: 读取订阅聚合结果
    S-->>B: 统一节点集合
    opt 需要增强
        B->>P: 加工响应副本
        P-->>B: 加工后节点
    end
    B->>E: 按输出格式编码
    E-->>B: 订阅正文
    B-->>A: 订阅正文
    A-->>U: 返回响应
```

### 3.2 数据同步路径（四层识别发生位置）

```mermaid
sequenceDiagram
    autonumber
    participant SCH as 调度器
    participant AD as 来源层 adapters
    participant FM as 载体层 format
    participant PR as 协议层 protocol
    participant ST as 状态 state

    SCH->>AD: 抓取来源
    AD->>FM: 提交原始正文
    FM->>PR: 逐条解析
    PR-->>FM: 统一节点
    FM-->>AD: 节点集合
    AD->>ST: 写入聚合结果
```

## 4. 交互要点

- 第一层的配置载体为 `subscriptions` 与 `mapping`。
- 请求路径只读取状态，不直接访问来源。
- 来源抓取与四层识别由同步任务完成，结果写入状态。
- 编码器按请求的输出格式封装，不改变节点内容。
- 插件链只处理响应副本，不写回状态。