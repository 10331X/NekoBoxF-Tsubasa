"""Run an Android libcore build with an isolated x/sys ARM64 fallback."""
import json
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile


def build(command):
    core = Path.cwd()
    if (core / "go.mod").read_text().splitlines()[0] != "module libcore":
        raise RuntimeError("Run from libcore")
    module = json.loads(subprocess.check_output(
        ["go", "mod", "download", "-json", "golang.org/x/sys"]
    ))
    if module["Version"] != "v0.50.0":
        raise RuntimeError("Review the Android ARM64 CPU fallback for the new x/sys version")

    # Keep the same directory depth for libneko and sing-box relative replaces.
    # gomobile creates its own go.mod from the source module replacements.
    with tempfile.TemporaryDirectory(prefix=".libcore-", dir=core.parent) as temp:
        stage = Path(temp)
        shutil.copytree(core, stage, dirs_exist_ok=True,
                        ignore=shutil.ignore_patterns(".build", "*.aar", "*.jar", ".git"))
        if (core / ".build/native").is_dir():
            shutil.copytree(core / ".build/native", stage / ".build/native")
        dep = stage / ".build/sys"
        shutil.copytree(module["Dir"], dep, copy_function=shutil.copyfile)
        source = dep / "cpu/cpu_linux_arm64.go"
        code = source.read_text(encoding="utf-8")
        old = "if linuxKernelCanEmulateCPUID() {"
        if code.count(old) != 1 or code.count('"strings"') != 1:
            raise RuntimeError("Unexpected x/sys CPU detection code")
        # Android may deny /proc/self/auxv. Kernel version alone cannot tell
        # whether the ARM translator supports MRS. Use the cpuinfo fallback.
        code = code.replace('"strings"', '"runtime"\n\t"strings"')
        code = code.replace(old, 'if runtime.GOOS != "android" && linuxKernelCanEmulateCPUID() {')
        source.write_text(code, encoding="utf-8")
        subprocess.run(["go", "mod", "edit", "-replace=golang.org/x/sys=./.build/sys"],
                       cwd=stage, check=True)
        subprocess.run(command, cwd=stage, check=True)


if __name__ == "__main__":
    if not sys.argv[1:]:
        sys.exit("Pass a build command with an absolute output path")
    build(sys.argv[1:])
