#!/usr/bin/env python3

import json
import pathlib
import re
import sys

phase, directory, session_path, mode = sys.argv[1:]
directory = pathlib.Path(directory)
source = (directory / f"message-{phase}.go").read_text()
session = json.loads(pathlib.Path(session_path).read_text())
if phase == "baseline":
    method = source.split("func (r *ChatRepositoryImpl) listMessages(", 1)[1]
    chunks = re.search(r"const query = `([^`]+)` \+ sqlPeerIDSubquery \+ `([^`]+)`", method)
    chat_source = (directory / "chat-baseline.go").read_text()
    peer = re.search(r"const sqlPeerIDSubquery = `([^`]+)`", chat_source)[1]
    query = chunks[1] + peer + chunks[2]
    args = f"'{session['user']}', '{session['chat']}', '', null, null, 50, false"
else:
    constants = dict(re.findall(r"^const (messagePage\w+) = `([^`]+)`", source, re.M))
    definition = source.split("const latestMessagesQuery = ", 1)[1].split("\nfunc ", 1)[0].strip()
    parts = re.split(r" \+ ", definition)
    query = "".join(constants[part] if part in constants else part.strip("`") for part in parts)
    args = f"'{session['user']}', '{session['chat']}', 50"
print(f"""
SET plan_cache_mode = {mode};
PREPARE history AS {query};
EXPLAIN (ANALYZE, BUFFERS, SETTINGS) EXECUTE history ({args});
""")
