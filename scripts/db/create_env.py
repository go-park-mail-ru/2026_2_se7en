#!/usr/bin/env python3
import os
import secrets
from pathlib import Path

root = Path(__file__).resolve().parents[2]
path = root / ".env.hw3"
keys = ["AUTH_DB_PASSWORD", "AUTH_APP_DB_PASSWORD", "MESSENGER_DB_PASSWORD",
        "MESSENGER_APP_DB_PASSWORD", "MEDIA_DB_PASSWORD", "MEDIA_APP_DB_PASSWORD",
        "GRAFANA_ADMIN_PASSWORD", "CSRF_SECRET"]
with os.fdopen(os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), "w") as f:
    for key in keys:
        f.write(f"{key}={secrets.token_hex(24)}\n")
    f.write("ORIGINS=http://localhost:3000\n")
print("Created .env.hw3 (mode 0600); passwords were not printed.")
