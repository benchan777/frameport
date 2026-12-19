"""Stage a private SDK copy for mac/cross-build.sh. Run once per toolchain."""
import os
import re
import shutil
import sys
from pathlib import Path

base = Path(os.environ["FP_MAC_TOOLS"]).resolve()
swift = base / "swift/usr/lib/swift"
sdk = base / "MacOSX.sdk"
link = base / "link-sdk"
resources = base / "resources"
if len(sys.argv) != 2 or not (swift / "shims").is_dir():
    sys.exit("Extract Swift under FP_MAC_TOOLS/swift and pass the original SDK directory")
source = Path(sys.argv[1]).resolve(strict=True)
if source in base.parents or source == base or any(p.exists() for p in (sdk, link, resources)):
    sys.exit("Use a fresh toolchain directory outside the original SDK")
interface = Path("System/Library/Frameworks/SwiftUICore.framework/Modules/SwiftUICore.swiftmodule/arm64e-apple-macos.swiftinterface")
# The Linux host lacks SwiftUIMacros. Keep the State property wrapper.
text, count = re.subn(r"^.*public macro State[<(].*\n.*StateMacro.*\n\)\n", "", (source / interface).read_text(), flags=re.M)
if count != 3:
    sys.exit("Unexpected SwiftUICore interface. Check the SDK version")
shutil.copytree(source, sdk, symlinks=True)
out = sdk / interface
if out.is_symlink() or sdk not in out.resolve().parents:
    sys.exit("Unexpected SDK interface link")
out.chmod(0o644)
out.write_text(text)
(sdk / "usr/include/SwiftShims").symlink_to(swift / "shims")
(swift / "macosx").mkdir(exist_ok=True)
(resources / "macosx").mkdir(parents=True)
for name in ("shims", "clang", "host", "apinotes"):
    (resources / name).symlink_to(swift / name)

# LLVM 18 does not recognize the new arm64e.x1 target in text stubs.
def targets(match):
    names = [x.strip() for x in match[1].split(",")]
    return " [ " + ", ".join(x for x in names if not x.startswith("arm64e.x1-")) + " ]"

for p in sdk.rglob("*"):
    if not p.is_symlink() and p.suffix != ".tbd":
        continue
    dest = link / p.relative_to(sdk)
    dest.parent.mkdir(parents=True, exist_ok=True)
    if p.is_symlink():
        dest.symlink_to(p.readlink())
    else:
        dest.write_text(re.sub(r"(?<=targets:)\s*\[([^\]]+)\]", targets, p.read_text()))
