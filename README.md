<p align="right"><a href="README.en.md"><kbd> English </kbd></a></p>

# <img src="website/static/img/orbit-heading.svg" width="48" height="48" alt=""> Orbit — панель управления сетями ZeroTier и AmneziaWG

![Обзор домашней сети, статус устройств и задержка](docs/screenshots/devices.png)

## Установка ZeroTier и Orbit

На сервере с **Ubuntu 24.04 amd64** выполни в Bash и выбери пункт **1**.

```bash
orbit=$(mktemp -d) &&
curl -fsSL https://github.com/NaitSide/ZeroTier-Orbit/archive/refs/heads/main.tar.gz |
  tar -xz -C "$orbit" --strip-components=1 &&
bash "$orbit/installer/install.sh"
```

[Первый вход](installer/README.md#первый-вход) · [Установка с AmneziaWG](installer/README.md#движки-сетей)

## Интерфейс

![Сети ZeroTier и AmneziaWG по группам](docs/screenshots/overview.png)

![Создание сети AmneziaWG и выбор подсети](docs/screenshots/settings.png)

![Участники сети, IP-адреса и разрешения](docs/screenshots/members.png)

![Пользователи панели и их роли](docs/screenshots/users.png)

---

На основе [ZTPanel](https://github.com/antonio-damaso/ztpanel) от Antônio Vicente и [Nait ZTR Installer](https://github.com/NaitSide/Nait_ZTR_Installer) · [MIT](LICENSE)
