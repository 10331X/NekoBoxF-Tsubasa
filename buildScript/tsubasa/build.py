"""Build the independent arm64 proxy for a personal NekoBoxF Plus build."""
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import urllib.request
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
VERSION = "312.25"
SHA256 = "b4e2e859258666542c9953f3bc34d40efac153be1a648414593ec88d82b595fd"
URL = f"https://codeload.github.com/AFK-in-RL/yamabiko/zip/refs/tags/v{VERSION}"
OUTPUT = ROOT / "app/src/main/jniLibs/arm64-v8a/libtsubasa.so"


def main():
    OUTPUT.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        archive = Path(tmp) / "source.zip"
        if "YAMABIKO_SOURCE_ZIP" in os.environ:
            shutil.copyfile(os.environ["YAMABIKO_SOURCE_ZIP"], archive)
        else:
            with urllib.request.urlopen(URL, timeout=90) as stream, archive.open("wb") as dest:
                shutil.copyfileobj(stream, dest)
        if hashlib.sha256(archive.read_bytes()).hexdigest() != SHA256:
            raise RuntimeError("Unexpected Yamabiko source checksum")
        with zipfile.ZipFile(archive) as bundle:
            bundle.extractall(tmp)
        src = Path(tmp) / f"yamabiko-{VERSION}"
        entry = src / "cmd/nb4a"
        entry.mkdir()
        shutil.copyfile(HERE / "main.go", entry / "main.go")
        subprocess.run(["go", "build", "-mod=readonly", "-buildmode=pie", "-trimpath",
                        "-ldflags=-s -w", "-o", str(OUTPUT), "./cmd/nb4a"],
                       cwd=src, check=True, env=dict(os.environ, GOOS="android",
                                                     GOARCH="arm64", CGO_ENABLED="0"))


if __name__ == "__main__":
    main()
