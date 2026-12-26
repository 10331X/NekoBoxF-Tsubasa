"""Check the packaged Go library, including imports that JNI export tests miss."""
import argparse
from pathlib import Path
import subprocess
import tempfile
import zipfile


def check(apk: Path, nm: str):
    with zipfile.ZipFile(apk) as package:
        if any(p.endswith("/libtsubasa.so") for p in package.namelist()):
            raise RuntimeError("standalone engine included")
        lib = package.read("lib/arm64-v8a/libgojni.so")
    for path in [b"libcore/protocol/tsubasa", b"sing-box/protocol/hysteria2"]:
        if path not in lib:
            raise RuntimeError(f"missing native protocol {path!r}")
    with tempfile.TemporaryDirectory() as temp:
        so = Path(temp) / "libgojni.so"
        so.write_bytes(lib)
        symbols = subprocess.check_output(
            [nm, "-D", "--undefined-only", str(so)], text=True
        )
    # Standard Android imports are expected. Go packages must resolve at link time.
    missing = [line for line in symbols.splitlines() if "/" in line or "runtime." in line]
    if missing:
        raise RuntimeError("unresolved Go imports\n" + "\n".join(missing))
    print("Native library checks passed:", apk.name)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("apk", type=Path)
    parser.add_argument("--nm", default="llvm-nm", help="NDK llvm-nm executable")
    args = parser.parse_args()
    check(args.apk, args.nm)
