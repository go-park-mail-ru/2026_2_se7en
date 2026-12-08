# 2026_2_se7en

Бэкенд мессенджера «Связь» команды se7en.

## Разработчики

- [Бирюков Святослав](https://github.com/SBmstu)
- [Гаев Дмитрий](https://github.com/WoRWn/)
- [Мазанов Влад](https://github.com/xah7p)
- [Чжао Ихуа](https://github.com/chrismuita28)

## Менторы

- Горбунов Алексей — фронтенд
- Виталия Кузнецова — бэкенд
- Сергей Антоненко — СУБД
- Ксения Панова — UX

## Полезные ссылки

- **Figma:** [макет проекта](https://www.figma.com/design/IFHFFNYAgqp26P38SPK7KA/ICQ-%257C-Telegram?node-id=94-28&t=znOK3HT9XiHjduT7-0)
- **Jira:** [доска проекта](https://lexagorbunov14.atlassian.net/jira/software/projects/S7N/boards/2?cloudId=c1fcd267-ba9b-485e-89d8-9cb26d1b6ff9&filter=&groupBy=none)
- **Фронтенд:** <https://github.com/frontend-park-mail-ru/2026_2_se7en>

## Архитектура

```mermaid
flowchart LR
    Browser[Браузер] --> Gateway[Nginx]
    Gateway --> Auth[auth: аккаунты и сессии]
    Gateway --> Messenger[messenger: чаты и WebSocket]
    Gateway --> Media[media: файлы]
    Messenger <-->|gRPC| Auth
    Auth -->|gRPC| Media
    Messenger -->|gRPC| Media
    Auth --> AuthDB[(PostgreSQL)]
    Messenger --> MessengerDB[(PostgreSQL)]
    Media --> MediaDB[(PostgreSQL)]
```

Браузер использует HTTP и WebSocket; сервисы общаются по gRPC. Каждый сервис владеет своей базой данных.

## ДЗ 3: администрирование PostgreSQL

Локальный Docker-стенд, настройки и команды проверок: [инструкция](docs/db-admin/README.md).
