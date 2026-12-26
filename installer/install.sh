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
# shellcheck source=lib/orbit.sh
source "${REPO_ROOT}/lib/orbit.sh"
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
  ./install.sh orbit-install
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
  orbit-install  Установить Orbit на локальном Controller.
  moon             Создать Moon на Controller или подключить её на узле.
  gateway          Настроить, проверить или отключить IPv4-шлюз ZeroTier.
  vpn-edition      Настроить контроллер, сеть, Moon, шлюз и DNS.
EOF
}

menu_text() {
  if [[ "${ORBIT_LANG:-ru}" == en ]]; then
    printf '%s' "$2"
  else
    printf '%s' "$1"
  fi
}

advanced_menu() {
  local choice
  while true; do
    cat <<EOF

$(menu_text "Дополнительные настройки" "Advanced settings")

1) $(menu_text "Настроить Moon на контроллере или клиенте" "Set up Moon on the controller or client")
2) $(menu_text "Настроить этот сервер как шлюз в интернет" "Use this server as an internet gateway")
3) $(menu_text "VPN Edition — настроить VPN с нуля" "VPN Edition — set up a VPN from scratch")

0) $(menu_text "Назад" "Back")

EOF
    choice="$(read_user_input "$(menu_text 'Выберите пункт' 'Choose an option') [0-3]: ")"
    case "${choice}" in
      1) configure_moon_interactive ;;
      2) configure_gateway_interactive ;;
      3) vpn_edition_interactive ;;
      0) return 0 ;;
      *) log_warn "$(menu_text 'Неизвестный пункт меню' 'Unknown option'): ${choice}" ;;
    esac
  done
}

show_connection_steps() {
  cat <<EOF

1. $(menu_text "Установите ZeroTier One на устройство." "Install ZeroTier One on the device.")
2. $(menu_text "Выберите Join Network и введите ID сети из Orbit." "Select Join Network and enter the network ID from Orbit.")
   $(menu_text "Или выполните в терминале, заменив NETWORK_ID на ID сети:" "Or run this command, replacing NETWORK_ID with the network ID:")
   zerotier-cli join NETWORK_ID
3. $(menu_text "Для частной сети одобрите заявку в Orbit на вкладке «Участники»." "For a private network, approve the request in the Members tab in Orbit.")

EOF
}

wait_for_menu() {
  read_user_input "$(menu_text 'Нажмите Enter, чтобы вернуться в меню.' 'Press Enter to return to the menu.')" >/dev/null
}

interactive_menu() {
  local choice client_action controller_found
  while true; do
    controller_found=no
    client_action="$(menu_text 'Установить клиент ZeroTier и подключить устройство' 'Install ZeroTier and connect this device')"
    if is_zerotier_installed; then
      if is_controller_host; then
        controller_found=yes
        client_action="$(menu_text 'Как подключить устройство' 'How to connect a device')"
      else
        client_action="$(menu_text 'Подключить это устройство к сети' 'Connect this device to a network')"
      fi
    fi

    cat <<EOF

----------------------------------------
ZeroTier Orbit v${NAIT_ZTR_INSTALLER_VERSION}

1) $(menu_text "Установить/обновить Orbit" "Install/update Orbit")
2) ${client_action}
3) $(menu_text "Проверить статус" "Check status")
4) $(menu_text "Дополнительные настройки" "Advanced settings")

0) $(menu_text "Выход" "Exit")

EOF
    choice="$(read_user_input "$(menu_text 'Выберите пункт' 'Choose an option') [0-4]: ")"
    case "${choice}" in
      1)
        if [[ "${controller_found}" == yes ]]; then
          install_orbit_interactive
        else
          install_controller_interactive with-orbit
        fi
        ;;
      2)
        if [[ "${controller_found}" == yes ]]; then
          show_connection_steps
        else
          join_network_interactive install-if-missing
        fi
        wait_for_menu
        ;;
      3) show_status; wait_for_menu ;;
      4) advanced_menu ;;
      0|11) return 0 ;;
      # Совместимость с прежними номерами сценариев установки.
      6) install_orbit_interactive ;;
      10) vpn_edition_interactive ;;
      12) install_controller_interactive controller-only ;;
      *) log_warn "$(menu_text 'Неизвестный пункт меню' 'Unknown option'): ${choice}" ;;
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
    orbit-install|ztpanel-install)
      shift
      [[ "$#" -eq 0 ]] || die "Команда orbit-install не принимает аргументы."
      install_orbit_interactive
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
