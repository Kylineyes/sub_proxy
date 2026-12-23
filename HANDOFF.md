# 交接说明

## 当前业务状态

工程已完成首个可交付版本：配置加载、日志、adapter 抓取解析、统一节点模型、编码器、插件链、
状态合并、etag 映射、轮询、GeoIP 标注、用量统计与 HTTP 接口均已实现，构建、静态检查与测试全部通过，
并已用真实订阅完成两种格式的端到端验证。

## 已完成项

- 配置：严格 YAML 解析、字段校验、默认值补齐，示例见 `config.yaml.example`。
- adapter：`justmysocks`、`oneclash` 抓取、v2ray/clash 格式探测、解析、clash 原始字段透传。
- 模型与编码：统一节点模型；协议类型与链接编解码集中于 internal/protocol；v2ray base64 与 clash YAML 编码，内部标记不进入输出。
- 插件：`ip_translate` 翻译、`channels` 展示名；仅 `enhance_extra=1` 时执行，作用于副本。
- 订阅与状态：subscription 聚合 adapter 与插件；按 access_tag 分格式槽位、单源失败保旧、按序合并、clash 去重。
- 映射与接口：etag 精确匹配与 `expired_at` 过滤；`POST /ping`、`GET /nodes` 与错误判定顺序。
- 运维能力：多实例日志与轮转、凭证脱敏、GeoIP 批量查询与 7 天缓存、用量统计。
- 文档：`README.md`、`docs/` 四篇细则、配置示例与翻译表示例。

## 下一步计划

1. 按同一 adapter 契约扩展其他网点类型，并补充对应脱敏样本与测试。
2. 视业务需要增加响应插件，保持全局唯一与顺序执行约束。
3. 部署验证：确认日志目录、上游限流与 GeoIP 配额，观察长期运行稳定性。
4. 按需补充监控指标与告警，不改变现有 `/ping`、`/nodes` 契约。
