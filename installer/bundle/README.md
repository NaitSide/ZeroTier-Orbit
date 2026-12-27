# Серверный образ AmneziaWG

Для установки 0.1.28 на Linux amd64 используется неизменённый образ из комплекта Nait-AWG 0.1.4. В нём находятся оригинальный [amneziawg-go v3.1.20261116](https://github.com/amnezia-vpn/amneziawg-go/tree/v3.1.20261116), [amneziawg-tools v3.1.20260812](https://github.com/amnezia-vpn/amneziawg-tools/tree/v3.1.20260812) и серверное окружение Alpine Linux. Исходная сборка описана в [Dockerfile Amnezia](https://github.com/amnezia-vpn/amnezia-client/blob/dev/client/server_scripts/awg/Dockerfile).

Файл `amneziawg-3.1.20261116-linux-amd64.tar.gz` получен через Docker image save. SHA-256 архива — `88ac05ab847320a320da6400eec5be04fc51f2c0a69ec1c5867b595812e850ce`. Установщик сверяет архив, ID загруженного образа, платформу и версию tools. Если локальный тег `amnezia-awg2:latest` занят другим образом, установка прерывается. При замене сборки отдельно проверь её происхождение, версии, лицензии и новые контрольные суммы в [awg.sh](../lib/awg.sh).

[Сборка Orbit](../awg.Dockerfile) добавляет управляющий процесс. Он запускает оригинальный `amneziawg-go`, работает через его внутренний Unix-сокет и устанавливает правила для частных сетей. Панель Nait-AWG и её данные в поставку не входят.

Лицензии [amneziawg-go](amneziawg-go-MIT.txt) и [amneziawg-tools](amneziawg-tools-GPL-2.0.txt) сохранены. [Исходники пакетов Alpine](https://gitlab.alpinelinux.org/alpine/aports). До публичного распространения отдельно проверить предоставление соответствующих исходников компонентов GPL.
