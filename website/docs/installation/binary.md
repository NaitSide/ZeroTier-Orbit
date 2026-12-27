---
sidebar_position: 2
---

# Prebuilt binary

Each [release](https://github.com/NaitSide/zerotier-orbit/releases/latest)
ships a single, statically-linked `orbit-linux-amd64` binary (the
Vue frontend is embedded in it) alongside the `Dockerfile`:

```sh
curl -fLO https://github.com/NaitSide/zerotier-orbit/releases/latest/download/orbit-linux-amd64
chmod +x orbit-linux-amd64

ORBIT_ZT_AUTHTOKEN=/var/lib/zerotier-one/authtoken.secret \
ORBIT_LISTEN=127.0.0.1:8787 ORBIT_DATA_DIR=./data \
./orbit-linux-amd64
```

Open http://127.0.0.1:8787 on the same host or through an SSH tunnel. On first run, with no users yet, Orbit serves
a setup page instead of the login screen — pick the owner username
and password there (the page also shows whether it could reach the
ZeroTier controller) and you're logged straight in.

See [Configuration](../configuration) for the environment variables
Orbit accepts.
