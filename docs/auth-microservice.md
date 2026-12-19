# Выделение сервиса авторизации

Область аккаунтов запускается из `cmd/auth/main.go`. Она владеет регистрацией, входом, выходом, сессиями, профилями, контактами и поиском пользователей. Маршруты собираются в `internal/auth/delivery/http/router.go`; репозитории используют только таблицы `app_user`, `profile`, `session`, `user_contact`, `pending_registration`.

## Как сервисы общаются

- `messenger` проверяет cookie `session_id` через `auth.SessionService.CheckSession`. Клиент: `internal/messenger/client/session/session.go`; сервер: `internal/auth/delivery/grpc/session/session.go`.
- Для списка чатов, диалогов и участников `messenger` получает профили через `auth.UserService.GetProfiles`. Клиент: `internal/messenger/client/user/`; сервер: `internal/auth/delivery/grpc/users/`.
- Для аватаров `auth` и `messenger` вызывают `media.FileService`; каждый сервис имеет свой клиент в каталоге `client/file/`.
- При выходе `auth` вызывает `messenger.WSService.DisconnectSessionConnections`. Для списка пользователей и контактов он вызывает `GetOnlineStatus` одним запросом на страницу.

Внешние HTTP URL сохраняются через Nginx Gateway из `nginx.conf`. Cookie и CSRF остаются HTTP-заботой. Общий `CSRF_SECRET` передаётся `auth` и `messenger` в `docker-compose.yaml`.

## Владение данными

`auth` хранит `app_user`, `profile`, `session`, `user_contact`, `pending_registration`. `messenger` хранит чаты и сообщения, ссылаясь на пользователей только по UUID. `media` хранит метаданные файлов и содержимое загрузок; `auth` и `messenger` хранят только UUID файлов. Прямых SQL JOIN между сервисами в коде нет.

Миграции прежней общей БД пока не разделены. Для фактического запуска трёх отдельных баз нужно создать схемы по владельцам и убрать межсервисные внешние ключи. Текущие файлы миграций не изменены.

## Исходные контракты

- [`SessionService`](../proto/auth/v1/auth.proto)
- [`UserService`](../proto/auth/v1/users.proto)
- [`FileService`](../proto/media/v1/files.proto)
- [`WSService`](../proto/messenger/v1/ws.proto)

`make generate_proto` создаёт Go-код из этих контрактов. Dockerfile вызывает эту команду до сборки каждого сервиса.
