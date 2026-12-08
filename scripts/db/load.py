#!/usr/bin/env python3
import concurrent.futures
import time
import urllib.parse
import uuid
from verify import Client, upload_avatar


def worker(index):
    client = Client()
    tag = uuid.uuid4().hex[:10]
    client.request('POST', '/auth/register', {'email': f'load_{tag}@example.com',
                   'password': 'Hw3LocalTest!42', 'nickname': f'load_{tag}', 'first_name': 'Load'}, expected=201)
    client.csrf = client.request('GET', '/csrf')['csrf_token']
    group = client.request('POST', '/chats/groups', {'name': f'Load {index}', 'members': []}, expected=201)
    count = 0
    end = time.monotonic() + 65
    while time.monotonic() < end:
        if count % 80 == 0:
            upload_avatar(client)
        client.request('GET', '/profile')
        client.request('GET', '/chats')
        client.request('GET', '/users?' + urllib.parse.urlencode({'q': 'load'}))
        client.request('POST', f"/chats/{group['chat']['id']}/messages", {'type': 'text', 'content': 'Homework load'}, expected=201)
        count += 4
        time.sleep(0.1)
    return count


with concurrent.futures.ThreadPoolExecutor(max_workers=4) as executor:
    print('Completed core HTTP operations (plus avatar uploads):', sum(executor.map(worker, range(4))))
