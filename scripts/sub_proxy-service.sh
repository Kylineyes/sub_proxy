#!/usr/bin/env bash
# 本地 systemd 部署脚本：在工程目录内构建并注册服务，不复制到 /opt。
# 用法：sudo ./scripts/sub_proxy-service.sh install   # 或普通用户 SYSTEMD_SCOPE=user
set -euo pipefail

SERVICE_NAME="${SERVICE_NAME:-sub_proxy}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="${PROJECT_DIR:-$(cd "${SCRIPT_DIR}/.." && pwd)}"
BINARY="${BINARY:-$PROJECT_DIR/bin/sub_proxy}"
CONFIG_FILE="${CONFIG_FILE:-$PROJECT_DIR/config.yaml}"
SERVICE_USER="${SERVICE_USER:-$(id -un 2>/dev/null || whoami)}"
SERVICE_GROUP="${SERVICE_GROUP:-$(id -gn 2>/dev/null || id -un 2>/dev/null || whoami)}"

# 默认：root 使用 system 级，普通用户使用 user 级；均可通过 SYSTEMD_SCOPE 覆盖。
if [[ -z "${SYSTEMD_SCOPE:-}" ]]; then
    if [[ "$(id -u)" -eq 0 ]]; then
        SYSTEMD_SCOPE=system
    else
        SYSTEMD_SCOPE=user
    fi
fi

if [[ "$SYSTEMD_SCOPE" == "user" ]]; then
    UNIT_DIR="$HOME/.config/systemd/user"
    SYSTEMCTL=(systemctl --user)
    SUDO=()
    WANTED_BY="default.target"
else
    UNIT_DIR="/etc/systemd/system"
    SYSTEMCTL=(systemctl)
    WANTED_BY="multi-user.target"
    if [[ "$(id -u)" -eq 0 ]]; then
        SUDO=()
    else
        SUDO=(sudo)
    fi
fi
UNIT_PATH="$UNIT_DIR/${SERVICE_NAME}.service"

log() { printf '%s\n' "$*"; }
die() { printf '错误: %s\n' "$*" >&2; exit 1; }
need_linux() { [[ "$(uname -s)" == "Linux" ]] || die "本脚本仅支持 Linux。"; }
need_go() { command -v go >/dev/null 2>&1 || die "未找到 go，请先安装 Go 工具链。"; }
need_systemctl() { command -v systemctl >/dev/null 2>&1 || die "未找到 systemctl。"; }

run_root() {
    if (( ${#SUDO[@]} )); then
        "${SUDO[@]}" "$@"
    else
        "$@"
    fi
}

run_systemctl() {
    run_root "${SYSTEMCTL[@]}" "$@"
}

build_binary() {
    need_go
    log "构建: $BINARY"
    mkdir -p "$PROJECT_DIR/bin" "$PROJECT_DIR/logs"
    (cd "$PROJECT_DIR" && go build -trimpath -ldflags="-s -w" -o "$BINARY" ./cmd/sub_proxy)
    log "构建完成。"
}

unit_content() {
    cat <<EOF
[Unit]
Description=sub_proxy subscription aggregation service
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=$PROJECT_DIR
ExecStart=$BINARY -config $CONFIG_FILE
Restart=on-failure
RestartSec=5
LimitNOFILE=65536
EOF
    if [[ "$SYSTEMD_SCOPE" == "system" ]]; then
        cat <<EOF
User=$SERVICE_USER
Group=$SERVICE_GROUP
EOF
    fi
    cat <<EOF

[Install]
WantedBy=$WANTED_BY
EOF
}

install_service() {
    need_linux
    need_systemctl
    [[ -f "$CONFIG_FILE" ]] || die "未找到配置文件: $CONFIG_FILE（请先准备 config.yaml）"
    build_binary
    log "写入 unit: $UNIT_PATH"
    if [[ "$SYSTEMD_SCOPE" == "system" ]]; then
        unit_content | run_root tee "$UNIT_PATH" >/dev/null
        run_root chmod 0644 "$UNIT_PATH"
    else
        mkdir -p "$UNIT_DIR"
        unit_content >"$UNIT_PATH"
        chmod 0644 "$UNIT_PATH"
    fi
    run_systemctl daemon-reload
    run_systemctl enable --now "$SERVICE_NAME"
    log "已安装并启动 $SERVICE_NAME（$SYSTEMD_SCOPE 级）。"
    run_systemctl status "$SERVICE_NAME" --no-pager || true
}

uninstall_service() {
    need_systemctl
    run_systemctl disable --now "$SERVICE_NAME" || true
    log "移除 unit: $UNIT_PATH"
    if [[ "$SYSTEMD_SCOPE" == "system" ]]; then
        run_root rm -f "$UNIT_PATH"
    else
        rm -f "$UNIT_PATH"
    fi
    run_systemctl daemon-reload || true
    log "已卸载 systemd 配置；工程目录与二进制未删除。"
}

usage() {
    cat <<EOF
用法: $0 <命令>

命令:
  install      构建 bin/sub_proxy 并安装、启用、启动 systemd 服务
  uninstall    停止、禁用并移除 unit（不删除工程文件）
  build        仅构建 bin/sub_proxy
  start        启动服务
  stop         停止服务
  restart      重启服务
  status       查看服务状态
  enable       设置开机启动
  disable      取消开机启动
  logs         查看并跟随服务日志
  run          前台运行（不经过 systemd）
  help         显示帮助

环境变量:
  SERVICE_NAME   服务名，默认 sub_proxy
  PROJECT_DIR    工程目录，默认脚本上级目录
  CONFIG_FILE    配置文件，默认 $PROJECT_DIR/config.yaml
  SYSTEMD_SCOPE  user 或 system；root 默认 system，普通用户默认 user
  SERVICE_USER   system 级运行用户，默认当前用户
  SERVICE_GROUP  system 级运行组，默认当前用户组

说明:
  - 二进制始终位于工程目录 bin/ 下，不会复制到 /opt。
  - user 级 unit 位于 ~/.config/systemd/user，system 级位于 /etc/systemd/system。
EOF
}

[[ $# -ge 1 ]] || { usage; exit 1; }
case "$1" in
    install) need_linux; need_systemctl; install_service ;;
    uninstall) need_systemctl; uninstall_service ;;
    build) need_linux; build_binary ;;
    start) need_systemctl; run_systemctl start "$SERVICE_NAME" ;;
    stop) need_systemctl; run_systemctl stop "$SERVICE_NAME" ;;
    restart) need_systemctl; run_systemctl restart "$SERVICE_NAME" ;;
    status) need_systemctl; run_systemctl status "$SERVICE_NAME" --no-pager ;;
    enable) need_systemctl; run_systemctl enable "$SERVICE_NAME" ;;
    disable) need_systemctl; run_systemctl disable "$SERVICE_NAME" ;;
    logs)
        need_systemctl
        if [[ "$SYSTEMD_SCOPE" == "user" ]]; then
            journalctl --user -u "$SERVICE_NAME" -f
        else
            run_root journalctl -u "$SERVICE_NAME" -f
        fi
        ;;
    run) need_linux; "$BINARY" -config "$CONFIG_FILE" ;;
    help|-h|--help) usage ;;
    *) usage; exit 1 ;;
esac
