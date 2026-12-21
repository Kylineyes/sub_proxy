# 日志与轮转

## 多实例模型

- `log` 列表每一项对应一个独立的 `slog.Logger` 实例。
- `name: default` 为基准实例，供程序内部默认取用。
- 其他实例按名称取用，不注册为全局 logger，避免不同模块串写。

## 输出形态

- 文件输出为逐行 JSON，便于检索与采集。
- 终端输出为文本格式，便于本地观察。
- 日志目录须提前存在，程序不创建目录；目录缺失时启动报错。

## 轮转口径

- 按文件大小轮转。
- `file_count` 为保留文件总数，`MaxBackups = file_count - 1`。
- `file_size` 单位为字节，换算为轮转阈值 MB 时向上取整。

## 级别映射

- 支持 `off`、`error`、`warn`、`info`、`debug`、`trace`。
- `off` 关闭该实例全部输出。
- `trace` 使用自定义低级别，低于 `debug`。

## 配置示例

```yaml
log:
  - name: default
    path: ./logs
    level: info
    file_count: 7
    file_size: 10485760
```

## 脱敏要求

- 写入日志的错误信息须先经脱敏处理，`service`、`id`、`xid` 等参数值仅保留首尾各 4 位。
- 解析失败不得输出原始行内容，避免泄露密码与 UUID。
