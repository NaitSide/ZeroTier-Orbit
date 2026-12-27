"""Run a disposable, offline Orbit LAN test with the two already built images."""
import http.cookiejar
import ipaddress
import json
import os
from pathlib import Path
import secrets
import subprocess
import sys
import tempfile
import time
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
NETWORKS = ["10.77.7.0/24", "10.77.8.0/24"]
CLIENTS = {"a": "10.77.7.1", "b": "10.77.7.2", "c": "10.77.8.1", "d": "10.77.8.2"}


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


def isolated(model):
    """Use only the generated services. No host networking, ports or production paths."""
    services = model["services"]
    require(set(services) == {"orbit", "orbit_awg"}, "unexpected services")
    for service in services.values():
        for key in ("container_name", "network_mode", "networks", "ports", "restart"):
            service.pop(key, None)
        service["pull_policy"] = "never"
    panel, node = services["orbit"], services["orbit_awg"]
    panel["environment"]["ORBIT_LISTEN"] = "0.0.0.0:3000"
    panel["volumes"] = ["./data:/data", "./awg-control:/run/orbit-awg:ro"]
    node["volumes"] = ["./awg-state:/state", "./awg-control:/control"]
    for name in CLIENTS:
        services[name] = {
            "image": node["image"], "pull_policy": "never",
            "entrypoint": ["/bin/sleep", "3600"], "read_only": True,
            "tmpfs": ["/run", "/tmp"], "devices": ["/dev/net/tun:/dev/net/tun:rw"],
            "cap_drop": ["ALL"], "cap_add": ["NET_ADMIN", "NET_RAW"],
            "security_opt": ["no-new-privileges:true"],
        }
    return {"services": services, "networks": {"default": {"internal": True}}}


def lab(directory):
    project = "orbitlab" + secrets.token_hex(6)
    source = directory / "docker-compose.yml"
    plan = directory / "lab.json"
    compose = ["docker", "compose", "-p", project, "-f", str(plan)]
    subprocess.run(["bash", "-ec", """
        REPO_ROOT=installer
        source installer/lib/common.sh
        source installer/lib/orbit.sh
        prepare_orbit_build "$1" 65534:65534 amneziawg 192.0.2.1:51820
    """, "lab", str(directory)], cwd=ROOT, check=True)
    raw = subprocess.check_output(["docker", "compose", "-p", project, "-f", str(source),
                                   "config", "--format", "json"])
    model = isolated(json.loads(raw))
    plan.write_text(json.dumps(model))
    for name in ("data", "awg-control", "awg-state"):
        (directory / name).mkdir(mode=0o700)
    os.chown(directory / "data", 65534, 65534)
    os.chown(directory / "awg-control", 0, 65534)
    (directory / "awg-control").chmod(0o750)

    def dc(*args, data=None, check=True):
        return subprocess.run([*compose, *args], input=data, capture_output=True,
                              check=check, timeout=90)

    def info(name):
        ident = dc("ps", "-q", name).stdout.decode().strip()
        meta = json.loads(subprocess.check_output(["docker", "inspect", ident]))[0]
        network, = meta["NetworkSettings"]["Networks"].values()
        return str(ipaddress.IPv4Address(network["IPAddress"])), meta["State"]["StartedAt"]

    session = urllib.request.build_opener(urllib.request.ProxyHandler({}),
        urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))

    def api(path, body=None, method=None):
        data = json.dumps(body).encode() if body is not None else None
        req = urllib.request.Request("http://" + info("orbit")[0] + ":3000/api/" + path,
            data=data, method=method, headers={"Content-Type": "application/json",
                                               "X-Orbit-Action": "enroll"})
        with session.open(req, timeout=15) as response:
            if response.headers.get_content_type() == "application/octet-stream":
                return response.read().decode()
            raw = response.read()
            return json.loads(raw) if raw else None

    def ping(src, dst, allowed=True):
        for _ in range(5 if allowed else 1):
            code = dc("exec", "-T", src, "ping", "-c", "1", "-W", "2",
                      CLIENTS[dst], check=False).returncode
            if code == 0:
                require(allowed, "unexpected connectivity")
                return
        require(not allowed and code == 1, "unexpected ping result")

    try:
        dc("up", "-d", "--wait", "--wait-timeout", "65", "--pull", "never")
        node, started = info("orbit_awg")
        owner = {"username": "lab", "password": secrets.token_hex(24)}
        api("setup", owner)
        paths = []
        for i, prefix in enumerate(NETWORKS):
            net = api("networks", {"name": "lab" + str(i), "engine": "amneziawg", "subnet": prefix})
            paths.append("networks/" + net["nwid"])
        for name, addr in CLIENTS.items():
            path = paths[0 if name in "ab" else 1]
            profile = api(path + "/devices", {"name": name, "ip": addr})
            require("HeaderProtectionKey = " in profile and "DNS =" not in profile and
                    "AllowedIPs = " + addr.rsplit(".", 1)[0] + ".0/24" in profile, "profile")
            # Deliberately allow both LANs at each lab client. The negative
            # tests must exercise the node's policy, not the client routes.
            lines = []
            for line in profile.splitlines():
                if line.startswith(("Address =", "MTU =")):
                    continue
                if line.startswith("AllowedIPs ="):
                    line = "AllowedIPs = " + ", ".join(NETWORKS)
                if line.startswith("Endpoint ="):
                    line = "Endpoint = " + node + ":51820"
                lines.append(line)
            # Profile travels on stdin only. No secret in logs, args or host files.
            dc("exec", "-T", name, "sh", "-ec", """
                umask 077
                cat > /run/config
                amneziawg-go awg0
                awg setconf awg0 /run/config
                rm /run/config
                ip addr add "$1/32" dev awg0
                ip link set awg0 mtu 1380 up
                ip route add 10.77.7.0/24 dev awg0
                ip route add 10.77.8.0/24 dev awg0
            """, "client", addr, data=("\n".join(lines)+"\n").encode())
        ping("a", "b")
        ping("b", "a")
        ping("c", "d")
        ping("a", "c", False)
        ping("d", "b", False)
        devices = api(paths[0] + "/members")
        require(len(devices) == 2 and all(d["recentHandshake"] for d in devices), "handshakes")
        dc("stop", "orbit")
        ping("a", "b")
        ping("b", "a")
        dc("up", "-d", "--wait", "--no-deps", "--force-recreate", "orbit")
        require(info("orbit_awg") == (node, started), "node restarted with panel")
        api("login", owner)
        peer = next(d["address"] for d in devices if d["name"] == "b")
        api(paths[0] + "/devices/" + peer, method="DELETE")
        ping("a", "b", False)
        ping("c", "d")
        dc("restart", "orbit_awg")
        for _ in range(30):
            if dc("exec", "-T", "orbit_awg", "/usr/local/bin/orbit-awg", "health", check=False).returncode == 0:
                break
            time.sleep(1)
        else:
            raise RuntimeError("node did not recover")
        require(len(api(paths[0] + "/members")) == 1, "revocation did not persist")
        print("OK: 4 clients, 2 LANs, isolation, panel stop/recreate, revocation, node restart")
    finally:
        dc("down", "--volumes", "--timeout", "5")


if __name__ == "__main__":
    if sys.argv[1:] != ["--run"] or not sys.platform.startswith("linux") or os.geteuid() != 0:
        sys.exit("Run on a disposable Linux Docker host with the built images: sudo python3 installer/test-awg-docker.py --run")
    with tempfile.TemporaryDirectory(prefix="orbit-lab-") as work:
        lab(Path(work))
