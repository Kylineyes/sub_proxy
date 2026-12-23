# iptranslate 插件

## 用途

按 `ip_translate.json` 中的国家与城市映射，将 `Session` 内的英文地理信息替换为中文，供后续 `channels` 插件生成展示名。

## 配置

```yaml
plugins:
  - name: ip_translate
    file: ./ip_translate.json

subscriptions:
  - name: SUBSCRIPTION
    plugins:
      - ip_translate
      - channels
```

## 数据文件

```json
{
  "country": { "United States": "美国" },
  "city": { "Los Angeles": "洛杉矶" }
}
```

文件缺失、JSON 非法或 `file` 为空时启动失败。

## 工作流程

```mermaid
flowchart LR
    A[请求 enhance_extra=1] --> B[创建 plugin.Session]
    B --> C[iptranslate.Apply]
    C --> D[按节点服务标识读取 Session.Geo]
    D --> E{翻译表命中?}
    E -->|命中| F[替换国家/城市为中文]
    E -->|未命中| G[保留英文并写 warn 日志]
    F --> H[写回 Session.Geo]
    G --> H
    H --> I[交给后续插件/编码器]
```

## 行为说明

- 每个服务器标识只处理一次，避免同一服务器多个节点重复翻译与告警。
- 不修改节点名称、连接参数或状态；只修改请求级 Session。
- 未命中日志包含 `target=translate`，便于筛选补表。
