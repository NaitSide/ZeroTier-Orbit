#!/usr/bin/env bash
# Run from the repository root. No sudo, Docker, real controller or network.
set -euo pipefail
REPO_ROOT=installer
source installer/lib/common.sh
source installer/lib/orbit.sh
source installer/lib/controller.sh

dir="$(mktemp -d)"
file="$dir/docker-compose.yml"
trap 'rm -f -- "$file"; rmdir "$dir"' EXIT
[[ "$NAIT_ORBIT_VERSION" == "$NAIT_ZTR_INSTALLER_VERSION" ]]
grep -Fqx "const orbitVersion = \"${NAIT_ORBIT_VERSION}\"" internal/api/gateway.go
verify_awg_bundle
if known_awg_image 'sha256:unknown linux amd64'; then exit 1; fi
for mode in zerotier both amneziawg; do
  prepare_orbit_build "$dir" 65534:65534 "$mode" 192.0.2.1:51820
  grep -Fqx "    image: $NAIT_ORBIT_IMAGE" "$file"
  grep -Fqx "      ORBIT_ENGINES: $mode" "$file"
  grep -Fqx '      ORBIT_LISTEN: "127.0.0.1:3000"' "$file"
  grep -Fqx '    cap_drop: [ALL]' "$file"
  if [[ "$mode" == amneziawg ]]; then
    if grep -Eq 'ORBIT_ZT_|authtoken|gateway|moon' "$file"; then exit 1; fi
  else
    grep -Fq 'ORBIT_ZT_AUTHTOKEN' "$file"
  fi
  if [[ "$mode" == zerotier ]]; then
    if grep -Fq ORBIT_AWG_ENDPOINT "$file"; then exit 1; fi
  else
    grep -Fqx '      ORBIT_AWG_ENDPOINT: "192.0.2.1:51820"' "$file"
    grep -Fqx '      ORBIT_AWG_SOCKET: /run/orbit-awg/orbit.sock' "$file"
    grep -Fqx '      - ./awg-control:/run/orbit-awg:ro' "$file"
    grep -Fqx '      - "0.0.0.0:51820:51820/udp"' "$file"
    grep -Fqx '      - ./awg-state:/state' "$file"
    grep -Fqx '    cap_add: [NET_ADMIN]' "$file"
    if grep -Eq 'privileged:|docker.sock|SYS_MODULE|depends_on:' "$file"; then exit 1; fi
    before="$(sed -n '/^  orbit_awg:/,$p' "$file")"
    [[ -n "$before" ]]
    sed -i 's|^    image: naitlab/orbit:.*|    image: naitlab/orbit:0.1.27|;s|^      com.naitlab.version: .*|      com.naitlab.version: "0.1.27"|' "$file"
    (run_sudo() { "$@"; }; rewrite_orbit_service "$file" orbit "$NAIT_ORBIT_VERSION")
    grep -Fqx "    image: $NAIT_ORBIT_IMAGE" "$file"
    grep -Fqx "      com.naitlab.version: \"${NAIT_ORBIT_VERSION}\"" "$file"
    [[ "$(sed -n '/^  orbit_awg:/,$p' "$file")" == "$before" ]]
  fi
  echo "$mode $NAIT_ORBIT_IMAGE OK"
done
for bad in 0.0.0.0:51820 300.1.1.1:51820 192.0.2.1:22 192.0.2.1:65536 '192.0.2.1:51820"'; do
  if validate_awg_endpoint "$bad"; then exit 1; fi
done

# Follow the fresh installation branch through the real argument forwarding.
preflight_common() { :; }
orbit_container_exists() { return 1; }
is_controller_host() { return 1; }
confirm() { return 0; }
install_zerotier() { controller=yes; }
ensure_zerotier_service() { :; }
enable_local_controller() { :; }
install_orbit() { selected="$*"; }
controller=no
install_awg_interactive amneziawg 192.0.2.1:51820
[[ "$selected" == 'amneziawg 192.0.2.1:51820' && "$controller" == no ]]
install_awg_interactive both 192.0.2.1:51820 >/dev/null
[[ "$selected" == 'both 192.0.2.1:51820' && "$controller" == yes ]]
echo 'CLI modes OK'
