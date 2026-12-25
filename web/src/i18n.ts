import { ref } from 'vue'

const key = 'orbit.language'
function readLanguage() {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}
const saved = readLanguage()
export const language = ref(saved === 'ru' || saved === 'en' ? saved : navigator.language.startsWith('ru') ? 'ru' : 'en')
document.documentElement.lang = language.value

export function switchLanguage() {
  language.value = language.value === 'ru' ? 'en' : 'ru'
  document.documentElement.lang = language.value
  try {
    localStorage.setItem(key, language.value)
  } catch {
    // Browsers with blocked storage still support switching for this session.
  }
}

const ru: Record<string, string> = {
  "My networks": "Мои сети",
  "Organization": "Организация",
  "Without organization": "Без организации",
  "No networks without an organization.": "Все сети привязаны к организациям.",
  "Some networks could not be loaded.": "Не удалось загрузить часть сетей.",
  "Add network": "Добавить сеть",
  "No networks yet. Create one to get started.": "Сетей пока нет. Создайте первую сеть.",
  "Name": "Название",
  "Network ID": "ID сети",
  "Network name": "Название сети",
  "e.g. cartorios-vpn": "Например, nait_net",
  "Create": "Создать",
  "Cancel": "Отмена",
  "Delete": "Удалить",
  "Delete network": "Удалить сеть",
  "Access": "Доступ",
  "Private": "Частная",
  "Public": "Публичная",
  "Members": "Участники",
  "Network created": "Сеть создана",
  "Network deleted": "Сеть удалена",
  "Could not create network": "Не удалось создать сеть",
  "Could not delete network": "Не удалось удалить сеть",
  "Could not load networks": "Не удалось загрузить сети",
  "Could not load network": "Не удалось загрузить сеть",
  "Could not save change": "Не удалось сохранить изменение",
  "Back to networks": "К списку сетей",
  "Rename network": "Переименовать сеть",
  "Save name": "Сохранить название",
  "Cancel rename": "Отменить переименование",
  "Overview": "Обзор",
  "Settings": "Настройки",
  "Advanced": "Дополнительно",
  "Network parameters": "Параметры сети",
  "Multicast recipient limit": "Лимит получателей мультикаста",
  "Network set to private": "Сеть стала частной",
  "Network set to public": "Сеть стала публичной",
  "Enable access control (private). Devices must be authorized to join.": "Закрытая сеть. Каждое устройство должно получить разрешение на подключение.",
  "Account": "Профиль",
  "Log out": "Выйти",
  "Open menu": "Открыть меню",
  "Close menu": "Закрыть меню",
  "General": "Главная",
  "Organizations": "Организации",
  "New organization": "Новая организация",
  "No organizations yet": "Организаций пока нет",
  "Admin": "Управление",
  "Panel users": "Пользователи панели",
  "Activity": "Журнал",
  "Could not load members": "Не удалось загрузить участников",
  "Could not update member": "Не удалось обновить участника",
  "Remove member": "Исключить участника",
  "Remove": "Исключить",
  "Member removed": "Участник исключён",
  "Could not remove member": "Не удалось исключить участника",
  "No members yet. Join this network from a device to see it here.": "Подключите устройство к сети, и оно появится здесь.",
  "(unnamed)": "(без имени)",
  "Address": "Адрес",
  "Authorized": "Одобрен",
  "Bridge": "Мост",
  "IP assignment": "IP-адреса",
  "Status": "Статус",
  "Controller": "Контроллер",
  "Offline": "Не в сети",
  "Relay": "Через ретранслятор",
  "Online": "В сети",
  "Sign in to manage your ZeroTier network controller": "Войдите для управления контроллером ZeroTier",
  "Username": "Логин",
  "Password": "Пароль",
  "Sign in": "Войти",
  "Welcome -- let's set up your admin account": "Создайте учётную запись администратора",
  "Admin username": "Логин администратора",
  "Admin password": "Пароль администратора",
  "Confirm password": "Повторите пароль",
  "Finish setup": "Завершить настройку",
  "Choose a username": "Введите логин",
  "Password must be at least 8 characters": "Минимальная длина пароля — 8 символов",
  "Passwords do not match": "Пароли не совпадают",
  "Could not finish setup": "Не удалось завершить настройку",
  "Connected to the ZeroTier controller": "Подключено к контроллеру ZeroTier",
  "Could not reach the ZeroTier controller": "Контроллер ZeroTier недоступен",
  "You can still finish setup and fix the connection afterwards.": "Можно завершить настройку и восстановить связь позже.",
  "Could not load organization": "Не удалось загрузить организацию",
  "Retry": "Повторить",
  "Remove network": "Убрать сеть",
  "User": "Пользователь",
  "Member added": "Участник добавлен",
  "Could not add member": "Не удалось добавить участника",
  "Networks": "Сети",
  "No networks in this organization yet.": "У организации пока нет сетей.",
  "Remove from organization": "Убрать из организации",
  "Add member": "Добавить участника",
  "Role": "Роль",
  "Add": "Добавить",
  "Routes": "Маршруты",
  "Target": "Назначение",
  "Gateway": "Шлюз",
  "Remove route": "Удалить маршрут",
  "No routes configured.": "Маршрутов пока нет.",
  "Target (CIDR)": "Назначение (CIDR)",
  "Gateway (optional)": "Шлюз (необязательно)",
  "IP assignment pools": "Пулы IP-адресов",
  "Range start": "Начало диапазона",
  "Range end": "Конец диапазона",
  "Remove IP pool": "Удалить пул",
  "No IP assignment pools configured.": "Пулы IP-адресов пока не настроены.",
  "Address assignment": "Назначение адресов",
  "IPv4: auto-assign from the pool above": "IPv4: назначать адреса из пула выше",
  "IPv6: ZT 6PLANE (routable /80 per device)": "IPv6: ZT 6PLANE (подсеть /80 на устройство)",
  "IPv6: RFC4193 (/128 per device)": "IPv6: RFC4193 (/128 на устройство)",
  "IPv6: auto-assign from the pool above": "IPv6: назначать адреса из пула выше",
  "Search domain": "Поисковый домен",
  "Servers (one per line)": "Серверы (по одному в строке)",
  "Save DNS settings": "Сохранить настройки DNS",
  "Auth tokens": "Токены авторизации",
  "Token": "Токен",
  "Remove auth token": "Удалить токен",
  "No auth tokens configured.": "Токены пока не созданы.",
  "New token": "Новый токен",
  "a shared secret": "Общий секрет",
  "Advanced: raw controller data": "Исходные данные контроллера",
  "New network": "Новая сеть",
  "Delete network permanently?": "Удалить сеть без возможности восстановления?",
  "Remove from this network?": "Исключить из этой сети?",
  "Could not log in": "Не удалось войти",
  "invalid credentials": "Неверный логин или пароль",
  "Something went wrong": "Произошла ошибка"
}

export function t(source: string): string {
  return language.value === 'ru' && Object.hasOwn(ru, source) ? ru[source]! : source
}
