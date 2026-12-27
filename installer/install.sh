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
  ./install.sh orbit-install amneziawg IPv4:PORT
  ./install.sh orbit-install both IPv4:PORT
  ./install.sh moon
  ./install.sh status
  ./install.sh help

Сценарии:
  controller       Развернуть self-hosted ZeroTier Controller.
  client           Установить ZeroTier на текущий узел.
  create-network   Создать сеть через локальный Controller.
  join-network     Подключить текущий узел к сети по Network ID.
  authorize-node   Одобрить узел на локальном Controller.
  orbit-install    Установить Orbit на локальном Controller или обновить панель.
  amneziawg        Только Orbit и AmneziaWG. Укажите адрес сервера и UDP-порт.
  both             ZeroTier и AmneziaWG. Укажите адрес сервера и UDP-порт.
  moon             Создать Moon на Controller или подключить её на узле.
EOF
}

menu_text() {
  if [[ "${ORBIT_LANG:-ru}" == en ]]; then
    printf '%s' "$2"
  else
    printf '%s' "$1"
  fi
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

    if ! is_zerotier_installed && orbit_container_exists && [[ "$(orbit_engines)" == amneziawg ]]; then
      client_action="$(menu_text 'Как подключить устройство' 'How to connect a device')"
    fi

    cat <<EOF

----------------------------------------
ZeroTier Orbit v${NAIT_ZTR_INSTALLER_VERSION}

1) $(menu_text "Установить/обновить Orbit" "Install/update Orbit")
2) ${client_action}
3) $(menu_text "Проверить статус" "Check status")
4) $(menu_text "Настроить Moon" "Set up Moon")

0) $(menu_text "Выход" "Exit")

EOF
    choice="$(read_user_input "$(menu_text 'Выберите пункт' 'Choose an option') [0-4]: ")"
    case "${choice}" in
      1)
        if [[ "${controller_found}" == yes ]] || orbit_container_exists; then
          install_orbit_interactive
        else
          install_controller_interactive with-orbit
        fi
        ;;
      2)
        if orbit_container_exists && [[ "$(orbit_engines)" == amneziawg ]]; then
          menu_text 'В Orbit откройте сеть, добавьте устройство и импортируйте скачанный профиль в AmneziaWG.' 'Open a network in Orbit, add a device and import its profile into AmneziaWG.'
          echo
        elif [[ "${controller_found}" == yes ]]; then
          show_connection_steps
        else
          join_network_interactive install-if-missing
        fi
        wait_for_menu
        ;;
      3) show_status; wait_for_menu ;;
      4) configure_moon_interactive ;;
      0|11) return 0 ;;
      # Совместимость с прежними номерами сценариев установки.
      6) install_orbit_interactive ;;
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
      if [[ "$#" -eq 0 ]]; then
        install_orbit_interactive
      elif [[ "$#" -eq 2 && ( "$1" == both || "$1" == amneziawg ) ]]; then
        install_awg_interactive "$1" "$2"
      else
        die "Используйте orbit-install [amneziawg|both IPv4:PORT]"
      fi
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
