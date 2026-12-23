# 订阅聚合服务

## 项目简介

本工程是一个用 Go 编写的订阅聚合服务：按配置从多个上游网点抓取订阅，解析为统一节点结构，
按 subscription 组织、以 access_tag 聚合保存，并通过固定 HTTP 接口按请求输出 v2ray 或 clash 格式的订阅正文。
服务支持可插拔的响应加工插件，用于国家城市翻译与展示名生成。

## 已实现与计划中功能

### 已实现

- 配置加载与校验：YAML 严格解析、字段约束检查、默认值补齐。
- 网点 adapter：`justmysocks`、`oneclash` 抓取、v2ray/clash 格式探测与统一解析；参数与流程图见各 adapter 目录 README。
- 统一数据模型：订阅、节点与可选字段的指针表达，clash 原始字段透传。
- 编码输出：v2ray base64 与 clash YAML，保留上游 clash 代理组与规则。
- 响应插件：`ip_translate` 国家城市翻译、`channels` 展示名生成，并同步代理组内节点引用。
- 状态与轮询：按 access_tag 分格式合并、单源失败保旧、周期刷新。
- 映射与接口：etag 校验、`POST /ping`、`GET /nodes`、优雅退出。
- 运维能力：多实例日志与轮转、凭证脱敏、GeoIP 缓存、用量统计。
- 部署：Linux systemd 本地部署脚本，支持 install、start、stop、restart、status 等操作。 

### 计划中

- 按同一契约扩展更多网点 adapter。
- 按需增加新的响应插件与监控指标。

## 技术栈

- 语言：Go 1.22+
- HTTP：标准库 `net/http`
- 配置：`gopkg.in/yaml.v3`
- 日志：标准库 `log/slog` 与 `gopkg.in/natefinch/lumberjack.v2`

## 构建教程

```bash
go build ./...
go vet ./...
go test ./...
go build -o bin/sub_proxy ./cmd/sub_proxy
```

模块依赖下载如遇校验服务受限，可先设置 `GOSUMDB=off` 再执行构建。

## 快速起步

1. 准备配置：复制 `config.yaml.example` 为 `config.yaml`，替换其中全部占位符。
2. 创建日志目录：`log[].path` 指向的目录须提前存在，程序不会自动创建。
3. 启动服务：`./bin/sub_proxy -config config.yaml`。
4. 健康检查：`curl -X POST http://127.0.0.1:20010/ping`，应返回 `{"data":"pong"}`。
5. 拉取订阅：`curl "http://127.0.0.1:20010/nodes?etag=ETAG&format=v2ray&enhance_extra=1"`。

## Linux systemd 本地部署

脚本在工程目录内构建并注册服务，不复制到 `/opt`：

```bash
chmod +x scripts/sub_proxy-service.sh
sudo ./scripts/sub_proxy-service.sh install

./scripts/sub_proxy-service.sh status
./scripts/sub_proxy-service.sh restart
./scripts/sub_proxy-service.sh stop
./scripts/sub_proxy-service.sh start
```

普通用户可使用 `SYSTEMD_SCOPE=user ./scripts/sub_proxy-service.sh install`。
详细说明见 [docs/systemd.md](docs/systemd.md)。

## 目录结构

```text
cmd/sub_proxy/                  程序入口，装配依赖并启动服务
internal/config/                配置结构、加载与校验
internal/model/                 统一订阅与节点模型
internal/protocol/              协议类型与链接编解码
internal/adapter/               adapter 契约与注册表
internal/adapter/common/        adapter 共用的抓取与解析工具
internal/adapter/builtin/       内置 adapter 集中注册入口
internal/adapter/justmysocks/   首批网点实现（抓取、格式探测、解析）
internal/adapter/oneclash/      oneclash 网点实现（复用通用解析）
internal/plugin/                plugin 契约与注册表
internal/plugin/iptranslate/    国家城市翻译插件
internal/plugin/channels/       通道改名插件
internal/encode/                v2ray 与 clash 编码器
internal/geo/                   GeoIP 标注与缓存
internal/state/                 按 access_tag 的状态存储
internal/mapping/               etag 映射解析
internal/poller/                轮询调度
internal/server/                HTTP 路由与处理器
internal/logger/                多命名日志与轮转
internal/mask/                  凭证脱敏
scripts/                        Linux systemd 部署脚本
testdata/                       脱敏后的固定样本
docs/                           技术细则文档
```