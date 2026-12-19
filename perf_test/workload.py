#!/usr/bin/env python3

import base64
import http.cookiejar
import json
import random
import string
import sys
import urllib.request
from urllib.error import HTTPError


def request(client, url, data=None, headers=None):
    body = json.dumps(data).encode() if data is not None else None
    headers = {"Content-Type": "application/json", **(headers or {})}
    req = urllib.request.Request(url, data=body, headers=headers)
    try:
        with client.open(req, timeout=10) as response:
            return json.load(response)
    except HTTPError as error:
        raise SystemExit(f"{req.get_method()} {url}: {error.code} {error.read().decode()}") from error


def setup(auth, messenger, origin):
    def register(name):
        cookies = http.cookiejar.CookieJar()
        client = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(cookies))
        user = request(client, auth + "/auth/register", {
            "email": f"{name}@example.test",
            "password": "Synthetic-123!",
            "nickname": name,
            "first_name": name.capitalize(),
        }, {"Origin": origin})
        return client, cookies, user["id"]

    client, cookies, user = register("perfwriter")
    _, _, peer = register("perfreader")
    token = request(client, auth + "/csrf")["csrf_token"]
    chat = request(client, messenger + "/chats/dialogs", {"peer_id": peer},
                   {"Origin": origin, "X-CSRF-Token": token})
    cookie = next(c for c in cookies if c.name == "session_id")
    return {
        "user": user, "chat": chat["chat"]["id"],
        "url": f"{messenger}/chats/{chat['chat']['id']}/messages",
        "headers": {"Cookie": f"{cookie.name}={cookie.value}", "Origin": origin,
                    "X-CSRF-Token": token, "Content-Type": "application/json"},
    }


def targets(session, count):
    if count == 0:
        print("GET " + session["url"] + "?limit=50")
        print("Cookie: " + session["headers"]["Cookie"])
        return
    rng = random.Random(42)
    for i in range(count):
        content = f"Сообщение {i + 1:06d} " + "".join(
            rng.choices(string.ascii_lowercase + " ", k=64))
        payload = json.dumps({"type": "text", "content": content}, ensure_ascii=False)
        print(json.dumps({
            "method": "POST", "url": session["url"],
            "header": {k: [v] for k, v in session["headers"].items()},
            "body": base64.b64encode(payload.encode()).decode(),
        }))


def snapshot(session):
    url = session["url"] + "?limit=50"
    headers = {"Cookie": session["headers"]["Cookie"]}
    client = urllib.request.build_opener()
    for page in range(2):
        data = request(client, url, headers=headers)
        if len(data["items"]) != 50:
            raise SystemExit(f"Expected 50 messages on page {page + 1}")
        print(json.dumps(data, sort_keys=True, ensure_ascii=False))
        url = session["url"] + "?limit=50&before=" + data["items"][-1]["id"]


if __name__ == "__main__":
    action, *args = sys.argv[1:]
    if action == "setup":
        print(json.dumps(setup(*args)))
    else:
        with open(args[0], encoding="utf-8") as file:
            session = json.load(file)
        if action == "snapshot":
            snapshot(session)
        elif action == "targets":
            targets(session, int(args[1]))
        else:
            raise SystemExit(f"Unknown action: {action}")
