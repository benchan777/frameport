"""Publish or finish a browser upload, verify GitHub assets and prune duplicates."""
import argparse
import hashlib
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
BUILD = ROOT / "build"
STAGE = Path("/workspace/shared/frameport-releases")
VERSION = r"[0-9]+\.[0-9]+\.[0-9]+"
SUFFIX = {"android": "Android.apk", "mac": "Mac.zip"}


def digest(path):
    h = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            h.update(chunk)
    return h.digest()


def tag(platform, version):
    return ("android-v" if platform == "android" else "v") + version


def regular(path):
    return path.is_file() and path.resolve() == path.absolute()


def download(release, name, directory):
    subprocess.run(["gh", "release", "download", release, "--pattern", name,
                    "--dir", str(directory)], cwd=ROOT, check=True)


def verify(release, path):
    with tempfile.TemporaryDirectory(prefix="frameport-verify-") as tmp:
        download(release, path.name, Path(tmp))
        remote = Path(tmp) / path.name
        if not regular(remote) or not remote.stat().st_size or digest(path) != digest(remote):
            raise ValueError(f"GitHub file mismatch for {path.name}")
        return digest(remote)


def finish(platform, version, dry_run=False):
    suffix = SUFFIX[platform]
    current = BUILD / f"Frameport-{version}-{suffix}"
    if not regular(current):
        raise ValueError(f"Missing or unsafe package {current}")
    verified = verify(tag(platform, version), current)
    print(f"Verified {current.name} SHA-256 {verified.hex()}")
    freed = 0
    for path in sorted(BUILD.glob(f"Frameport-*-{suffix}")):
        match = re.fullmatch(rf"Frameport-({VERSION})-{re.escape(suffix)}", path.name)
        if not match or not regular(path):
            continue
        old = match[1]
        if tuple(map(int, old.split("."))) > tuple(map(int, version.split("."))):
            continue
        if path == current:
            expected = verified
            candidates = [STAGE / path.name]
        else:
            try:
                expected = verify(tag(platform, old), path)
            except (OSError, ValueError, subprocess.CalledProcessError) as error:
                print(f"Keeping {path.name} and staging copy ({error})")
                continue
            candidates = [STAGE / path.name, path]
        for candidate in candidates:
            if not regular(candidate) or digest(candidate) != expected:
                continue
            size = candidate.stat().st_size
            if not dry_run:
                candidate.unlink()
            freed += size
            print("Would remove" if dry_run else "Removed", candidate)
    print("Reclaimable bytes" if dry_run else "Removed bytes", freed)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["publish", "stage", "finish", "preview"])
    parser.add_argument("platform", choices=SUFFIX)
    parser.add_argument("version")
    parser.add_argument("--notes", type=Path)
    args = parser.parse_args()
    platform, version = args.platform, args.version
    if not re.fullmatch(VERSION, version):
        parser.error("Expected a version like 0.53.5")
    package = BUILD / f"Frameport-{version}-{SUFFIX[platform]}"
    if not regular(package) or not package.stat().st_size:
        parser.error(f"Missing or unsafe package {package}")
    if args.action == "stage":
        STAGE.mkdir(parents=True, exist_ok=True)
        if STAGE.resolve() != STAGE:
            parser.error("Unsafe staging directory")
        dest = STAGE / package.name
        if not regular(dest):
            with package.open("rb") as src, dest.open("xb") as out:
                shutil.copyfileobj(src, out)
        if digest(dest) != digest(package):
            parser.error(f"Different file in staging directory at {dest}")
        print(dest)
        return
    if args.action == "publish":
        if not args.notes or not args.notes.is_file():
            parser.error("Provide --notes with the platform release notes")
        subprocess.run(["gh", "release", "create", tag(platform, version), str(package),
                        "--verify-tag", "--prerelease", "--title",
                        f"Frameport {version} · {platform.capitalize()}",
                        "--notes-file", str(args.notes.resolve())], cwd=ROOT, check=True)
    finish(platform, version, args.action == "preview")


if __name__ == "__main__":
    main()
