#!/usr/bin/env bash

source "${REPO_ROOT}/lib/awg.sh"

orbit_container_exists() {
  command -v docker >/dev/null 2>&1 || return 1
  run_sudo_quiet docker container inspect "${NAIT_ORBIT_CONTAINER_NAME}" >/dev/null 2>&1
}

orbit_engines() {
  orbit_inspect '{{range .Config.Env}}{{println .}}{{end}}' | sed -n 's/^ORBIT_ENGINES=//p'
}

docker_compose_available() {
  command -v docker >/dev/null 2>&1 || return 1
  run_sudo_quiet docker compose version >/dev/null 2>&1
}

compose_package_for_docker() {
  local status
  status="$(dpkg-query -W -f='${db:Status-Status}' docker-ce-cli 2>/dev/null || true)"
  if [[ "${status}" == "installed" ]]; then
    printf '%s\n' docker-compose-plugin
    return 0
  fi
  status="$(dpkg-query -W -f='${db:Status-Status}' docker.io 2>/dev/null || true)"
  if [[ "${status}" == "installed" ]]; then
    printf '%s\n' docker-compose-v2
    return 0
  fi
  return 1
}

find_offline_compose_package() {
  local package_name="${1:?package name обязателен}"
  local package architecture os_id version_id
  architecture="$(dpkg --print-architecture)"
  os_id="$(. /etc/os-release && printf '%s' "${ID:-}")"
  version_id="$(. /etc/os-release && printf '%s' "${VERSION_ID:-}")"
  # The bundled Ubuntu package is pinned to this tested target.
  [[ "${os_id}" == ubuntu && "${version_id}" == 24.04 && "${architecture}" == amd64 ]] || return 1
  while IFS= read -r package; do
    [[ "$(dpkg-deb -f "${package}" Package 2>/dev/null || true)" == "${package_name}" ]] || continue
    [[ "$(dpkg-deb -f "${package}" Architecture 2>/dev/null || true)" == "${architecture}" ]] || continue
    printf '%s\n' "${package}"
    return 0
  done < <(find "${NAIT_ZTR_OFFLINE_DIR}" -maxdepth 1 -type f -name "${package_name}_*.deb" -print 2>/dev/null | sort -Vr)
  return 1
}

verify_offline_compose_package() {
  local package="${1:?package обязателен}" expected actual filename
  filename="$(basename "${package}")"
  [[ -f "${NAIT_ZTR_OFFLINE_DIR}/SHA256SUMS" ]] || die "Отсутствует SHA256SUMS для Compose."
  expected="$(awk -v file="${filename}" '{sub(/\r$/, "", $2)} $2 == file {print $1}' "${NAIT_ZTR_OFFLINE_DIR}/SHA256SUMS")"
  [[ "${expected}" =~ ^[0-9a-fA-F]{64}$ ]] || die "Для Compose нет единственной корректной записи SHA-256."
  actual="$(sha256sum "${package}" | awk '{print $1}')"
  [[ "${actual,,}" == "${expected,,}" ]] || die "SHA-256 Compose не совпадает. Установка остановлена."
}

compose_install_plan_is_safe() {
  local plan
  plan="$(run_sudo_quiet apt-get -s install --no-install-recommends "$@")" || return 1
  NAIT_ZTR_COMPOSE_PLAN="${plan}"
  # Never replace or upgrade an existing Docker engine just to add Compose.
  if printf '%s\n' "${plan}" | grep -E '^Remv |^Inst (docker\.io|docker-ce|docker-ce-cli|containerd|containerd\.io|runc) ' >/dev/null; then
    log_error "Установка Compose требует удаления пакетов или изменения Docker. Автоматическая установка отменена."
    return 1
  fi
}

ensure_docker_compose() {
  local package_name offline_package temp_dir local_package
  docker_compose_available && return 0
  package_name="$(compose_package_for_docker)" \
    || die "Docker найден, но его пакетный источник не определён. Установите совместимый Compose вручную."
  offline_package="$(find_offline_compose_package "${package_name}" || true)"
  if [[ -n "${offline_package}" ]]; then
    verify_offline_compose_package "${offline_package}"
    temp_dir="$(mktemp -d)"
    chmod 0755 "${temp_dir}"
    local_package="${temp_dir}/$(basename "${offline_package}")"
    install -m 0644 "${offline_package}" "${local_package}"
    log_info "Установка Compose из локального пакета: $(basename "${offline_package}")."
    if ! compose_install_plan_is_safe "${local_package}"; then
      rm -f "${local_package}"; rmdir "${temp_dir}"
      die "Не удалось построить безопасный план установки Compose."
    fi
    # APT --no-download can refuse to acquire even the explicitly supplied DEB.
    # Use dpkg directly only when the APT plan needs no additional packages.
    if ! awk -v package="${package_name}" '$1 == "Inst" && $2 != package {extra=1} END {exit !extra}' <<< "${NAIT_ZTR_COMPOSE_PLAN}" \
      && run_sudo dpkg --install "${local_package}"; then
      rm -f "${local_package}"; rmdir "${temp_dir}"
      docker_compose_available || die "Compose установлен, но команда docker compose недоступна."
      return 0
    fi
    rm -f "${local_package}"; rmdir "${temp_dir}"
    log_warn "Локальная установка Compose не завершена или требует дополнительных пакетов. Попробую пакетный репозиторий; причина указана выше."
  else
    log_info "Совместимого локального Compose нет. Установка ${package_name} из пакетного репозитория."
  fi
  run_sudo apt-get update
  compose_install_plan_is_safe "${package_name}" || die "Безопасная установка Compose недоступна."
  run_sudo apt-get install -y --no-install-recommends "${package_name}"
  docker_compose_available || die "Команда docker compose недоступна после установки."
}

install_docker_from_official_repo() {
  local architecture
  local codename
  local os_id
  local sources_file

  # shellcheck disable=SC1091
  os_id="$(. /etc/os-release && printf '%s' "${ID:-}")"
  # shellcheck disable=SC1091
  codename="$(. /etc/os-release && printf '%s' "${UBUNTU_CODENAME:-${VERSION_CODENAME:-}}")"
  architecture="$(dpkg --print-architecture)"

  [[ "${os_id}" == "ubuntu" ]] \
    || die "Автоматическая установка Docker поддерживается только на Ubuntu."
  [[ -n "${codename}" ]] || die "Не удалось определить codename Ubuntu для Docker repository."

  log_info "Подключаю официальный Docker APT repository."
  run_sudo apt-get update
  run_sudo apt-get install -y ca-certificates curl
  run_sudo install -m 0755 -d /etc/apt/keyrings
  run_sudo curl -fsSL https://download.docker.com/linux/ubuntu/gpg \
    -o /etc/apt/keyrings/docker.asc
  run_sudo chmod a+r /etc/apt/keyrings/docker.asc

  sources_file="$(mktemp)"
  cat > "${sources_file}" <<EOF
Types: deb
URIs: https://download.docker.com/linux/ubuntu
Suites: ${codename}
Components: stable
Architectures: ${architecture}
Signed-By: /etc/apt/keyrings/docker.asc
EOF
  run_sudo install -m 0644 "${sources_file}" /etc/apt/sources.list.d/docker.sources
  rm -f "${sources_file}"

  run_sudo apt-get update
  run_sudo apt-get install -y \
    docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
}

ensure_docker_for_orbit() {
  if ! command -v docker >/dev/null 2>&1; then
    install_docker_from_official_repo
  fi

  run_sudo_quiet systemctl enable --now docker >/dev/null 2>&1 \
    || die "Docker установлен, но сервис docker не удалось запустить."
  run_sudo_quiet docker info >/dev/null 2>&1 \
    || die "Docker daemon недоступен."
  ensure_docker_compose
}

orbit_healthy() {
  curl --noproxy '*' -fsS --max-time 2 http://127.0.0.1:3000/healthz \
    | jq -e '.status == "ok"' >/dev/null
}

orbit_local_only() {
  local endpoints
  endpoints="$(ss -H -ltn 'sport = :3000' | awk '{print $4}')" || return 1
  [[ "${endpoints}" == "127.0.0.1:3000" ]]
}

wait_for_orbit() {
  local attempt
  for attempt in {1..30}; do
    if [[ "$(run_sudo_quiet docker inspect -f '{{.State.Running}}' "${NAIT_ORBIT_CONTAINER_NAME}")" == true ]] \
      && orbit_local_only && orbit_healthy 2>/dev/null; then
      return 0
    fi
    sleep 1
  done
  return 1
}

# Only an explicit CLI request can enable the public UDP listener.
validate_awg_endpoint() {
  python3 - "$1" <<'PY'
import ipaddress, sys
try:
    host, port = sys.argv[1].split(':')
    address = ipaddress.IPv4Address(host)
    if str(address) != host or address.is_unspecified or address.is_multicast:
        sys.exit(1)
    if str(int(port)) != port or not 1024 <= int(port) <= 65535:
        sys.exit(1)
except ValueError:
    sys.exit(1)
PY
}

install_awg_interactive() {
  local requested_mode="$1" requested_endpoint="$2"
  preflight_common
  validate_awg_endpoint "$requested_endpoint" || die "Укажите IPv4 сервера и UDP-порт 1024–65535."
  if [[ "$requested_mode" == both ]] && ! is_controller_host && ! orbit_container_exists; then
    install_controller_interactive with-orbit "$requested_mode" "$requested_endpoint"
  else
    install_orbit "$requested_mode" "$requested_endpoint"
  fi
}

prepare_orbit_build() {
  local build_dir="${1:?build dir}"
  local panel_user="${2:?UID:GID панели обязательны}" mode="${3:-zerotier}" endpoint="${4:-}"
  case "$mode" in
    zerotier) ;;
    both|amneziawg) validate_awg_endpoint "$endpoint" || return 1 ;;
    *) return 1 ;;
  esac
  cat > "${build_dir}/docker-compose.yml" <<EOF
services:
  orbit:
    container_name: ${NAIT_ORBIT_CONTAINER_NAME}
    user: "${panel_user}"
    image: ${NAIT_ORBIT_IMAGE}
    network_mode: host
    restart: unless-stopped
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    environment:
      ORBIT_LISTEN: "127.0.0.1:3000"
      ORBIT_DATA_DIR: /data
      ORBIT_ENGINES: ${mode}
EOF
  if [[ "$mode" != zerotier ]]; then
    printf '      ORBIT_AWG_ENDPOINT: "%s"\n' "$endpoint" >> "${build_dir}/docker-compose.yml"
    printf '      ORBIT_AWG_SOCKET: /run/orbit-awg/orbit.sock\n' >> "${build_dir}/docker-compose.yml"
  fi
  if [[ "$mode" != amneziawg ]]; then
    cat >> "${build_dir}/docker-compose.yml" <<EOF
      ORBIT_ZT_URL: "${ZT_LOCAL_API}"
      ORBIT_ZT_AUTHTOKEN: /authtoken.secret
      ORBIT_GATEWAY_SOCKET: /run/orbit-gateway/control.sock
EOF
  fi
  cat >> "${build_dir}/docker-compose.yml" <<EOF
    volumes:
      - ./data:/data
EOF
  if [[ "$mode" != zerotier ]]; then
    printf '      - ./awg-control:/run/orbit-awg:ro\n' >> "${build_dir}/docker-compose.yml"
  fi
  if [[ "$mode" != amneziawg ]]; then
    cat >> "${build_dir}/docker-compose.yml" <<EOF
      - /run/orbit-gateway:/run/orbit-gateway:ro
      - ./moon-public:/orbit-moons:ro
      - type: bind
        source: /var/lib/zerotier-one/authtoken.secret
        target: /authtoken.secret
        read_only: true
        bind:
          create_host_path: false
EOF
  fi
  cat >> "${build_dir}/docker-compose.yml" <<EOF
    labels:
      com.naitlab.component: orbit
      com.naitlab.version: "${NAIT_ORBIT_VERSION}"
EOF
  if [[ "$mode" != zerotier ]]; then
    append_awg_node "${build_dir}/docker-compose.yml" "$endpoint" "${panel_user#*:}"
  fi
}

install_orbit_interactive() {
  preflight_common
  install_orbit
}

orbit_inspect() {
  run_sudo_quiet docker container inspect -f "$1" "${NAIT_ORBIT_CONTAINER_NAME}"
}

restore_orbit() {
  local backup="$1" service="$2" dir="${NAIT_ORBIT_CONTAINER_DIR}"
  local compose="${dir}/docker-compose.yml"
  log_warn "Возвращаю предыдущую версию Orbit. Резервная копия: ${backup}"
  run_sudo docker compose -f "${compose}" stop "${service}" || return 1
  run_sudo mv "${dir}/data" "${backup}/failed-data" || return 1
  run_sudo cp -a "${backup}/data" "${dir}/data" || return 1
  run_sudo install -m 0600 "${backup}/docker-compose.yml" "${compose}" || return 1
  run_sudo docker compose -f "${compose}" up -d --no-deps --pull never "${service}" || return 1
  wait_for_orbit
}

# Limit all rewrites to the panel service. The adjacent node has an
# independent image, version and persisted configuration.
rewrite_orbit_service() {
  local compose="$1" service="$2" target="$3"
  [[ "$service" == orbit || "$service" == ztpanel ]] || return 1
  run_sudo sed -i -e "/^  ${service}:$/,/^  [^ ]/ {
    s/^      ZTPANEL_/      ORBIT_/
    s|^    image: naitlab/orbit:[0-9.]*$|    image: ${NAIT_ORBIT_IMAGE}|
    s|^      com.naitlab.version: .*|      com.naitlab.version: \"${target}\"|
  }" "${compose}"
}

confirm_orbit_update() {
  local current="$1" target="$2" prompt answer
  [[ -t 0 ]] || return 1

  echo
  echo "$(menu_text 'Панель временно остановится.' 'The panel will stop temporarily.')"
  echo "$(menu_text 'Бэкап будет здесь' 'Backup location') — ${NAIT_ORBIT_CONTAINER_DIR}/backups"
  echo
  echo "$(menu_text "Обновить Orbit с ${current} до ${target} ?" "Update Orbit from ${current} to ${target} ?")"
  prompt="$(menu_text 'Enter — обновить, N — отмена [Y/n]: ' 'Enter to update, N to cancel [Y/n]: ')"
  while IFS= read -r -p "$prompt" answer; do
    case "$answer" in
      ""|y|Y) return 0 ;;
      n|N) return 1 ;;
    esac
  done
  return 1
}

update_orbit() (
  set -euo pipefail
  local dir="${NAIT_ORBIT_CONTAINER_DIR}" target="${NAIT_ORBIT_VERSION}"
  local compose="${dir}/docker-compose.yml" current image_id old_image backup backup_image
  local phase=prepare service mode="${2:-zerotier}"

  # Compose identifies an existing container by its service key. Keep it on upgrade.
  service="$(orbit_inspect '{{index .Config.Labels "com.docker.compose.service"}}')"
  [[ "$service" == orbit || "$service" == ztpanel ]] \
    || die "Неизвестный сервис Compose. Проверьте статус (пункт 3)."
  [[ "$(orbit_inspect '{{index .Config.Labels "com.naitlab.component"}}')" == "$service" ]] \
    || die "Контейнер не принадлежит Orbit. Проверьте статус (пункт 3)."
  current="$(orbit_inspect '{{index .Config.Labels "com.naitlab.version"}}')"
  [[ "${current}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] \
    || die "Не удалось определить версию Orbit. Проверьте статус (пункт 3)."
  log_info "Установленная версия Orbit: ${current}. Версия в установщике: ${target}."
  if [[ "$mode" != zerotier ]]; then
    if orbit_inspect '{{range .Config.Env}}{{println .}}{{end}}' | grep -Fxq 'ORBIT_AWG_SOCKET=/run/orbit-awg/orbit.sock'; then
      log_info "Обновление затрагивает только панель. Отдельный узел orbit_awg продолжит работу."
    else
      log_warn "Сохраняется встроенный AWG. При остановке панели соединения прервутся. Автоматического перехода на 3.1 нет."
    fi
  fi
  [[ "$(orbit_inspect '{{.State.Running}}')" == true ]] && orbit_local_only && orbit_healthy \
    || die "Проверьте состояние Orbit и привязку порта через пункт 3."
  if dpkg --compare-versions "${current}" eq "${target}"; then
    log_info "Orbit ${current} работает. Обновление не требуется."
    return 0
  fi
  if dpkg --compare-versions "${current}" gt "${target}"; then
    log_warn "На сервере установлена более новая версия Orbit. Понижение отменено."
    return 0
  fi

  docker_compose_available || die "Для обновления требуется Docker Compose v2."
  old_image="naitlab/orbit:${current}"
  image_id="$(orbit_inspect '{{.Image}}')"
  [[ "$(orbit_inspect '{{index .Config.Labels "com.docker.compose.project.config_files"}}')" == "${compose}" \
    && "$(orbit_inspect '{{range .Mounts}}{{if eq .Destination "/data"}}{{.Source}}{{end}}{{end}}')" == "${dir}/data" \
    && "$(orbit_inspect '{{.Config.Image}}')" == "${old_image}" \
    && "$(orbit_inspect '{{.Config.User}}')" == "$1" ]] \
    || die "Пути, образ или пользователь контейнера отличаются от штатной установки. Проверьте пункт 3."
  run_sudo_quiet test -f "${compose}" && run_sudo_quiet test -d "${dir}/data" \
    || die "Не найдены конфигурация или данные Orbit."
  run_sudo_quiet grep -Fxq "    image: ${old_image}" "${compose}" || die "Проверьте образ в ${compose}."
  run_sudo_quiet grep -Fxq "      com.naitlab.version: \"${current}\"" "${compose}" || die "Проверьте версию в ${compose}."
  [[ "$(run_sudo_quiet docker image inspect -f '{{.Id}}' "${old_image}")" == "${image_id}" ]] \
    || die "Тег предыдущей версии не соответствует запущенному образу. Проверьте Docker."
  confirm_orbit_update "${current}" "${target}" || { log_info "Обновление отменено."; return 0; }

  run_sudo mkdir -m 0700 "${dir}/.updating" || die "Проверьте, не идёт ли уже обновление Orbit."
  finish_update() {
    trap - EXIT INT TERM
    case "${phase}" in
      stopped) run_sudo docker start "${NAIT_ORBIT_CONTAINER_NAME}" || log_error "Запустите прежнюю панель вручную." ;;
      replacing)
        if restore_orbit "${backup}" "${service}"; then
          log_warn "Восстановлена версия ${current}."
        else
          log_error "Автоматический откат не завершён. Резервная копия: ${backup}, образ: ${backup_image}."
        fi
        ;;
    esac
    run_sudo rmdir "${dir}/.updating"
  }
  trap finish_update EXIT
  trap 'exit 1' INT TERM
  [[ "$(orbit_inspect '{{.Image}}')" == "${image_id}" ]] || die "Контейнер изменился. Откройте меню заново."
  log_info "Собираю ${NAIT_ORBIT_IMAGE}. Текущая панель продолжает работать."
  run_sudo docker build -t "${NAIT_ORBIT_IMAGE}" "$(cd "${REPO_ROOT}/.." && pwd)"
  run_sudo install -d -m 0700 "${dir}/backups"
  backup="$(run_sudo_quiet mktemp -d "${dir}/backups/${current}.XXXXXXXX")"
  backup_image="naitlab/orbit:backup-${backup##*/}"
  run_sudo docker image tag "${image_id}" "${backup_image}"
  run_sudo cp -a "${compose}" "${backup}/docker-compose.yml"
  log_info "Резервная копия: ${backup}. Образ для отката: ${backup_image}."
  if [[ "$mode" != amneziawg ]]; then sync_orbit_moon; fi
  phase=stopped
  run_sudo docker stop "${NAIT_ORBIT_CONTAINER_NAME}"
  run_sudo cp -a "${dir}/data" "${backup}/data"
  phase=replacing
  if [[ "$mode" != amneziawg ]]; then
    install_gateway_control "$1"
    if ! run_sudo_quiet grep -Fqx '      - /run/orbit-gateway:/run/orbit-gateway:ro' "$compose"; then
      run_sudo sed -i '/^      - \.\/data:\/data$/a\      - /run/orbit-gateway:/run/orbit-gateway:ro' "$compose"
    fi
    if ! run_sudo_quiet grep -q '^      ORBIT_GATEWAY_SOCKET:' "$compose"; then
      run_sudo sed -i '/^    environment:$/a\      ORBIT_GATEWAY_SOCKET: /run/orbit-gateway/control.sock' "$compose"
    fi
    run_sudo_quiet grep -Fqx '      ORBIT_GATEWAY_SOCKET: /run/orbit-gateway/control.sock' "$compose" || die "Проверьте путь к сокету шлюза."
    run_sudo_quiet grep -Fqx '      - /run/orbit-gateway:/run/orbit-gateway:ro' "$compose" || die "Проверьте подключение сокета шлюза."
    if ! run_sudo_quiet grep -Fqx '      - ./moon-public:/orbit-moons:ro' "$compose"; then
      run_sudo sed -i '/^      - \.\/data:\/data$/a\      - ./moon-public:/orbit-moons:ro' "$compose"
      run_sudo_quiet grep -Fqx '      - ./moon-public:/orbit-moons:ro' "$compose" || die "Не удалось подключить каталог Moon."
    fi
  fi
  rewrite_orbit_service "$compose" "$service" "$target"
  run_sudo docker compose -f "${compose}" up -d --no-deps --pull never "${service}"
  wait_for_orbit && [[ "$(orbit_inspect '{{index .Config.Labels "com.naitlab.version"}}')" == "${target}" ]] \
    || die "Обновлённая панель не прошла проверку."
  phase=done
  log_info "Orbit обновлена до ${target}. Откройте http://127.0.0.1:3000 через SSH-туннель."
)

install_orbit() (
  set -euo pipefail
  local build_dir listeners docker_plan panel_user engine_plan
  local dir="${NAIT_ORBIT_CONTAINER_DIR}"
  local compose="${dir}/docker-compose.yml"
  [[ -f "${REPO_ROOT}/../Dockerfile" && -f "${REPO_ROOT}/../go.mod" ]] || die "Скачайте репозиторий Orbit целиком."
  local requested_mode="${1:-}" mode="${1:-zerotier}" endpoint="${2:-}" installed
  if orbit_container_exists; then
    installed="$(orbit_engines)"
    mode="${installed:-zerotier}"
    case "$mode" in zerotier|amneziawg|both) ;; *) die "Неизвестный режим Orbit." ;; esac
    if [[ -n "${requested_mode:-}" ]]; then
      [[ "$mode" == "$requested_mode" ]] || die "Нельзя менять набор движков при обновлении. Используйте отдельный чистый стенд."
      [[ "$(orbit_inspect '{{range .Config.Env}}{{println .}}{{end}}' | sed -n 's/^ORBIT_AWG_ENDPOINT=//p')" == "$endpoint" ]] || die "Адрес AmneziaWG отличается от установленного."
    fi
  fi
  if [[ "$mode" == amneziawg ]]; then
    panel_user="65534:65534"
  else
    require_controller_host
    panel_user="$(run_sudo_quiet stat -Lc '%u:%g' /var/lib/zerotier-one/authtoken.secret)"
    [[ "${panel_user}" =~ ^[0-9]+:[0-9]+$ ]] || die "Не удалось определить UID:GID владельца токена ZeroTier."
    run_sudo_quiet test -s /var/lib/zerotier-one/authtoken.secret || die "Отсутствует токен Controller."
    zt_api_get /controller/network | jq -e 'type == "array" or (type == "object" and (has("error") | not))' >/dev/null \
      || die "Не удалось получить список сетей Controller."
  fi
  [[ "$(dpkg --print-architecture)" == amd64 ]] || die "Orbit v${NAIT_ORBIT_VERSION} требует amd64."
  if command -v docker >/dev/null && run_sudo_quiet docker container inspect ztpanel_box >/dev/null 2>&1; then
    die "Обнаружена прежняя панель контроллера. Для теста используйте чистый VPS."
  fi
  if orbit_container_exists; then
    update_orbit "${panel_user}" "$mode"
    return 0
  fi
  run_sudo_quiet test ! -e "${dir}" || die "Каталог ${dir} уже существует. Проверьте его перед установкой."
  listeners="$(ss -H -ltn 'sport = :3000')"
  [[ -z "${listeners}" ]] || die "TCP 3000 занят. Освободите порт перед установкой Orbit."
  docker_plan="используется установленный Docker"
  if ! command -v docker >/dev/null 2>&1; then
    docker_plan="установка Docker Engine из официального APT-репозитория Docker"
  fi
  engine_plan="ZeroTier One и Controller работают на хосте."
  if [[ "$mode" != zerotier ]]; then
    [[ -c /dev/net/tun ]] || die "Для отдельного узла AmneziaWG требуется /dev/net/tun."
    verify_awg_bundle || die "Архив AmneziaWG отсутствует или повреждён."
    [[ -z "$(ss -H -lun "sport = :${endpoint##*:}")" ]] || die "Этот UDP-порт занят."
    [[ "$mode" != amneziawg ]] || engine_plan="Без ZeroTier."
    engine_plan+=" Отдельный orbit_awg 3.1, Docker публикует UDP ${endpoint##*:} на всех IPv4, адрес в профилях ${endpoint}. Проверьте сетевой экран хостинга."
  fi
  cat <<EOF

План установки Orbit ${NAIT_ORBIT_VERSION}:
- ${engine_plan}
- Docker: ${docker_plan}. Требуется Compose v2.
- Контейнер: ${NAIT_ORBIT_CONTAINER_NAME}, каталог: ${dir}
- Доступ через SSH-туннель к http://127.0.0.1:3000
EOF
  confirm "Развернуть Orbit по этому плану?" "N" || die "Установка Orbit отменена."
  build_dir="$(mktemp -d)"
  trap 'rm -f -- "${build_dir}/docker-compose.yml"; rmdir "${build_dir}"' EXIT
  prepare_orbit_build "${build_dir}" "${panel_user}" "$mode" "$endpoint"
  ensure_docker_for_orbit
  if [[ "$mode" != zerotier ]]; then build_awg_node; fi
  log_info "Собираю Orbit из исходников. При первом запуске Docker загрузит Node, Go и зависимости."
  run_sudo docker build -t "${NAIT_ORBIT_IMAGE}" "$(cd "${REPO_ROOT}/.." && pwd)"
  if [[ "$mode" != amneziawg ]]; then install_gateway_control "$panel_user"; fi
  run_sudo install -d -m 0700 "${dir}"
  run_sudo install -d -m 0700 -o "${panel_user%:*}" -g "${panel_user#*:}" "${dir}/data"
  if [[ "$mode" != zerotier ]]; then
    run_sudo install -d -m 0700 -o 0 -g 0 "${dir}/awg-state"
    run_sudo install -d -m 0750 -o 0 -g "${panel_user#*:}" "${dir}/awg-control"
  fi
  if [[ "$mode" != amneziawg ]]; then sync_orbit_moon; fi
  run_sudo install -m 0600 "${build_dir}/docker-compose.yml" "${compose}"
  run_sudo docker compose -f "${compose}" up -d --pull never || die "Ошибка запуска. Проверьте конфигурацию ${compose}."
  if [[ "$mode" != zerotier ]] && ! wait_for_awg_node; then
    run_sudo docker compose -f "${compose}" stop
    die "Узел AmneziaWG не готов. Проверьте docker logs orbit_awg."
  fi
  if ! wait_for_orbit; then
    run_sudo docker compose -f "${compose}" stop orbit
    die "Проверка Orbit на 127.0.0.1:3000 не прошла. Проверьте docker logs ${NAIT_ORBIT_CONTAINER_NAME}."
  fi
  log_info "Orbit запущена. Откройте http://127.0.0.1:3000 через SSH-туннель."
  echo "При первом входе создайте администратора."
)
