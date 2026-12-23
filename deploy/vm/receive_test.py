import io
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest.mock import patch

import receive


class ReceiverTest(unittest.TestCase):
    def test_identity(self):
        repo, repo_id = receive.REPOS["backend"]
        claims = dict(repository=repo, repository_id=repo_id, environment="production",
                      ref="refs/heads/dev", event_name="push", sha="a"*40, run_number="8",
                      workflow_sha="a"*40, workflow_ref=f"{repo}/.github/workflows/ci-cd.yml@refs/heads/dev")
        with patch.object(receive.jwt, "PyJWKClient"), patch.object(receive.jwt, "decode", return_value=claims) as decode:
            self.assertEqual(receive.verify("backend", "token", "abc"), ("a"*40, "8"))
            self.assertEqual(decode.call_args.kwargs["audience"], "se7en-backend-abc")
            with self.assertRaises(ValueError):
                receive.verify("frontend", "token", "abc")
            for key in claims:
                with self.subTest(key=key), patch.dict(claims, {key: "wrong"}), self.assertRaises(ValueError):
                    receive.verify("backend", "token", "abc")

    @staticmethod
    def archive(files):
        buf = io.BytesIO()
        with tarfile.open(fileobj=buf, mode="w") as archive:
            for name in files:
                info = tarfile.TarInfo(name)
                info.size = 1
                archive.addfile(info, io.BytesIO(b"x"))
        buf.seek(0)
        return buf

    def test_archives(self):
        files = ["dist/index.html", "dist/sw.js"]
        for side, names in [("backend", receive.BINARIES), ("frontend", files)]:
            with tempfile.TemporaryDirectory() as tmp:
                receive.unpack(side, self.archive(names), Path(tmp))
                for name in names:
                    self.assertEqual((Path(tmp) / name).read_bytes(), b"x")
        for bad in [["dist/index.html"], [*files, "dist/../other"], [*files, "/etc/invalid"], receive.BINARIES]:
            with tempfile.TemporaryDirectory() as tmp, self.assertRaises(ValueError):
                receive.unpack("frontend", self.archive(bad), Path(tmp))


if __name__ == "__main__":
    unittest.main()
