<p align="right"><a href="README.md"><kbd> Русский </kbd></a></p>

# <img src="website/static/img/orbit-heading.svg" width="48" height="48" alt=""> Orbit — a self-hosted dashboard for ZeroTier and AmneziaWG

![Home network overview with device status and latency](docs/screenshots/devices-en.png)

## Install ZeroTier and Orbit

Run this in Bash on an **Ubuntu 24.04 amd64** server and choose option **1**.

```bash
orbit=$(mktemp -d) &&
curl -fsSL https://github.com/NaitSide/ZeroTier-Orbit/archive/refs/heads/main.tar.gz |
  tar -xz -C "$orbit" --strip-components=1 &&
ORBIT_LANG=en bash "$orbit/installer/install.sh"
```

[First sign-in](installer/README.md#first-sign-in) · [Install with AmneziaWG](installer/README.md#install-with-amneziawg)

## Screenshots

![ZeroTier and AmneziaWG networks by group](docs/screenshots/overview-en.png)

![Creating an AmneziaWG network and choosing a subnet](docs/screenshots/settings-en.png)

![Network members, IP addresses and access controls](docs/screenshots/members-en.png)

![Dashboard users and roles](docs/screenshots/users-en.png)

---

Based on [ZTPanel](https://github.com/antonio-damaso/ztpanel) by Antônio Vicente and [Nait ZTR Installer](https://github.com/NaitSide/Nait_ZTR_Installer) · [MIT](LICENSE)
