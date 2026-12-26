#!/usr/bin/env bash

gateway_backend() {
  run_sudo_quiet python3 "${REPO_ROOT}/lib/gateway.py" "$@"
}

gateway_print_status() {
  local state
  echo "Шлюз ZeroTier (IPv4):"
  if ! command -v python3 >/dev/null 2>&1 || ! command -v jq >/dev/null 2>&1; then
    echo "- Для проверки требуются python3 и jq."
    return 0
  fi
  if ! state="$(gateway_backend status)"; then
    echo "- Не удалось проверить состояние шлюза."
    return 0
  fi
  if [[ "$(jq -r '.configured' <<< "${state}")" != true ]]; then
    echo "- Не настроен."
    return 0
  fi
  jq -r '"- Сеть: \(.network)", "- Адрес шлюза: \(.gateway)", "- Подсеть: \(.subnet)", "- Интерфейсы: \(.zt_interface) → \(.wan_interface)", "- Служба активна: \(.active)", "- Правила на месте: \(.rules_present)", "- IPv4 forwarding: \(.ipv4_forwarding)"' <<< "${state}"
}

# Start only the control socket. The forwarding service is created on explicit
# confirmation in Orbit, never as an installation or update side effect.
install_gateway_control() {
  local uid="${1%%:*}" dir=/etc/systemd/system
  [[ "$uid" =~ ^[0-9]+$ ]] || die "Invalid Orbit UID."
  run_sudo install -d -m 0755 /usr/local/lib/orbit
  run_sudo install -m 0644 "$REPO_ROOT/lib/gateway.py" /usr/local/lib/orbit/gateway.py
  run_sudo_quiet tee "$dir/orbit-gateway.socket" >/dev/null <<EOF
[Unit]
Description=Orbit gateway control socket
Before=docker.service

[Socket]
ListenStream=/run/orbit-gateway/control.sock
SocketUser=$uid
SocketMode=0600
DirectoryMode=0755
Accept=yes
MaxConnections=8
RemoveOnStop=yes

[Install]
WantedBy=sockets.target
EOF
  run_sudo_quiet tee "$dir/orbit-gateway@.service" >/dev/null <<'EOF'
[Unit]
Description=Orbit gateway request

[Service]
ExecStart=/usr/bin/python3 -I -B /usr/local/lib/orbit/gateway.py --socket
StandardInput=socket
StandardOutput=socket
StandardError=journal
NoNewPrivileges=yes
PrivateTmp=yes
ProtectHome=yes
UMask=0077
EOF
  run_sudo systemctl daemon-reload
  run_sudo systemctl enable orbit-gateway.socket
  run_sudo systemctl restart orbit-gateway.socket
  run_sudo_quiet test -S /run/orbit-gateway/control.sock
}
