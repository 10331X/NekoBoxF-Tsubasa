"""Install and cold-start Plus on a dedicated Android emulator. No physical devices."""
import argparse
from pathlib import Path
import re
import subprocess
import time

PACKAGE = "com.nb4a.tsubasa"
ACTIVITY = "io.nekohasekai.sagernet.ui.MainActivity"


def smoke(adb, serial, apk):
    if not re.fullmatch(r"emulator-\d+", serial):
        raise ValueError("Specify a dedicated emulator serial")

    def run(*args, timeout=90):
        return subprocess.check_output(
            [adb, "-s", serial, *args], timeout=timeout, encoding="utf-8", errors="replace"
        ).strip()

    if run("shell", "getprop", "ro.kernel.qemu") != "1":
        raise RuntimeError("not an Android emulator")
    if "arm64-v8a" not in run("shell", "getprop", "ro.product.cpu.abilist").split(","):
        raise RuntimeError("emulator cannot run arm64-v8a")
    result = run("install", "-r", str(apk), timeout=240)
    if "Success" not in result:
        raise RuntimeError(result)
    print("Installed", apk.name, flush=True)
    output = run("shell", "am", "start", "-S", "-W", "-n", PACKAGE + "/" + ACTIVITY,
                 timeout=240)
    print(output, flush=True)
    if "Status: ok" not in output:
        raise RuntimeError("Android did not report a successful start")
    pid = run("shell", "pidof", PACKAGE)
    time.sleep(10)
    focused = run("shell", "dumpsys", "activity", "activities")
    if not pid or pid != run("shell", "pidof", PACKAGE) or not any(
        "ResumedActivity" in line and PACKAGE + "/" + ACTIVITY in line
        for line in focused.splitlines()
    ):
        raise RuntimeError("MainActivity did not remain active, inspect emulator logcat")
    print("Cold start passed. MainActivity is still active.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("apk", type=Path)
    parser.add_argument("--adb", default="adb")
    parser.add_argument("--serial", required=True)
    args = parser.parse_args()
    smoke(args.adb, args.serial, args.apk)
