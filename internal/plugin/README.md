# plugin 框架

响应阶段的加工插件位于本目录。插件只在请求带 `enhance_extra=1` 时执行，按订阅配置的 `plugins` 顺序串行处理节点副本，不写回状态。

## 契约

- 实现 `Plugin` 接口：`Name()` 与 `Apply(ctx, Context, []*model.Node)`。
- `Context.Session` 提供请求级共享数据：地理信息与插件间类型化键值。
- 单个插件返回错误时记录日志并跳过，响应继续输出。
- 插件通过 `Factory` 构造，配置中的 `name` 必须与注册名一致。

## 插件列表

- [iptranslate](iptranslate/README.md)：国家与城市翻译。
- [channels](channels/README.md)：展示名生成与改名映射记录。

通用契约、执行条件与扩展方式见 [docs/plugin.md](../../docs/plugin.md)。
