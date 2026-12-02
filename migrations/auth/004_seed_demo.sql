-- Demo accounts and contacts. IDs are shared with messenger demo rows.
-- These accounts are for local development only.

insert into app_user (id, email, password_hash, phone_number) values
    ('00000000-0000-4000-8000-000000000011', 'admin@example.com', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '+79998061092'),
    ('00000000-0000-4000-8000-000000000012', 'user@example.com',  '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '+79998061093'),
    ('00000000-0000-4000-8000-000000000101', 'test@test.ru', '$2a$10$p0ReO2zIwebwGASPMrRXZegQmlq.3lp6WWP.10kKrjB6E.HOEhP7.', null),
    ('00000000-0000-4000-8000-000000000102', 'demo-alice-20261109@se7en.test', '$2a$10$p0ReO2zIwebwGASPMrRXZegQmlq.3lp6WWP.10kKrjB6E.HOEhP7.', null),
    ('00000000-0000-4000-8000-000000000103', 'demo-bob-20261109@se7en.test', '$2a$10$p0ReO2zIwebwGASPMrRXZegQmlq.3lp6WWP.10kKrjB6E.HOEhP7.', null);

insert into profile (id, user_id, nickname, first_name, last_name) values
    ('00000000-0000-4000-8000-000000000021', '00000000-0000-4000-8000-000000000011', 'admin', 'Администратор', 'Сервиса'),
    ('00000000-0000-4000-8000-000000000022', '00000000-0000-4000-8000-000000000012', 'user', 'Тестовый', 'Пользователь'),
    ('00000000-0000-4000-8000-000000000111', '00000000-0000-4000-8000-000000000101', 'alex_ivanov', 'Алексей', 'Иванов'),
    ('00000000-0000-4000-8000-000000000112', '00000000-0000-4000-8000-000000000102', 'alice_brown', 'Алиса', 'Браун'),
    ('00000000-0000-4000-8000-000000000113', '00000000-0000-4000-8000-000000000103', 'bob_miller', 'Борис', 'Миллер');

insert into user_contact (id, user_id, contact_user_id) values
    ('00000000-0000-4000-8000-000000000141', '00000000-0000-4000-8000-000000000101', '00000000-0000-4000-8000-000000000102'),
    ('00000000-0000-4000-8000-000000000142', '00000000-0000-4000-8000-000000000101', '00000000-0000-4000-8000-000000000103');
