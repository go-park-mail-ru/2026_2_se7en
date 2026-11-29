# 2026_2_se7en

Бэкенд мессенджера «Связь».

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

Браузер использует HTTP и WebSocket; сервисы общаются по gRPC. Каждый сервис владеет своей базой данных. Подробности выделения авторизации — в [документе](docs/auth-microservice.md).
