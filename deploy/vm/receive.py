"""Root-owned SSH receiver. Install out of band, never from an incoming release."""
import hashlib
import os
from pathlib import Path
import re
import shutil
import signal
import subprocess
import sys
import tarfile
import tempfile

import jwt

ISSUER = "https://token.actions.githubusercontent.com"
REPOS = {
    "backend": ("go-park-mail-ru/2026_2_se7en", "1378697470"),
    "frontend": ("frontend-park-mail-ru/2026_2_se7en", "1379823747"),
}
BINARIES = {"bin/auth", "bin/messenger", "bin/media", "bin/migrate"}
RELEASES = Path("/opt/se7en/releases")


def verify(side, token, digest):
    repo, repo_id = REPOS[side]
    keys = jwt.PyJWKClient(ISSUER + "/.well-known/jwks", timeout=10)
    key = keys.get_signing_key_from_jwt(token)
    claims = jwt.decode(
        token, key.key, algorithms=["RS256"], issuer=ISSUER,
        audience=f"se7en-{side}-{digest}",
        options={"require": ["exp", "iat", "sha", "run_number"]},
    )
    expected = {
        "repository": repo, "repository_id": repo_id, "ref": "refs/heads/dev",
        "event_name": "push", "environment": "production",
        "workflow_ref": f"{repo}/.github/workflows/ci-cd.yml@refs/heads/dev",
    }
    if any(claims.get(k) != v for k, v in expected.items()):
        raise ValueError("unexpected workflow")
    if claims["sha"] != claims.get("workflow_sha") or not re.fullmatch("[a-f0-9]{40}", claims["sha"]):
        raise ValueError("unexpected revision")
    if not re.fullmatch("[1-9][0-9]{0,14}", str(claims["run_number"])):
        raise ValueError("unexpected run")
    return claims["sha"], str(claims["run_number"])


def unpack(side, archive, release):
    # Copy ordinary files only. Do not preserve ownership, modes, links or devices.
    required = BINARIES if side == "backend" else {"dist/index.html", "dist/sw.js"}
    seen = set()
    with tarfile.open(fileobj=archive, mode="r:") as tar:
        for member in tar:
            if member.isdir():
                continue
            path = Path(member.name)
            allowed = member.name in BINARIES if side == "backend" else member.name.startswith("dist/")
            if not allowed or not member.isfile() or ".." in path.parts or member.issparse():
                raise ValueError("invalid archive entry")
            target = release / path
            target.parent.mkdir(parents=True, exist_ok=True)
            with tar.extractfile(member) as src, target.open("xb") as dst:
                shutil.copyfileobj(src, dst)
            target.chmod(0o755 if side == "backend" else 0o644)
            if member.size:
                seen.add(member.name)
    if not required <= seen:
        raise ValueError("incomplete release")


def receive(side, stream):
    signal.alarm(240)
    header = stream.readline(16384)
    if not header.endswith(b"\n"):
        raise ValueError("missing header")
    digest, token = header.decode("ascii").split()
    if not re.fullmatch("[a-f0-9]{64}", digest):
        raise ValueError("invalid digest")
    sha, run = verify(side, token, digest)
    os.umask(0o022)
    with tempfile.TemporaryFile(dir=RELEASES) as archive:
        checksum = hashlib.sha256()
        while data := stream.read(1024 * 1024):
            if archive.tell() + len(data) > 256 * 1024 * 1024:
                raise ValueError("archive too large")
            checksum.update(data)
            archive.write(data)
        if checksum.hexdigest() != digest:
            raise ValueError("checksum mismatch")
        archive.seek(0)
        release = Path(tempfile.mkdtemp(dir=RELEASES, prefix=f"ci-{side}-{sha}-"))
        try:
            unpack(side, archive, release)
            release.chmod(0o755)
        except Exception:
            shutil.rmtree(release)
            raise
    signal.alarm(0)
    # No incoming scripts or shell expressions. Only the pre-installed activator runs.
    subprocess.run(["/usr/bin/bash", f"/usr/local/lib/se7en-ci/{side}.sh",
                    str(release), sha, run], stdin=subprocess.DEVNULL, check=True)


if __name__ == "__main__":
    try:
        receive(sys.argv[1], sys.stdin.buffer)
    except Exception as exc:
        # Never echo the JWT, attacker-controlled input, or service credentials.
        sys.exit(f"Release rejected ({type(exc).__name__})")
