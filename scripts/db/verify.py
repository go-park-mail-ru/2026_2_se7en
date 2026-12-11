#!/usr/bin/env python3
import base64
import concurrent.futures
import http.cookiejar
import json
from pathlib import Path
import subprocess
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid

ROOT = Path(__file__).resolve().parents[2]
COMPOSE = ['sh', str(ROOT / 'scripts/db/compose.sh')]


def sql(service, query, admin=False, expected=None):
    if admin:
        cmd = COMPOSE + ['exec', '-T', service + '-db', 'psql', '-X', '-v',
                         'ON_ERROR_STOP=1', '-U', service, '-d', service, '-c', query]
    else:
        cmd = ['sh', str(ROOT / 'scripts/db/app-psql.sh'), service, '-c', query]
    result = subprocess.run(cmd, text=True, capture_output=True, check=False)
    if expected:
        assert result.returncode != 0 and expected in result.stderr, result.stderr
        print(f'{service}: expected rejection: {expected}')
    else:
        assert result.returncode == 0, result.stderr
        print(result.stdout.strip())
    return result


def database_checks():
    for service in ('auth', 'messenger', 'media'):
        print(f'\n=== {service}: runtime identity and settings ===')
        sql(service, "select current_user, current_setting('statement_timeout') as statement_timeout, "
            "current_setting('lock_timeout') as lock_timeout; show max_connections; show listen_addresses;")
        sql(service, "select rolname, rolsuper, rolcreatedb, rolcreaterole, rolreplication, rolbypassrls "
            "from pg_roles where rolname=current_user; "
            "select pg_get_userbyid(roleid) as inherited_role from pg_auth_members "
            "where member=(select oid from pg_roles where rolname=current_user);")
        if service == 'auth':
            privileges = sql(service, "select has_table_privilege(current_user, 'app_user', 'DELETE') as can_delete_user", admin=False)
            assert ' f' in privileges.stdout, privileges.stdout
            sql(service, 'delete from app_user where false', expected='permission denied')
        if service == 'messenger':
            privileges = sql(service, "select has_table_privilege(current_user, 'message_edit', 'SELECT') as can_read_edits", admin=False)
            assert ' f' in privileges.stdout, privileges.stdout
            sql(service, 'select * from message_edit limit 0', expected='permission denied')
        sql(service, 'create table public.hw3_forbidden(id int)', expected='permission denied')
        sql(service, 'select pg_sleep(2)', expected='statement timeout')
        sql(service, 'select 1/0', expected='division by zero')
        sql(service, "select pg_sleep(0.3)")
        holder = subprocess.Popen(COMPOSE + ['exec', '-T', service + '-db', 'psql', '-X', '-At',
                                  '-v', 'ON_ERROR_STOP=1', '-U', service, '-d', service],
                                  stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                  stderr=subprocess.PIPE, text=True)
        holder.stdin.write("begin; select pg_advisory_xact_lock(739201);\n\\echo LOCK_READY\n"
                           "select pg_sleep(4); rollback;\n")
        holder.stdin.close()
        for line in holder.stdout:
            if 'LOCK_READY' in line:
                break
        else:
            raise AssertionError('Lock holder failed: ' + holder.stderr.read())
        try:
            sql(service, 'select pg_advisory_xact_lock(739201)', expected='lock timeout')
        finally:
            assert holder.wait(timeout=10) == 0, holder.stderr.read()
        sql(service, "select name, setting, sourcefile, pending_restart from pg_settings where name in "
            "('logging_collector','shared_preload_libraries','log_min_duration_statement',"
            "'auto_explain.log_min_duration','log_rotation_age','log_rotation_size','hba_file'); "
            "select line_number, type, database, user_name, address, auth_method, error from pg_hba_file_rules;",
            admin=True)


class Client:
    def __init__(self):
        self.opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
        self.csrf = None

    def request(self, method, path, body=None, expected=200, raw=None):
        headers = {'Origin': 'http://localhost:3000'}
        if self.csrf:
            headers['X-CSRF-Token'] = self.csrf
        data = raw
        if body is not None:
            data = json.dumps(body).encode()
            headers['Content-Type'] = 'application/json'
        if raw is not None:
            headers['Content-Type'] = self.content_type
        req = urllib.request.Request('http://localhost:8080/api/v1' + path,
                                     data=data, headers=headers, method=method)
        try:
            response = self.opener.open(req, timeout=15)
        except urllib.error.HTTPError as error:
            response = error
        content = response.read()
        assert response.code == expected, (method, path, response.code, content.decode(errors='replace'))
        return json.loads(content) if content else None


def upload_avatar(client):
    png = base64.b64decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII=')
    boundary = 'hw3-avatar-boundary'
    client.content_type = 'multipart/form-data; boundary=' + boundary
    raw = (f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="hw3.png"\r\n'
           'Content-Type: image/png\r\n\r\n').encode() + png + f'\r\n--{boundary}--\r\n'.encode()
    client.request('PUT', '/profile/avatar', raw=raw)
    icon_url = client.request('GET', '/profile')['icon_url']
    image = urllib.request.urlopen('http://localhost:8080' + icon_url, timeout=10).read()
    assert image == png


def application_checks():
    for phone in ['+12', '123456789', '+1234567890123456', '+12345x7890']:
        response = Client().request('POST', '/auth/register', {
            'email': 'invalid_phone@example.com', 'password': 'Hw3LocalTest!42',
            'nickname': 'invalidphone', 'first_name': 'Phone', 'phone_number': phone
        }, expected=400)
        assert any(detail['field'] == 'phone_number' for detail in response['details'])
        print(f'Invalid phone {phone}: HTTP 400, field=phone_number')
    for length, prefix in [(10, '0'), (15, '1')]:
        tag = uuid.uuid4().hex[:10]
        phone = '+' + prefix + str(uuid.uuid4().int).zfill(40)[-(length - 1):]
        registered = Client().request('POST', '/auth/register', {
            'email': f'phone_{tag}@example.com', 'password': 'Hw3LocalTest!42',
            'nickname': f'phone_{tag}', 'first_name': 'Phone', 'phone_number': phone
        }, expected=201)
        assert registered['phone_number'] == phone
        print(f'Valid phone: {length} digits, first={prefix}: HTTP 201')
    clients = [Client(), Client()]
    users = []
    for client in clients:
        tag = uuid.uuid4().hex[:10]
        users.append(client.request('POST', '/auth/register', {
            'email': f'hw3_{tag}@example.com', 'password': 'Hw3LocalTest!42',
            'nickname': f'hw3_{tag}', 'first_name': 'Homework', 'last_name': "O'Connor"
        }, expected=201))
        client.csrf = client.request('GET', '/csrf')['csrf_token']
    client = clients[0]
    for text in ['Обычный текст', "O'Connor", "'; DROP TABLE profile; --"]:
        client.request('PATCH', '/profile', {'bio': text})
        assert client.request('GET', '/profile')['bio'] == text
        matches = client.request('GET', '/users?' + urllib.parse.urlencode({'q': text}))
        if text.startswith("';"):
            assert not matches['items']
        print('HTTP profile round-trip and user search:', repr(text))
    client.request('PATCH', '/profile', {'nickname': "x' OR 1=1 --"}, expected=400)
    client.request('PATCH', '/profile', {'bio': 'x' * 1001}, expected=400)
    group = client.request('POST', '/chats/groups', {'name': "HW3 O'Connor", 'members': [users[1]['id']]}, expected=201)
    chat_id = group['chat']['id']
    for text in ['Привет', "O'Connor", "'; DROP TABLE message; --"]:
        message = client.request('POST', f'/chats/{chat_id}/messages', {'type': 'text', 'content': text}, expected=201)
        assert message['content'] == text
        messages = client.request('GET', f'/chats/{chat_id}/messages')['items']
        assert any(item['id'] == message['id'] and item['content'] == text for item in messages)
        client.request('PATCH', f"/chats/{chat_id}/messages/{message['id']}", {'content': text + ' edited'})
        print('HTTP message create/read/edit:', repr(text))
    upload_avatar(client)
    print('Avatar upload/read via auth -> media gRPC: OK')
    print('\nParallel HTTP reads: 12 workers, 240 requests')
    def worker(_):
        tag = uuid.uuid4().hex[:10]
        c = Client()
        c.request('POST', '/auth/register', {'email': f'load_{tag}@example.com',
                  'password': 'Hw3LocalTest!42', 'nickname': f'load_{tag}', 'first_name': 'Load'}, expected=201)
        for i in range(20):
            c.request('GET', '/profile')
        return 20
    start = time.monotonic()
    with concurrent.futures.ThreadPoolExecutor(max_workers=12) as executor:
        assert sum(executor.map(worker, range(12))) == 240
    print(f'240 reads completed in {time.monotonic() - start:.2f}s')
    return client, chat_id


def observations():
    for service in ('auth', 'messenger', 'media'):
        print(f'\n=== {service}: activity and normalized SQL statistics ===')
        sql(service, "select usename, application_name, state, count(*) from pg_stat_activity "
            "where datname=current_database() group by 1,2,3; "
            "select r.rolname, s.calls, round(s.mean_exec_time::numeric,3) as mean_ms, left(s.query,180) "
            "from pg_stat_statements s join pg_roles r on r.oid=s.userid "
            "where r.rolname like '%_app' order by s.calls desc limit 8;", admin=True)


if __name__ == '__main__':
    database_checks()
    application_checks()
    observations()
    print('\nMandatory database and application checks: PASS')
