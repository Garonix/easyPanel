#!/bin/bash
# ==============================================================================
# easyPanel 一键安装与服务管理脚本
# Repository: https://github.com/Garonix/easyPanel
# ==============================================================================

set -e

REPO="Garonix/easyPanel"
INSTALL_DIR="/usr/local/bin"
BIN_PATH="${INSTALL_DIR}/easypanel"
CONFIG_DIR="/etc/easypanel"
SERVICE_FILE="/etc/systemd/system/easypanel.service"
DEFAULT_PORT=9999

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[0;33m'
BLUE='\033[0;34m'
PLAIN='\033[0m'

log_info() {
    echo -e "${BLUE}[INFO]${PLAIN} $1"
}

log_success() {
    echo -e "${GREEN}[SUCCESS]${PLAIN} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${PLAIN} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${PLAIN} $1"
}

check_root() {
    if [ "$(id -u)" != "0" ]; then
        log_error "请使用 root 权限或 sudo 运行此脚本。"
        exit 1
    fi
}

detect_arch() {
    local arch_raw
    arch_raw=$(uname -m)
    case "${arch_raw}" in
        x86_64|amd64)
            ARCH="linux-amd64"
            ;;
        aarch64|arm64)
            ARCH="linux-arm64"
            ;;
        armv7*|armhf)
            ARCH="linux-armv7"
            ;;
        *)
            log_error "不支持的 CPU 架构: ${arch_raw}"
            exit 1
            ;;
    esac
    log_info "检测到系统架构: ${ARCH}"
}

download_binary() {
    log_info "正在从 GitHub 获取最新版本 easyPanel..."
    
    local download_url="https://github.com/${REPO}/releases/latest/download/easypanel-${ARCH}"
    local tmp_file="/tmp/easypanel_latest"

    # Try curl first, then wget
    if command -v curl >/dev/null 2>&1; then
        if ! curl -fsSL -o "${tmp_file}" "${download_url}"; then
            log_warn "直接下载最新 Release 失败，正在尝试通过 API 解析..."
            local api_url="https://api.github.com/repos/${REPO}/releases/latest"
            local asset_url
            asset_url=$(curl -sSL "${api_url}" | grep "browser_download_url.*easypanel-${ARCH}" | cut -d '"' -f 4 | head -n 1)
            if [ -n "${asset_url}" ]; then
                curl -fsSL -o "${tmp_file}" "${asset_url}"
            else
                log_error "下载 easyPanel 二进制失败，请检查网络或稍后重试。"
                exit 1
            fi
        fi
    elif command -v wget >/dev/null 2>&1; then
        if ! wget -q -O "${tmp_file}" "${download_url}"; then
            log_error "下载 easyPanel 二进制失败，请检查网络。"
            exit 1
        fi
    else
        log_error "未检测到 curl 或 wget，请先安装 curl/wget。"
        exit 1
    fi

    # Install binary
    mkdir -p "${INSTALL_DIR}"
    mv "${tmp_file}" "${BIN_PATH}"
    chmod +x "${BIN_PATH}"
    log_success "二进制文件已成功安装到: ${BIN_PATH}"
}

create_service() {
    local port="${1:-$DEFAULT_PORT}"
    
    mkdir -p "${CONFIG_DIR}"
    
    log_info "正在配置 Systemd 系统服务 (端口: ${port})..."
    cat << EOF > "${SERVICE_FILE}"
[Unit]
Description=easyPanel Lightweight Server Ops
After=network.target docker.service

[Service]
Type=simple
User=root
WorkingDirectory=${CONFIG_DIR}
ExecStart=${BIN_PATH} -port ${port}
Restart=always
RestartSec=3
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
EOF

    systemctl daemon-reload
    systemctl enable easypanel >/dev/null 2>&1 || true
    systemctl restart easypanel
    
    log_success "Systemd 服务配置完成并已启动。"
}

install_cli_wrapper() {
    cat << 'EOF' > /usr/local/bin/easypanel-ctl
#!/bin/bash
case "$1" in
    start)
        systemctl start easypanel
        echo "[easyPanel] 服务已启动"
        ;;
    stop)
        systemctl stop easypanel
        echo "[easyPanel] 服务已停止"
        ;;
    restart)
        systemctl restart easypanel
        echo "[easyPanel] 服务已重启"
        ;;
    status)
        systemctl status easypanel --no-pager
        ;;
    logs)
        journalctl -u easypanel -f -n 50
        ;;
    *)
        echo "使用方法: easypanel-ctl {start|stop|restart|status|logs}"
        exit 1
        ;;
esac
EOF
    chmod +x /usr/local/bin/easypanel-ctl
}

show_info() {
    local port="${1:-$DEFAULT_PORT}"
    local lan_ip
    lan_ip=$(hostname -I 2>/dev/null | awk '{print $1}')

    echo ""
    echo "=================================================="
    echo "  easyPanel 安装配置完成"
    echo "=================================================="
    echo "  本地访问: http://127.0.0.1:${port}"
    if [ -n "${lan_ip}" ]; then
        echo "  局域网访问: http://${lan_ip}:${port}"
    fi
    echo ""
    echo "  常用管理命令:"
    echo "    启动服务: systemctl start easypanel  或 easypanel-ctl start"
    echo "    停止服务: systemctl stop easypanel   或 easypanel-ctl stop"
    echo "    重启服务: systemctl restart easypanel 或 easypanel-ctl restart"
    echo "    查看状态: systemctl status easypanel 或 easypanel-ctl status"
    echo "    查看日志: journalctl -u easypanel -f 或 easypanel-ctl logs"
    echo "    卸载面板: bash install.sh uninstall"
    echo "=================================================="
    echo ""
}

do_install() {
    check_root
    detect_arch
    local port="${1:-$DEFAULT_PORT}"
    
    # If binary already exists locally in current folder, allow local install
    if [ -f "./easypanel" ]; then
        log_info "发现当前目录存在已编译的 easypanel 二进制，直接进行本地安装..."
        mkdir -p "${INSTALL_DIR}"
        cp "./easypanel" "${BIN_PATH}"
        chmod +x "${BIN_PATH}"
    else
        download_binary
    fi

    create_service "${port}"
    install_cli_wrapper
    show_info "${port}"
}

do_start() {
    check_root
    systemctl start easypanel
    log_success "easyPanel 服务已启动。"
}

do_stop() {
    check_root
    systemctl stop easypanel
    log_success "easyPanel 服务已停止。"
}

do_restart() {
    check_root
    systemctl restart easypanel
    log_success "easyPanel 服务已重启。"
}

do_status() {
    systemctl status easypanel --no-pager
}

do_uninstall() {
    check_root
    echo -n "确定要完全卸载 easyPanel 吗？[y/N]: "
    read -r confirm
    if [ "${confirm}" = "y" ] || [ "${confirm}" = "Y" ]; then
        log_info "正在停止并移除服务..."
        systemctl stop easypanel >/dev/null 2>&1 || true
        systemctl disable easypanel >/dev/null 2>&1 || true
        rm -f "${SERVICE_FILE}"
        rm -f "${BIN_PATH}"
        rm -f /usr/local/bin/easypanel-ctl
        systemctl daemon-reload
        log_success "easyPanel 已成功卸载。"
    else
        log_info "已取消卸载操作。"
    fi
}

# Entrypoint argument parsing
ACTION="${1:-install}"
case "${ACTION}" in
    install)
        do_install "$2"
        ;;
    start)
        do_start
        ;;
    stop)
        do_stop
        ;;
    restart)
        do_restart
        ;;
    status)
        do_status
        ;;
    uninstall)
        do_uninstall
        ;;
    *)
        echo "使用方法: $0 {install [port]|start|stop|restart|status|uninstall}"
        exit 1
        ;;
esac
