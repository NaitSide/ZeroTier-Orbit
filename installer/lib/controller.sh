#!/usr/bin/env bash

controller_api_available() {
  local token

  token="$(get_zt_token_quiet)"
  [[ -n "${token}" ]] || return 1
  curl -fsS --max-time 3 -H "X-ZT1-Auth: ${token}" "${ZT_LOCAL_API}/status" >/dev/null 2>&1
}

is_controller_host() {
  local network_ids=""

  if run_sudo_quiet test -f "${NAIT_ZTR_CONTROLLER_MARKER}"; then
    return 0
  fi

  is_zerotier_installed || return 1
  controller_api_available || return 1
  network_ids="$(list_controller_network_ids 2>/dev/null || true)"
  [[ -n "${network_ids}" ]]
}

wait_for_controller_api() {
  local attempt

  for attempt in {1..20}; do
    if controller_api_available; then
      [[ "${attempt}" -eq 1 ]] || printf '\n'
      return 0
    fi
    printf '.'
    sleep 1
  done

  printf '\n'
  return 1
}

enable_local_controller() {
  id zerotier-one >/dev/null 2>&1 || die "Системный пользователь zerotier-one не найден."
  run_sudo install -d -o zerotier-one -g zerotier-one -m 0700 /var/lib/zerotier-one/controller.d
  run_sudo systemctl restart zerotier-one
  wait_for_controller_api || die "Локальный API ZeroTier недоступен на ${ZT_LOCAL_API}."
  ensure_dir "${NAIT_ZTR_CONFIG_DIR}" "0750"
  run_sudo install -m 0640 /dev/null "${NAIT_ZTR_CONTROLLER_MARKER}"
}

require_controller_host() {
  is_controller_host \
    || die "[ОШИБКА] На этом хосте не установлен ZeroTier Controller. Сначала выберите пункт 1."
  controller_api_available \
    || die "[ОШИБКА] Локальный API ZeroTier Controller недоступен на ${ZT_LOCAL_API}."
}

install_controller_interactive() {
  local mode="${1:?Требуется режим установки}"
  preflight_common
  echo "План установки: включить ZeroTier Controller на этом сервере."
  if [[ "${mode}" == with-orbit ]]; then
    echo "После запуска контроллера установщик развернёт Orbit."
  fi
  confirm "Продолжить?" "N" || die "Отменено пользователем."

  install_zerotier
  ensure_zerotier_service
  enable_local_controller

  if [[ "${mode}" == optional ]] && confirm "Установить Orbit?" "Y"; then
    mode=with-orbit
  fi
  if [[ "${mode}" == with-orbit ]]; then
    install_orbit "${2:-}" "${3:-}"
    echo "Создайте сеть в Orbit в разделе «Мои сети»."
  else
    echo "ZeroTier Controller установлен. Для установки Orbit выберите пункт 1."
  fi
}

create_network_interactive() {
  local network_name
  local network_cidr
  local controller_ip

  preflight_common
  require_controller_host

  network_name="$(prompt_with_default "Имя сети" "${1:-${NAIT_ZTR_DEFAULT_NETWORK_NAME}}")"
  [[ -n "${network_name}" ]] || die "Имя сети не может быть пустым."

  while true; do
    network_cidr="$(prompt_with_default "Адрес сети (CIDR)" "${NAIT_ZTR_DEFAULT_NETWORK_CIDR}")"
    if validate_cidr "${network_cidr}" && first_usable_ip_from_cidr "${network_cidr}" >/dev/null; then
      network_cidr="$(python3 -c 'import ipaddress,sys; print(ipaddress.IPv4Network(sys.argv[1], strict=False))' "${network_cidr}")"
      break
    fi
    log_warn "Нужна IPv4-подсеть с адресами для шлюза и клиентов (префикс не длиннее /30): ${network_cidr}"
  done

  controller_ip="$(first_usable_ip_from_cidr "${network_cidr}")" \
    || die "Для ${network_cidr} нет доступного IPv4-адреса."

  cat <<EOF

План создания сети:
- Имя: ${network_name}
- Адрес сети (CIDR): ${network_cidr}
- Адрес для будущего шлюза: ${controller_ip} (зарезервирован)
- Автоматический пул адресов: $(python3 -c 'import ipaddress,sys; print(ipaddress.IPv4Address(sys.argv[1])+1)' "${controller_ip}")–$(last_usable_ip_from_cidr "${network_cidr}")
- Подключение текущего VPS и настройка шлюза: в настройках Orbit
- Сеть: private

EOF
  confirm "Создать сеть?" "N" || die "Создание сети отменено."

  create_network "${network_name}" "${network_cidr}" "${controller_ip}"
}

create_network() {
  local network_name="${1:?network name обязателен}"
  local network_cidr="${2:?network cidr обязателен}"
  local controller_ip="${3:?controller ip обязателен}"
  local network_id
  local pool_start
  local pool_end

  pool_start="$(python3 -c 'import ipaddress,sys; print(ipaddress.IPv4Address(sys.argv[1])+1)' "${controller_ip}")"
  pool_end="$(last_usable_ip_from_cidr "${network_cidr}")"
  check_controller_subnet "$network_cidr"
  network_id="$(create_controller_network)"
  [[ -n "${network_id}" ]] || die "Controller API не вернул Network ID."

  update_controller_network "${network_id}" "${network_name}" "${network_cidr}" "${pool_start}" "${pool_end}" >/dev/null
  NAIT_ZTR_CREATED_NETWORK_ID="${network_id}"

  cat <<EOF

Сеть создана.
- Network ID: ${network_id}
- Имя: ${network_name}
- Адрес сети: ${network_cidr}
- Зарезервированный адрес будущего шлюза: ${controller_ip}
- Узел к сети пока не подключён. Шлюз можно включить в настройках Orbit.

EOF
}

# The standalone CLI can also be used without the panel.
check_controller_subnet() {
  local cidr="$1" ids id
  ids="$(list_controller_network_ids)" || die "Не удалось получить список сетей."
  while IFS= read -r id; do
    [[ -n "$id" ]] || continue
    [[ "$id" =~ ^[0-9a-f]{16}$ ]] || die "Некорректный ID сети."
    zt_api_get "/controller/network/$id" | python3 -c '
import ipaddress as ip, json, sys
wanted = ip.IPv4Network(sys.argv[1])
network = json.load(sys.stdin)
if not isinstance(network, dict) or "error" in network or not network.get("nwid", network.get("id")):
    sys.exit("Controller не вернул конфигурацию сети.")
for route in network.get("routes", []):
    other = ip.ip_network(route["target"], strict=False)
    if other.version == 4 and other.prefixlen and route.get("via") in (None, "", "0.0.0.0") and wanted.overlaps(other):
        sys.exit("Подсеть пересекается с существующей сетью.")
for pool in network.get("ipAssignmentPools", []):
    start, end = (ip.ip_address(pool[k]) for k in ("ipRangeStart", "ipRangeEnd"))
    if start.version == 4 and start <= wanted.broadcast_address and end >= wanted.network_address:
        sys.exit("Подсеть пересекается с существующим пулом.")
' "$cidr" || die "Нельзя подтвердить, что диапазон свободен. Сеть не создана."
  done <<< "$ids"
}
