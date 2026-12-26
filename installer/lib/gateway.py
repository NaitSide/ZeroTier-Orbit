#!/usr/bin/env python3
"""ZeroTier IPv4 gateway. No third-party Python modules are required."""
import contextlib
import datetime
import ipaddress
import json
import os
from pathlib import Path
import re
import shlex
import shutil
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.request

BASE = Path('/etc/naitlab/zerotier/gateway')
STATE = BASE / 'state.json'
TOKEN = Path('/var/lib/zerotier-one/authtoken.secret')
SCRIPT = Path('/usr/local/sbin/nait-ztr-gateway')
UNIT = Path('/etc/systemd/system/nait-ztr-gateway.service')
SYSCTL = Path('/etc/sysctl.d/90-nait-ztr-gateway.conf')
SERVICE = 'nait-ztr-gateway.service'
FWD = 'NAIT-ZTR-FWD'
LOCAL = 'NAIT-ZTR-IN'
BLOCKED = ('0.0.0.0/8', '10.0.0.0/8', '100.64.0.0/10', '127.0.0.0/8', '169.254.0.0/16',
           '172.16.0.0/12', '192.0.0.0/24', '192.168.0.0/16', '198.18.0.0/15',
           '224.0.0.0/4', '240.0.0.0/4')
NAT = 'NAIT-ZTR-NAT'
PRIVATE = tuple(ipaddress.IPv4Network(n) for n in ('10.0.0.0/8', '172.16.0.0/12', '192.168.0.0/16'))


class GatewayError(Exception):
    pass


def run(args, check=True):
    result = subprocess.run(args, text=True, capture_output=True, timeout=30)
    if check and result.returncode:
        raise GatewayError(f'{args[0]}: {result.stderr.strip()[:400] or "команда не выполнена"}')
    return result


def api(path, data=None, optional=False, method=None):
    try:
        token = TOKEN.read_text().strip()
        request = urllib.request.Request('http://127.0.0.1:9993/' + path,
            data=None if data is None else json.dumps(data).encode(), method=method,
            headers={'X-ZT1-Auth': token, 'Content-Type': 'application/json'})
        with urllib.request.urlopen(request, timeout=8) as response:
            return json.load(response)
    except urllib.error.HTTPError as error:
        if optional and error.code == 404:
            return None
        raise GatewayError(f'ZeroTier API: HTTP {error.code}.') from None
    except (OSError, ValueError) as error:
        raise GatewayError('Локальный API ZeroTier недоступен. Проверьте службу zerotier-one.') from error


def prerequisite():
    if not shutil.which('zerotier-cli'):
        raise GatewayError('ZeroTier не установлен. Сначала выберите пункт 1 (Controller) или 2 (клиент).')
    if run(['systemctl', 'is-active', '--quiet', 'zerotier-one'], check=False).returncode:
        raise GatewayError('Служба zerotier-one не запущена. Запустите её перед настройкой шлюза.')


def network_id(value):
    if not re.fullmatch('[0-9a-fA-F]{16}', value):
        raise GatewayError('Network ID должен содержать 16 шестнадцатеричных символов.')
    return value.lower()


def interface_name(value):
    if not re.fullmatch(r'[a-zA-Z0-9_.:-]{1,15}', value):
        raise GatewayError('Некорректное имя сетевого интерфейса.')
    return value


def local_networks():
    rows = api('network')
    if not isinstance(rows, list):
        raise GatewayError('Некорректный список локальных сетей ZeroTier.')
    return {r.get('nwid', r.get('id')): r for r in rows}


def subnet_from_network(row):
    candidates = set()
    for route in row.get('routes', []):
        if route.get('via'):
            continue
        try:
            net = ipaddress.IPv4Network(route.get('target', ''), strict=False)
        except ValueError:
            continue
        if 8 <= net.prefixlen <= 30 and any(net.subnet_of(p) for p in PRIVATE):
            candidates.add(net.with_prefixlen)
    if len(candidates) != 1:
        raise GatewayError('Для шлюза нужна одна однозначная IPv4-подсеть RFC1918 (/8–/30) с прямым маршрутом в выбранной сети.')
    return ipaddress.IPv4Network(candidates.pop())


def members(nwid):
    rows = api('controller/network/' + nwid + '/member')
    if isinstance(rows, dict):
        for node, value in rows.items():
            if not re.fullmatch('[0-9a-f]{10}', node):
                continue
            yield node, value if isinstance(value, dict) else api('controller/network/' + nwid + '/member/' + node)
    elif isinstance(rows, list):
        for row in rows:
            node = row if isinstance(row, str) else row.get('address', row.get('id', ''))
            if re.fullmatch('[0-9a-f]{10}', node):
                yield node, api('controller/network/' + nwid + '/member/' + node)


def check_overlap(subnet, zt_interface):
    routes = json.loads(run(['ip', '-j', '-4', 'route', 'show', 'table', 'main']).stdout)
    for route in routes:
        if route.get('dst', 'default') == 'default' or route.get('dev') == zt_interface:
            continue
        try:
            other = ipaddress.IPv4Network(route['dst'], strict=False)
        except (ValueError, KeyError):
            continue
        # Ignore default-equivalent VPN routes, but reject overlapping LANs.
        if other.prefixlen > 1 and subnet.overlaps(other):
            raise GatewayError(f'Подсеть {subnet} пересекается с маршрутом {other} на {route.get("dev", "?")}. Выберите другую сеть.')


def plan(nwid):
    prerequisite()
    network_id(nwid)
    managed = api('controller/network')
    if nwid not in managed:
        raise GatewayError('Выберите сеть локального контроллера.')
    local = local_networks().get(nwid)
    row = api('controller/network/' + nwid)
    if row.get('private') is not True:
        raise GatewayError('Для интернет-шлюза нужна частная сеть.')
    subnet = subnet_from_network(row)
    address = str(subnet[1])
    node = api('status')['address']
    if not re.fullmatch('[0-9a-f]{10}', node) or not nwid.startswith(node):
        raise GatewayError('Некорректный адрес контроллера.')
    for member_id, member in members(nwid):
        if member_id != node and address in member.get('ipAssignments', []):
            raise GatewayError('Адрес шлюза уже занят.')
    zt_interface = (local or {}).get('portDeviceName')
    if zt_interface:
        interface_name(zt_interface)
    check_overlap(subnet, zt_interface)
    defaults = json.loads(run(['ip', '-j', '-4', 'route', 'show', 'default']).stdout)
    if len(defaults) != 1 or not defaults[0].get('dev'):
        raise GatewayError('Не удалось однозначно определить внешний интерфейс.')
    wan = interface_name(defaults[0]['dev'])
    if wan == zt_interface or wan.startswith(('zt', 'docker', 'veth')):
        raise GatewayError('Внешний интерфейс не должен быть интерфейсом ZeroTier или Docker.')
    run(['ip', 'link', 'show', 'dev', wan])
    return {'network': nwid, 'controller': True, 'node': node,
            'current_defaults': default_routes(row.get('routes', [])),
            'subnet': subnet.with_prefixlen, 'gateway': address,
            'zt_interface': zt_interface, 'wan_interface': wan}


def default_routes(routes):
    return [r for r in routes if r.get('target') == '0.0.0.0/0']


def exit_route(address):
    return {'target': '0.0.0.0/0', 'via': address}


def publish_default_route(p):
    path = 'controller/network/' + p['network']
    row = api(path)
    routes = row.get('routes', [])
    if (row.get('private') is not True or len(routes) != 1
            or subnet_from_network(row).with_prefixlen != p['subnet']):
        raise GatewayError('Конфигурация сети изменилась во время настройки шлюза.')
    desired = exit_route(p['gateway'])
    api(path, {'routes': routes + [desired]})
    if default_routes(api(path).get('routes', [])) != [desired]:
        raise GatewayError('Controller не подтвердил маршрут по умолчанию.')


def restore_default_route(nwid, change):
    if not change:
        return True
    path = 'controller/network/' + nwid
    routes = api(path).get('routes', [])
    # Never overwrite routes edited by the administrator after our installation.
    if default_routes(routes) == change['before']:
        return True
    if default_routes(routes) != [change['installed']]:
        return False
    api(path, {'routes': [r for r in routes if r.get('target') != '0.0.0.0/0'] + change['before']})
    if default_routes(api(path).get('routes', [])) != change['before']:
        raise GatewayError('Контроллер не подтвердил восстановление маршрута.')
    return True


def write(path, content, mode):
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_suffix(path.suffix + '.new')
    temporary.write_text(content)
    temporary.chmod(mode)
    temporary.replace(path)


def firewall_script(p):
    zt, wan, subnet = (shlex.quote(p[k]) for k in ('zt_interface', 'wan_interface', 'subnet'))
    # Preserve any services an existing member intentionally offers on this LAN.
    # A newly joined gateway only needs to forward traffic, not expose host ports.
    protect = 'yes' if p.get('protect_host') else 'no'
    return f'''#!/bin/sh
# Managed by Orbit. Only its dedicated chains are modified.
set -eu
ipt() {{ /usr/sbin/iptables -w "$@"; }}
chain() {{ ipt -t "$1" -nL "$2" >/dev/null 2>&1 || ipt -t "$1" -N "$2"; }}
rule() {{ table="$1"; shift; ipt -t "$table" -C "$@" 2>/dev/null || ipt -t "$table" -A "$@"; }}
unhook() {{ while ipt -t "$1" -C "$2" -j "$3" 2>/dev/null; do ipt -t "$1" -D "$2" -j "$3"; done; }}
drop_chain() {{ if ipt -t "$1" -nL "$2" >/dev/null 2>&1; then ipt -t "$1" -F "$2"; ipt -t "$1" -X "$2"; fi; }}
case "${{1:-start}}" in
start)
  if [ "{protect}" = yes ]; then
    chain filter {LOCAL}
    rule filter {LOCAL} -i {zt} -m conntrack --ctstate ESTABLISHED,RELATED -j RETURN
    rule filter {LOCAL} -i {zt} -p icmp -j RETURN
    rule filter {LOCAL} -i {zt} -j DROP
    ipt -t filter -C INPUT -j {LOCAL} 2>/dev/null || ipt -t filter -I INPUT 1 -j {LOCAL}
  fi
  chain nat {NAT}
  chain filter {FWD}
  rule nat {NAT} -s {subnet} -o {wan} -j MASQUERADE
  for dest in {' '.join(BLOCKED)}; do
    rule filter {FWD} -i {zt} -d "$dest" -j DROP
  done
  rule filter {FWD} -i {zt} -o {wan} -s {subnet} -j ACCEPT
  rule filter {FWD} -i {zt} -j DROP
  rule filter {FWD} -i {wan} -o {zt} -d {subnet} -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT
  ipt -t filter -C FORWARD -j {FWD} 2>/dev/null || ipt -t filter -I FORWARD 1 -j {FWD}
  rule nat POSTROUTING -j {NAT}
  /usr/sbin/sysctl -w net.ipv4.ip_forward=1 >/dev/null
  ;;
stop)
  unhook filter FORWARD {FWD}
  unhook nat POSTROUTING {NAT}
  drop_chain filter {FWD}
  drop_chain nat {NAT}
  if [ "{protect}" = yes ]; then
    unhook filter INPUT {LOCAL}
    drop_chain filter {LOCAL}
  fi
  ;;
*) exit 2 ;;
esac
'''


def unit_text():
    return f'''[Unit]
Description=Nait ZTR ZeroTier IPv4 internet gateway
After=network-online.target zerotier-one.service ufw.service docker.service
Wants=network-online.target zerotier-one.service

[Service]
Type=oneshot
ExecStart={SCRIPT} start
ExecStop={SCRIPT} stop
RemainAfterExit=yes

[Install]
WantedBy=multi-user.target
'''


def load_state():
    if not STATE.exists():
        return None
    state = json.loads(STATE.read_text())
    if state.get('owner') != 'Nait_ZTR_Installer' or state.get('schema') != 1:
        raise GatewayError('Неизвестный формат состояния шлюза. Автоматическое изменение запрещено.')
    network_id(state['network'])
    interface_name(state['zt_interface'])
    interface_name(state['wan_interface'])
    return state


def backup_dir():
    stamp = datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%S%fZ')
    path = BASE / 'backups' / stamp
    path.mkdir(parents=True, mode=0o700)
    return path


def restore_membership(p, previous_local, previous_member):
    if previous_local is None:
        api('network/' + p['network'], method='DELETE', optional=True)
    if p['controller']:
        member_path = 'controller/network/' + p['network'] + '/member/' + p['node']
        if previous_member is None:
            api(member_path, method='DELETE', optional=True)
        else:
            payload = {k: previous_member[k] for k in ('authorized', 'ipAssignments', 'noAutoAssignIps', 'name') if k in previous_member}
            payload.setdefault('name', '')
            api(member_path, payload)
    if previous_local is not None:
        api('network/' + p['network'], {k: previous_local[k] for k in ('allowManaged', 'allowDefault') if k in previous_local})


def cleanup_files():
    for path in (UNIT, SCRIPT, SYSCTL, STATE):
        path.unlink(missing_ok=True)
    run(['systemctl', 'daemon-reload'])


def disable():
    state = load_state()
    if not state:
        return {'configured': False, 'message': 'Шлюз не настроен.'}
    backup = backup_dir()
    shutil.copyfile(STATE, backup / 'disabled-state.json')
    # ExecStop removes only this installer's chains and hooks.
    run(['systemctl', 'disable', '--now', SERVICE])
    if SCRIPT.exists():
        run([str(SCRIPT), 'stop'])
    restored = restore_default_route(state['network'], state.get('route_change'))
    if state.get('restore_on_disable'):
        before = json.loads((Path(state['backup']) / 'before.json').read_text())
        restore_membership(state, before['local'], before['member'])
    cleanup_files()
    return {'configured': False, 'warning': not restored or not state.get('route_change')}


def apply(nwid, expected_subnet):
    p = plan(nwid)
    if p['subnet'] != str(expected_subnet) or p['current_defaults'] or load_state():
        raise GatewayError('Gateway configuration changed. Refresh before retrying.')
    for command in ('iptables', 'iptables-save', 'sysctl', 'systemctl', 'ip'):
        if not shutil.which(command):
            raise GatewayError(f'Не найдена команда {command}. Установите необходимый системный пакет перед настройкой шлюза.')
    for path in (SCRIPT, UNIT, SYSCTL):
        if path.exists():
            raise GatewayError(f'Уже существует {path}, но нет состояния установщика. Чужие файлы не перезаписываются.')
    for table, chain in (('filter', FWD), ('filter', LOCAL), ('nat', NAT)):
        if run(['iptables', '-w', '-t', table, '-nL', chain], check=False).returncode == 0:
            raise GatewayError(f'Цепочка {chain} уже существует. Без состояния установщика она не изменяется.')
    saved_local = local_networks().get(p['network'])
    p['protect_host'] = saved_local is None
    member_path = 'controller/network/' + p['network'] + '/member/' + p['node']
    saved_member = api(member_path, optional=True) if p['controller'] else None
    backup = backup_dir()
    write(backup / 'before.json', json.dumps({'local': saved_local, 'member': saved_member}, indent=2), 0o600)
    write(backup / 'iptables.rules', run(['iptables-save']).stdout, 0o600)
    route_change = None
    try:
        if p['controller']:
            subnet = ipaddress.IPv4Network(p['subnet'])
            retained = [a for a in (saved_member or {}).get('ipAssignments', [])
                if ipaddress.ip_address(a).version == 6 or ipaddress.ip_address(a) not in subnet]
            payload = {'authorized': True, 'noAutoAssignIps': True, 'ipAssignments': [p['gateway']] + retained}
            if not (saved_member or {}).get('name'):
                payload['name'] = socket.gethostname()[:128]
            api(member_path, payload)
        api('network/' + p['network'], {'allowManaged': True, 'allowDefault': False})
        for _ in range(30):
            local = local_networks().get(p['network'], {})
            addresses = [a.split('/')[0] for a in local.get('assignedAddresses', [])]
            if local.get('status') == 'OK' and p['gateway'] in addresses and local.get('portDeviceName'):
                p['zt_interface'] = interface_name(local['portDeviceName'])
                if not p['zt_interface'].startswith('zt') or p['zt_interface'] == p['wan_interface']:
                    raise GatewayError('Не удалось определить интерфейс ZeroTier.')
                break
            time.sleep(1)
        else:
            raise GatewayError('Узел не получил адрес шлюза за 30 секунд. Проверьте авторизацию и доступность Controller/Moon.')
        check_overlap(ipaddress.IPv4Network(p['subnet']), p['zt_interface'])
        state = dict(p, owner='Nait_ZTR_Installer', schema=1, backup=str(backup), restore_on_disable=True)
        write(STATE, json.dumps(state, indent=2), 0o600)
        write(SCRIPT, firewall_script(p), 0o755)
        write(SYSCTL, '# Managed by Orbit\nnet.ipv4.ip_forward=1\n', 0o644)
        write(UNIT, unit_text(), 0o644)
        run(['systemctl', 'daemon-reload'])
        run(['systemctl', 'enable', '--now', SERVICE])
        result = status()
        if not result['active'] or not result['rules_present'] or not result['ipv4_forwarding']:
            raise GatewayError('Служба шлюза или её правила не прошли проверку.')
        # Persist the intended route before publishing it, including across a power loss.
        state['route_change'] = {'before': [], 'installed': exit_route(p['gateway'])}
        write(STATE, json.dumps(state, indent=2), 0o600)
        route_change = state['route_change']
        publish_default_route(p)
        return result
    except Exception as error:
        cleanup_errors = []
        if route_change:
            try:
                if not restore_default_route(p['network'], route_change):
                    cleanup_errors.append('маршрут был изменён вручную; проверьте Routes')
            except Exception:
                cleanup_errors.append('не удалось восстановить маршрут на Controller')
        if UNIT.exists():
            try:
                run(['systemctl', 'disable', '--now', SERVICE])
            except Exception:
                cleanup_errors.append('проверьте остановку службы шлюза')
        if SCRIPT.exists():
            try:
                run([str(SCRIPT), 'stop'])
            except Exception:
                cleanup_errors.append('не удалось удалить правила шлюза')
        try:
            restore_membership(p, saved_local, saved_member)
        except Exception:
            cleanup_errors.append('проверьте восстановление членства узла на Controller')
        if not cleanup_errors:
            cleanup_files()
        suffix = '; '.join(cleanup_errors) or 'изменения шлюза отменены; общий ip_forward сохранён'
        raise GatewayError(f'{error}; {suffix}. Резервная копия: {backup}') from error


def status():
    state = load_state()
    if not state:
        if any(path.exists() for path in (UNIT, SCRIPT, SYSCTL)):
            raise GatewayError('Обнаружена неполная конфигурация шлюза.')
        return {'configured': False, 'active': False}
    active = run(['systemctl', 'is-active', '--quiet', SERVICE], check=False).returncode == 0
    rules = [
        ['iptables', '-w', '-t', 'filter', '-C', 'FORWARD', '-j', FWD],
        ['iptables', '-w', '-t', 'nat', '-C', 'POSTROUTING', '-j', NAT],
        ['iptables', '-w', '-t', 'nat', '-C', NAT, '-s', state['subnet'], '-o', state['wan_interface'], '-j', 'MASQUERADE'],
        ['iptables', '-w', '-C', FWD, '-i', state['zt_interface'], '-o', state['wan_interface'], '-s', state['subnet'], '-j', 'ACCEPT'],
        ['iptables', '-w', '-C', FWD, '-i', state['wan_interface'], '-o', state['zt_interface'], '-d', state['subnet'], '-m', 'conntrack', '--ctstate', 'ESTABLISHED,RELATED', '-j', 'ACCEPT'],
    ]
    if state.get('restore_on_disable'):
        zt = state['zt_interface']
        rules.append(['iptables', '-w', '-C', FWD, '-i', zt, '-j', 'DROP'])
        for dest in BLOCKED:
            rules.append(['iptables', '-w', '-C', FWD, '-i', zt, '-d', dest, '-j', 'DROP'])
        if state.get('protect_host'):
            rules.extend([['iptables', '-w', '-C', 'INPUT', '-j', LOCAL],
                          ['iptables', '-w', '-C', LOCAL, '-i', zt, '-j', 'DROP']])
    present = all(run(args, check=False).returncode == 0 for args in rules)
    return dict(state, configured=True, active=active, rules_present=present,
        ipv4_forwarding=run(['sysctl', '-n', 'net.ipv4.ip_forward']).stdout.strip() == '1')


def control(request):
    if not isinstance(request, dict) or set(request) != {'action', 'network'}:
        return {'error': 'Invalid gateway request.'}
    action, nwid = request['action'], request['network']
    previous = load_state()
    if action == 'guard':
        return public_state(previous or status())
    if action == 'enable':
        if previous:
            return {'error': 'Disable the current gateway first.'}
        network_id(nwid)
        row = api('controller/network/' + nwid)
        if row.get('private') is not True:
            return {'error': 'Select a private network.'}
        if default_routes(row.get('routes', [])):
            return {'error': 'This network already has a default route.'}
        try:
            subnet = subnet_from_network(row)
        except GatewayError:
            return {'error': 'Configure one private IPv4 subnet first.'}
        if len(row.get('routes', [])) != 1 or row['routes'][0].get('via'):
            return {'error': 'Choose a network without additional routed destinations.'}
        for pool in row.get('ipAssignmentPools', []):
            first, last = (ipaddress.ip_address(pool[k]) for k in ('ipRangeStart', 'ipRangeEnd'))
            if first.version == 4 and first <= subnet[1] <= last:
                return {'error': 'Exclude the gateway address from the automatic pool.'}
        apply(nwid, subnet)
    elif action == 'disable':
        if not previous or network_id(nwid) != previous['network']:
            return {'error': 'Gateway state changed. Refresh and retry.'}
        return disable()
    elif action != 'status':
        return {'error': 'Invalid gateway request.'}
    state = status()
    result = public_state(state)
    if state['configured']:
        result['healthy'] = False
        with contextlib.suppress(GatewayError, KeyError):
            network = api('controller/network/' + state['network'])
            local = local_networks()[state['network']]
            result['healthy'] = (state['active'] and state['rules_present'] and state['ipv4_forwarding']
                and network.get('private') is True and local.get('status') == 'OK'
                and local.get('portDeviceName') == state['zt_interface']
                and state['gateway'] in [addr.split('/')[0] for addr in local.get('assignedAddresses', [])]
                and default_routes(network.get('routes', [])) == [exit_route(state['gateway'])])
    return result


def public_state(state):
    if not state or state.get('configured') is False:
        return {'configured': False}
    return {'configured': True, **{k: state[k] for k in ('network', 'node', 'gateway')}}


def main():
    import fcntl
    os.umask(0o077)
    if sys.argv[1:] == ['status']:
        print(json.dumps(status()))
        return
    if sys.argv[1:] != ['--socket'] or os.geteuid() != 0:
        raise GatewayError('Use Orbit settings to manage the internet gateway.')
    # Only a connected AF_UNIX stream from the systemd socket unit.
    with socket.fromfd(0, socket.AF_UNIX, socket.SOCK_STREAM) as conn:
        conn.settimeout(4)
        line = conn.makefile('rb').readline(512)
        if not line.endswith(b'\n'):
            return
    with open('/run/orbit-gateway/control.lock', 'a') as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        try:
            response = control(json.loads(line))
        except Exception as error:
            print(f'Gateway operation failed: {error}', file=sys.stderr)
            response = {'error': 'Gateway operation failed. Refresh and check the host journal.'}
        print(json.dumps(response), flush=True)


if __name__ == '__main__':
    try:
        main()
    except (GatewayError, OSError, ValueError, KeyError) as error:
        print(f'[ОШИБКА] {error}', file=sys.stderr)
        sys.exit(1)
