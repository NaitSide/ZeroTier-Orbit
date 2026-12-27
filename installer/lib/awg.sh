#!/usr/bin/env bash
# Independent lifecycle: only fresh AWG installations call build_awg_node.
# A panel upgrade must neither reload this image nor rewrite its state.
NAIT_AWG_ARCHIVE="amneziawg-3.1.20261116-linux-amd64.tar.gz"
NAIT_AWG_SHA256="88ac05ab847320a320da6400eec5be04fc51f2c0a69ec1c5867b595812e850ce"
NAIT_AWG_IMAGE="naitlab/orbit-awg:3.1.20261116-1"

verify_awg_bundle() {
  local archive="${REPO_ROOT}/bundle/${NAIT_AWG_ARCHIVE}"
  [[ -f "$archive" && ! -L "$archive" ]] || return 1
  python3 - "$archive" "$NAIT_AWG_SHA256" <<'PY'
import hashlib, sys
with open(sys.argv[1], 'rb') as archive:
    if hashlib.file_digest(archive, 'sha256').hexdigest() != sys.argv[2]:
        sys.exit(1)
PY
}

# Docker Engine with and without the containerd store may report different
# immutable IDs for the very same archive (index, manifest or config).
known_awg_image() {
  case "$1" in
    "sha256:b06de2f653c5a5a4d1462dc87deb689629a10ab11a13128e4cddd3e238cf2689 linux amd64" | \
    "sha256:bb8e5a98f59520be9c1ee545d39c82e7f69856542035712d924f82ff76370deb linux amd64" | \
    "sha256:c3e6afa054481ed30b04e5a6c17605fae615ce0f9d2756fc46e6c40986904241 linux amd64") return 0 ;;
    *) return 1 ;;
  esac
}

build_awg_node() {
  local base=amnezia-awg2:latest meta version
  local info='{{.Id}} {{.Os}} {{.Architecture}}'
  if run_sudo_quiet docker container inspect orbit_awg >/dev/null 2>&1; then
    die "Имя orbit_awg занято. Существующий контейнер сохранён."
  fi
  verify_awg_bundle || die "Ошибка SHA-256 архива AmneziaWG. Установка остановлена."
  if meta="$(run_sudo_quiet docker image inspect --format "$info" "$base" 2>/dev/null)"; then
    known_awg_image "$meta" || die "Локальный образ $base отличается от комплекта. Замена отменена."
  else
    run_sudo docker image load --input "${REPO_ROOT}/bundle/${NAIT_AWG_ARCHIVE}"
    meta="$(run_sudo_quiet docker image inspect --format "$info" "$base")"
    known_awg_image "$meta" || die "Неизвестный образ AmneziaWG."
  fi
  version="$(run_sudo_quiet docker run --rm --pull=never --network none --entrypoint awg "${meta%% *}" --version)"
  [[ "$version" == "amneziawg-tools v3.1.20260812 "* || "$version" == "amneziawg-tools v3.1.20260812" ]] \
    || die "Версия awg-tools отличается от проверенной."
  run_sudo docker build --pull=false -t "$NAIT_AWG_IMAGE" -f "${REPO_ROOT}/awg.Dockerfile" "$(cd "${REPO_ROOT}/.." && pwd)"
}

append_awg_node() {
  local file="$1" endpoint="$2" gid="$3" port="${2##*:}"
  [[ "$gid" =~ ^[0-9]+$ ]] || return 1
  cat >> "$file" <<EOF
  orbit_awg:
    container_name: orbit_awg
    image: ${NAIT_AWG_IMAGE}
    pull_policy: never
    restart: unless-stopped
    user: "0:${gid}"
    read_only: true
    cap_drop: [ALL]
    cap_add: [NET_ADMIN]
    security_opt: ["no-new-privileges:true"]
    devices:
      - /dev/net/tun:/dev/net/tun:rw
    sysctls:
      net.ipv4.ip_forward: "1"
      net.ipv4.conf.all.send_redirects: "0"
      net.ipv4.conf.default.send_redirects: "0"
    ports:
      - "0.0.0.0:${port}:${port}/udp"
    environment:
      ORBIT_AWG_ENDPOINT: "${endpoint}"
    volumes:
      - ./awg-state:/state
      - ./awg-control:/control
    tmpfs:
      - /run
      - /tmp
    healthcheck:
      test: ["CMD", "/usr/local/bin/orbit-awg", "health"]
      interval: 10s
      timeout: 5s
      retries: 3
      start_period: 5s
    labels:
      com.naitlab.component: orbit_awg
EOF
}

wait_for_awg_node() {
  local attempt
  for attempt in {1..30}; do
    if [[ "$(run_sudo_quiet docker inspect -f '{{.State.Health.Status}}' orbit_awg 2>/dev/null)" == healthy ]]; then
      return 0
    fi
    sleep 1
  done
  return 1
}
