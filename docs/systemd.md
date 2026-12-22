# Linux systemd 部署

## 目标

在 Linux 上将本服务注册为 systemd 服务，二进制保留在工程目录 `bin/`，不复制到 `/opt` 或其他目录。

## 前提

- Linux + systemd
- Go 工具链（安装时会执行构建）
- 已准备 `config.yaml`，且日志目录 `logs/` 可由运行用户写入

## 安装

```bash
chmod +x scripts/sub_proxy-service.sh

# root：system 级服务
sudo ./scripts/sub_proxy-service.sh install

# 普通用户：user 级服务
SYSTEMD_SCOPE=user ./scripts/sub_proxy-service.sh install
```

安装动作：

1. 执行 `go build -trimpath -ldflags="-s -w" -o bin/sub_proxy ./cmd/sub_proxy`；
2. 生成 unit，`WorkingDirectory` 指向工程目录；
3. 执行 `daemon-reload`、`enable --now`；
4. 输出服务状态。

## 常用命令

```bash
./scripts/sub_proxy-service.sh start
./scripts/sub_proxy-service.sh stop
./scripts/sub_proxy-service.sh restart
./scripts/sub_proxy-service.sh status
./scripts/sub_proxy-service.sh logs
./scripts/sub_proxy-service.sh enable
./scripts/sub_proxy-service.sh disable
./scripts/sub_proxy-service.sh build
./scripts/sub_proxy-service.sh run
```

命令均按当前 `SYSTEMD_SCOPE` 执行；system 级非 root 用户会自动使用 `sudo` 调用 systemctl。

## 自定义

| 变量 | 默认值 | 说明 |
|---|---|---|
| `SERVICE_NAME` | `sub_proxy` | 服务名 |
| `PROJECT_DIR` | 脚本上级目录 | 工程目录 |
| `CONFIG_FILE` | `$PROJECT_DIR/config.yaml` | 配置文件 |
| `SYSTEMD_SCOPE` | root 为 `system`，其他为 `user` | unit 安装位置 |
| `SERVICE_USER` | 当前用户 | system 级服务运行用户 |
| `SERVICE_GROUP` | 当前用户组 | system 级服务运行组 |

## unit 内容

- `WorkingDirectory` 为工程目录；
- `ExecStart` 为 `$PROJECT_DIR/bin/sub_proxy -config $PROJECT_DIR/config.yaml`；
- `Restart=on-failure`，`RestartSec=5`；
- user 级 unit 位于 `~/.config/systemd/user`，system 级位于 `/etc/systemd/system`。

## 卸载

```bash
sudo ./scripts/sub_proxy-service.sh uninstall
# 或 SYSTEMD_SCOPE=user ./scripts/sub_proxy-service.sh uninstall
```

只移除 unit 并停止服务，不删除工程目录、配置与二进制。

## 注意

- user 级服务开机自启通常需要 `loginctl enable-linger <user>`。
- 服务以 `SERVICE_USER` 运行时，必须对该工程目录和 `logs/` 有读写权限。
- 修改 `config.yaml` 后执行 `restart` 生效。
