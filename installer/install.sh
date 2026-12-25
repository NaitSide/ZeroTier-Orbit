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
Orbit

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
  vpn-edition      Настроить контроллер, сеть, Moon, шлюз и DNS.
EOF
}

advanced_menu() {
  local choice
  while true; do
    cat <<'EOF'

Дополнительные настройки

1) Настроить Moon на контроллере или клиенте
2) Настроить этот сервер как шлюз в интернет
3) VPN Edition — настроить VPN с нуля

0) Назад

EOF
    choice="$(read_user_input "Выберите пункт [0-3]: ")"
    case "${choice}" in
      1) configure_moon_interactive ;;
      2) configure_gateway_interactive ;;
      3) vpn_edition_interactive ;;
      0) return 0 ;;
      *) log_warn "Неизвестный пункт меню: ${choice}" ;;
    esac
  done
}

interactive_menu() {
  local choice controller_action client_action controller_found
  while true; do
    controller_found=no
    controller_action="Установить 'ZeroTier Controller' + Orbit"
    client_action="Установить 'ZeroTier Client' для подключения к существующей сети"
    if is_zerotier_installed; then
      client_action="Подключить этот узел к сети ZeroTier"
      if is_controller_host; then
        controller_found=yes
        client_action="Как подключить устройство к сети ZeroTier"
        controller_action="Установить Orbit для существующего контроллера ZeroTier"
        if ztpanel_container_exists; then
          controller_action="Установить / обновить Orbit"
        fi
      fi
    fi

    cat <<EOF

----------------------------------------
Orbit v${NAIT_ZTR_INSTALLER_VERSION}

1) ${controller_action}
2) ${client_action}

3) Дополнительные настройки
4) Проверить статус

0) Выход

EOF
    choice="$(read_user_input "Выберите пункт [0-4]: ")"
    case "${choice}" in
      1)
        if [[ "${controller_found}" == yes ]]; then
          install_ztpanel_interactive
        else
          install_controller_interactive with-orbit
        fi
        ;;
      2)
        if [[ "${controller_found}" == yes ]]; then
          echo "На устройстве, которое хотите подключить, запустите установщик и выберите пункт 2."
          echo "Введите Network ID из Orbit, затем одобрите устройство в разделе «Участники»."
        else
          join_network_interactive install-if-missing
        fi
        ;;
      3) advanced_menu ;;
      4) show_status ;;
      0|11) return 0 ;;
      # Совместимость с прежними номерами сценариев установки.
      6) install_ztpanel_interactive ;;
      10) vpn_edition_interactive ;;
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
      install_controller_interactive optional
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
