#!/usr/bin/env bash

install_client_interactive() {
  preflight_common
  install_zerotier
  ensure_zerotier_service

  cat <<EOF

Клиент ZeroTier установлен.
- Сервис zerotier-one: запущен
- Локальный Node ID: $(get_zt_node_id_quiet)

Для подключения к сети выберите пункт 2 или выполните bash ./install.sh join-network.

EOF
}

join_network_interactive() {
  local network_id node_id

  preflight_common
  if ! is_zerotier_installed; then
    [[ "${1:-}" == install-if-missing ]] || die "ZeroTier не установлен. Сначала выберите пункт 2."
    install_zerotier
  fi
  ensure_zerotier_service

  if is_controller_host; then
    log_warn "Здесь работает ZeroTier Controller. Запустите установщик на клиенте и выберите пункт 2."
    return 0
  fi

  node_id="$(get_zt_node_id_quiet)"
  printf '\nNode ID текущего узла: %s\n' "${node_id}"
  while true; do
    network_id="$(read_user_input "Network ID (Enter — пропустить): ")"
    [[ -n "${network_id}" ]] || return 0
    [[ "${network_id}" =~ ^[0-9a-fA-F]{16}$ ]] && break
    log_warn "Network ID должен состоять из 16 шестнадцатеричных символов."
  done

  zt_join_network "${network_id}"

  cat <<EOF

Запрос на вступление в сеть отправлен.
- Network ID: ${network_id}
- Node ID текущего узла: ${node_id}

Для частной сети одобрите узел в Orbit на вкладке «Участники».

EOF

  print_root_connectivity_summary
  echo

  if zt_network_has_assigned_ip "${network_id}"; then
    log_info "Узел подключён к сети ${network_id}; IP назначен."
    return 0
  fi

  if confirm "Ждать одобрение и назначение IP?" "Y"; then
    if zt_refresh_until_ip "${network_id}" 120 10; then
      log_info "Узел подключён к сети ${network_id}; IP назначен."
    else
      cat <<EOF

IP пока не назначен. Проверьте одобрение узла на Controller
или повторно откройте пункт 4 «Проверить статус».

EOF
    fi
  fi
}
