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

        context = patch.multiple(release, ROOT=self.root, BUILD=self.root, STAGE=self.stage, download=download)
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

    def file(self, name, data=b"temporary"):
        path = self.root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)
        return path

    def test_platform_scoped_cleanup(self):
        mac = [self.file(f"release-work/mac/1.2.3/{name}/item")
               for name in ("objects", "diag", "verification", "testpack", "unpacked")]
        android = [self.file(f"android/build/{name}/item")
                   for name in ("intermediates", "native", "tmp", "outputs/apk/release")]
        android.append(self.file("android/build/outputs/mapping/release/mapping.txt"))
        android.append(self.file("release-work/android/1.2.3/verification/sample"))
        self.file("android/build/.release-start", b"1.2.3")
        keep = [self.file(name) for name in (
            "Frameport-1.2.3-mapping.txt", "Frameport-1.2.3.dSYM.zip",
            "android/build/outputs/apk/debug/file", "android/build/reports/lint",
            "release-work/mac/1.2.4/objects/item", "gradle-cache/item", "go-cache/item")]
        for platform, suffix in release.SUFFIX.items():
            self.remote[release.tag(platform, "1.2.3")] = b"package"
            keep.append(self.file(f"Frameport-1.2.3-{suffix}", b"package"))
            release.finish(platform, "1.2.3", True)
        self.assertTrue(all(p.exists() for p in mac + android))
        release.finish("mac", "1.2.3")
        self.assertFalse(any(p.exists() for p in mac))
        self.assertTrue(all(p.exists() for p in android))
        release.finish("android", "1.2.3")
        release.finish("android", "1.2.3")
        self.assertFalse(any(p.exists() for p in android))
        self.assertTrue(all(p.exists() for p in keep))

    def test_protected_workspaces(self):
        work = self.root / "release-work/mac/1.2.3"
        target = self.file("outside/file")
        key = self.file("release-work/mac/1.2.3/testpack/signing.jks")
        (work / "diag").symlink_to(target.parent)
        (work / "testpack/link").symlink_to(target)
        plain = self.file("release-work/mac/1.2.3/unpacked/app")
        self.file("Frameport-1.2.3-Mac.zip")
        self.remote["v1.2.3"] = b"mismatch"
        with self.assertRaises(ValueError):
            release.finish("mac", "1.2.3")
        self.assertTrue(plain.exists())
        self.remote["v1.2.3"] = b"temporary"
        release.finish("mac", "1.2.3")
        self.assertTrue(target.exists() and key.exists() and (work / "diag").is_symlink())
        self.assertFalse(plain.exists())

    def test_unarchived_mapping_and_newer_build_are_preserved(self):
        started = self.file("android/build/.release-start", b"1.2.3")
        mapping = self.file("android/build/outputs/mapping/release/mapping.txt")
        native = self.file("android/build/native/lib.so")
        self.file("Frameport-1.2.3-Android.apk")
        self.remote["android-v1.2.3"] = b"temporary"
        release.finish("android", "1.2.3")
        self.file("Frameport-1.2.3-mapping.txt", b"different")
        release.finish("android", "1.2.3")
        started.write_bytes(b"1.2.4")
        self.file("Frameport-1.2.3-mapping.txt")
        release.finish("android", "1.2.3")
        self.assertTrue(native.exists() and mapping.exists())
