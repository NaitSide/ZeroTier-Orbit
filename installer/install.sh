#!/usr/bin/env bash
set -Eeuo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="${SCRIPT_DIR}"

# shellcheck source=lib/common.sh
source "${REPO_ROOT}/lib/common.sh"
# shellcheck source=lib/checks.sh
source "${REPO_ROOT}/lib/checks.sh"
# shellcheck source=lib/zerotier.sh
source "${REPO_ROOT}/lib/zerotier.sh"
# shellcheck source=lib/ztpanel.sh
source "${REPO_ROOT}/lib/ztpanel.sh"
# shellcheck source=lib/controller.sh
source "${REPO_ROOT}/lib/controller.sh"
# shellcheck source=lib/moon.sh
source "${REPO_ROOT}/lib/moon.sh"
# shellcheck source=lib/node.sh
source "${REPO_ROOT}/lib/node.sh"
# shellcheck source=lib/authorize.sh
source "${REPO_ROOT}/lib/authorize.sh"
# shellcheck source=lib/gateway.sh
source "${REPO_ROOT}/lib/gateway.sh"
# shellcheck source=lib/status.sh
source "${REPO_ROOT}/lib/status.sh"
source "${REPO_ROOT}/lib/vpn.sh"

print_help() {
  cat <<'EOF'
Nait_ZTR_Installer

Использование:
  ./install.sh
  ./install.sh controller
  ./install.sh client
  ./install.sh create-network
  ./install.sh join-network
  ./install.sh authorize-node --network-id <NETWORK_ID> --node-id <NODE_ID> [--ip <IP>]
  ./install.sh ztpanel-install
  ./install.sh moon
  ./install.sh gateway
  ./install.sh vpn-edition
  ./install.sh status
  ./install.sh help

Сценарии:
  controller       Развернуть self-hosted ZeroTier Controller.
  client           Установить ZeroTier на текущий узел.
  create-network   Создать сеть через локальный Controller.
  join-network     Подключить текущий узел к сети по Network ID.
  authorize-node   Одобрить узел на локальном Controller.
  ztpanel-install  Установить Orbit на локальном Controller.
  moon             Создать Moon на Controller или подключить её на узле.
  gateway          Настроить, проверить или отключить IPv4-шлюз ZeroTier.
  vpn-edition      Последовательно выполнить пункты 1 → 3 → 7 → 8.
EOF
}

show_menu() {
  cat <<EOF

========================================
Orbit v${NAIT_ZTR_INSTALLER_VERSION} (MVP)
========================================

1) Установить контроллер ZeroTier и Orbit (панель по выбору)
2) Установить клиент ZeroTier
3) Мастер создания сети ZeroTier (CLI)
4) Подключить узел к сети ZeroTier (CLI)
5) Одобрить узел в сети ZeroTier (CLI)
6) Установить Orbit (в контейнере)
7) Резервная Moon: создать на Controller / подключить на клиенте
8) Настроить этот узел как шлюз в интернет
9) Статус
10) VPN Edition — полная настройка (1 → 3 → 7 → 8)
11) Выход
12) Установить только контроллер ZeroTier

EOF
}

interactive_menu() {
  while true; do
    show_menu
    choice="$(read_user_input "Выберите пункт [1-12]: ")"
    case "${choice}" in
      1) install_controller_interactive ;;
      2) install_client_interactive ;;
      3) create_network_interactive ;;
      4) join_network_interactive ;;
      5) authorize_node_interactive ;;
      6) install_ztpanel_interactive ;;
      7) configure_moon_interactive ;;
      8) configure_gateway_interactive ;;
      9) show_status ;;
      10) vpn_edition_interactive ;;
      11) log_info "Выход."; return 0 ;;
      12) install_controller_interactive controller-only ;;
      *) log_warn "Неизвестный пункт меню: ${choice}" ;;
    esac
  done
}

dispatch() {
  local command="${1:-}"

  case "${command}" in
    "")
      interactive_menu
      ;;
    controller)
      shift
      if [[ "$#" -ne 0 ]]; then
        print_help
        die "Команда controller не принимает аргументы."
      fi
      install_controller_interactive
      ;;
    client)
      shift
      if [[ "$#" -ne 0 ]]; then
        print_help
        die "Команда client в v1 не принимает аргументы."
      fi
      install_client_interactive
      ;;
    create-network)
      shift
      if [[ "$#" -ne 0 ]]; then
        print_help
        die "Команда create-network не принимает аргументы."
      fi
      create_network_interactive
      ;;
    join-network)
      shift
      if [[ "$#" -ne 0 ]]; then
        print_help
        die "Команда join-network не принимает аргументы."
      fi
      join_network_interactive
      ;;
    authorize-node)
      shift
      authorize_node "$@"
      ;;
    ztpanel-install)
      shift
      [[ "$#" -eq 0 ]] || die "Команда ztpanel-install не принимает аргументы."
      install_ztpanel_interactive
      ;;
    moon)
      shift
      [[ "$#" -eq 0 ]] || die "Команда moon не принимает аргументы."
      configure_moon_interactive
      ;;
    status)
      shift
      if [[ "$#" -ne 0 ]]; then
        print_help
        die "Команда status не принимает аргументы."
      fi
      show_status
      ;;
    gateway)
      shift
      [[ "$#" -eq 0 ]] || die "Команда gateway не принимает аргументы."
      configure_gateway_interactive
      ;;
    vpn-edition)
      shift
      [[ "$#" -eq 0 ]] || die "Команда vpn-edition не принимает аргументы."
      vpn_edition_interactive
      ;;
    vpn-edition-run)
      shift
      [[ "$#" -eq 0 ]] || die "Команда vpn-edition-run не принимает аргументы."
      vpn_edition_run
      ;;
    help|-h|--help)
      print_help
      ;;
    *)
      print_help
      die "Неизвестная команда: ${command}"
      ;;
  esac
}

dispatch "$@"
