import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import release


class Cleanup(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.stage = self.root / "stage"
        self.stage.mkdir()
        self.remote = {}

        def download(tag, name, dest):
            if tag not in self.remote:
                raise subprocess.CalledProcessError(1, "gh")
            (dest / name).write_bytes(self.remote[tag])

        context = patch.multiple(release, BUILD=self.root, STAGE=self.stage, download=download)
        context.start()
        self.addCleanup(context.stop)

    def test_only_verified_older_packages_and_matching_stage(self):
        for platform, suffix in release.SUFFIX.items():
            current = self.root / f"Frameport-0.53.10-{suffix}"
            staged = self.stage / current.name
            old = self.root / f"Frameport-0.53.9-{suffix}"
            link = self.root / f"Frameport-0.53.7-{suffix}"
            link.symlink_to(current)
            keep = [current, link, self.root / f"Frameport-0.53.8-{suffix}",
                    self.root / f"Frameport-0.53.11-{suffix}", self.root / "Frameport-0.53.9.dSYM.zip",
                    self.root / "Frameport-0.53.9-mapping.txt", self.root / "unrelated.apk"]
            for f in keep + [staged, old]:
                f.write_bytes(b"local")
            for v in ("0.53.9", "0.53.10", "0.53.11", "0.53.7"):
                self.remote[release.tag(platform, v)] = b"local"
            self.remote[release.tag(platform, "0.53.8")] = b"different"
            release.finish(platform, "0.53.10", True)
            self.assertTrue(old.exists() and staged.exists())
            release.finish(platform, "0.53.10")
            self.assertFalse(old.exists() or staged.exists())
            self.assertTrue(all(f.exists() for f in keep))

    def test_failed_release_keeps_packages(self):
        for v in ("0.53.4", "0.53.5"):
            (self.root / f"Frameport-{v}-Mac.zip").write_bytes(b"local")
        self.remote["v0.53.4"] = b"local"
        with self.assertRaises(subprocess.CalledProcessError):
            release.finish("mac", "0.53.5")
        self.remote["v0.53.5"] = b"other"
        with self.assertRaises(ValueError):
            release.finish("mac", "0.53.5")
        self.assertEqual(len(list(self.root.glob("*.zip"))), 2)
