# ДЗ 3. PostgreSQL

## Окружение и запуск

Всё запускается в Docker: PostgreSQL 17, Go 1.27, драйвер pgx/v5 5.11.0 и пул pgxpool.
У каждого сервиса (auth, messenger, media) своя БД. Все контейнеры работают
на одной машине, по одному экземпляру. Auth хранит аккаунты, профили, сессии
и контакты, messenger — чаты и сообщения, media — сведения о файлах.
HTTP и WebSocket идут через Nginx, сервисы общаются по gRPC.

Для выбора настроек предполагаем 4 активных пользователей и 20 запросов/с.
Обычная операция должна занимать до 2 с, загрузка аватара — до 5 с.

```sh
python3 scripts/db/create_env.py
sh scripts/db/compose.sh up -d --build auth-db messenger-db media-db auth messenger media gateway prometheus grafana
```

Первая команда нужна только при первом запуске: она создаёт `.env.hw3`
со случайными паролями и правами 0600. Compose берёт пароли из этого файла;
он исключён из Git. Пример настроек — `.env.example`. Остановить контейнеры, сохранив данные:
`sh scripts/db/compose.sh down`.

Настройки PostgreSQL и прав лежат в `deploy/postgres/`, pgBadger — в `deploy/pgbadger/`,
мониторинга — в `deploy/monitoring/`, скрипты проверок — в `scripts/db/`.
Так настройки и проверки не смешиваются с кодом сервисов.

## Роли и запросы

Каждый сервис подключается своей ролью: auth_app, messenger_app или media_app.
У них есть LOGIN, CONNECT к своей БД и USAGE схемы public, но нет административных
прав и членства в других ролях. Роли создаёт `deploy/postgres/bootstrap.sql`,
права задаются в `deploy/postgres/roles/*.sql`:

| БД | Таблицы | Права и назначение |
|---|---|---|
| auth | app_user, session | SELECT, INSERT, UPDATE, DELETE — аккаунты и сессии |
| auth | profile | SELECT, INSERT, UPDATE — профили |
| auth | user_contact | SELECT, INSERT, DELETE — контакты |
| messenger | chat_role | SELECT — справочник |
| messenger | chat, user_in_chat, message | SELECT, INSERT, UPDATE — создание, правки и логическое удаление |
| messenger | message_edit, message_hidden_for_user, message_view | SELECT, INSERT — история, скрытие и просмотры |
| media | file | SELECT, INSERT, DELETE — метаданные файлов |

Менять схему и выполнять TRUNCATE эти роли не могут. Последовательности не нужны: ID — UUID.
Миграции запускает администратор. При добавлении таблиц нужно дописать права
в `deploy/postgres/roles/<service>.sql`, выполнить `sh scripts/db/apply.sh` и перезапустить сервисы.

Запросы находятся в `internal/{auth,messenger,media}/repository`. Они написаны
без SQL-билдеров: текст запроса и значения `$1`, `$2` передаются pgx отдельно.
Драйвер использует prepared statements. Пользовательский ввод не подставляется
в имена таблиц, столбцов или сортировку. Экранировать кавычки вручную не нужно.
HTTP-обработчики дополнительно проверяют типы, длины, диапазоны и допустимые значения.

## Настройки

Пул настроен в `internal/infrastructure/postgres/`, сервер — в `deploy/postgres/hw3.conf`.
В контейнере этот файл подключён через include в `/etc/se7en/postgres/postgresql.conf`.
Путь к pg_hba.conf задан отдельно через hba_file.

| Параметр | Значение и причина |
|---|---|
| Один пул на сервис | max=10 ограничивает число соединений при учебной нагрузке, min=1 держит одно готовым |
| Idle / lifetime | 5 / 30 минут — закрывать простаивающие и периодически обновлять соединения |
| ConnectTimeout | 3 с — ограничение установки соединения |
| Ожидание соединения | До 500 мс, затем ошибка — чтобы запрос не ждал бесконечно и осталось время на SQL |
| statement_timeout | 1 с — прервать долгий SQL в пределах ответа за 2 с |
| lock_timeout | 250 мс — быстро прекратить ожидание блокировки |
| idle_in_transaction_session_timeout | 5 с — закрывать соединения с забытыми транзакциями |

Таймауты установлены для ролей и применяются ко всем новым соединениям.
Если SQL или ожидание пула превышает лимит, приложение возвращает HTTP 504;
при lock timeout — 503. В gRPC это DeadlineExceeded и Unavailable.
Причина остаётся в логах, транзакция откатывается.

У каждого сервера PostgreSQL свой max_connections=30. Расчёт:
`10 пул + 2 проверки + 1 миграция + 1 мониторинг + 3 администратора + 3 зарезервированных + 10 запас`.
Для N экземпляров сервиса: `10*N + 2 + 1 + 1 + 3 + 3 <= 30`.
У трёх сервисов разные серверы БД, поэтому их пулы считаются отдельно.
Pool-check создаёт дополнительный пул: его нужно запускать отдельно от нагрузки.

listen_addresses='*' позволяет принимать подключения через Docker-интерфейсы.
Доступ ограничен pg_hba.conf: только нужная роль и БД, адреса из samenet,
аутентификация SCRAM. Остальные подключения запрещены. Порт 5432 на хост не открыт.
Trust оставлен только для Unix-сокета внутри контейнера; в локальной Docker-сети — sslmode=disable.

Если менялись max_connections, logging_collector или загружаемые модули, перезапустить БД и сервисы:

```sh
sh scripts/db/compose.sh restart auth-db messenger-db media-db
sh scripts/db/compose.sh restart auth messenger media
```

## Проверки и отчёт

PostgreSQL пишет ошибки и запросы от 100 мс в PGDATA/log через logging_collector.
Это порог для поиска медленных запросов: обычный SQL ожидается быстрее 100 мс.
Новый файл лога создаётся каждый день или после 10 МБ, чтобы логи было удобно читать.
Старые файлы не удаляются автоматически.

pg_stat_statements собирает статистику запросов. Auto_explain записывает планы
от 200 мс — для запросов, заметно вышедших за ожидаемые 100 мс. Sample_rate=1:
проверяются все запросы. Analyze и buffers включены, timing выключен, чтобы меньше
тратить времени на измерения.

```sh
go test ./...
sh scripts/db/compose.sh run --rm --build pool-check
python3 scripts/db/verify.py
sh scripts/db/compose.sh logs auth messenger media
sh scripts/db/compose.sh exec -T auth-db sh -c 'grep -E "ERROR:|duration:|plan:" /var/lib/postgresql/data/log/*.log | tail -25'
sh scripts/db/report.sh
```

`pool-check` занимает весь пул и проверяет ожидание свободного соединения.
`verify.py` выводит роли, настройки и их источник, pending_restart, правила HBA,
pg_stat_activity и pg_stat_statements. Затем проверяет отказ CREATE TABLE,
оба таймаута, ошибки и медленный запрос в логах, ввод с кавычками и SQL-подобные
строки через HTTP. Проверки работают на учебных данных. При запуске сервисы
пишут в лог current_user из своего соединения с БД.

`report.sh` запускает pgBadger и сохраняет отчёты по логам каждой БД
в `docs/db-admin/reports/{auth,messenger,media}.html`.
Команда pgBadger для auth:
`pgbadger -f stderr -p '%m [%p] %q%u@%d/%a ' -o /reports/auth.html /logs/auth/log/*.log`.
Открыть auth.html в браузере или выполнить `open docs/db-admin/reports/auth.html`.
Отчёты и выводы проверок в Git не добавляются.

## Мониторинг

Grafana: http://localhost:3001, логин admin, пароль GRAFANA_ADMIN_PASSWORD из `.env.hw3`.
Prometheus: http://localhost:9091. Запускаются вместе со стендом.

| Метрика | Где смотреть | Единицы |
|---|---|---|
| CPU / RAM всех сервисов и БД | `sh scripts/db/monitor.sh` | % ядра / MiB |
| Входящий / исходящий трафик | Там же, NET I/O | Накопленные байты, сравнить до/после нагрузки |
| HTTP / gRPC RPS | Grafana, Services Overview | Запросы / вызовы в секунду |

```sh
python3 scripts/db/load.py
python3 scripts/db/observe.py
```

`load.py` выполняет запросы около 65 с. В это время открыть monitor.sh в другом
терминале и графики Grafana: будут видны изменения CPU, памяти, трафика и RPS.
Prometheus собирает данные раз в 10 с, поэтому RPS появляется после двух опросов.

При локальной проверке прошли тесты пула и HTTP, сработали оба таймаута,
получены логи, планы и отчёты. Нагрузка: 7008 основных HTTP-операций плюс аватары без ошибок.
