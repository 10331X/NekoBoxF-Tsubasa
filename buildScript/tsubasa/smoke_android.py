"""Install and cold-start Plus on a dedicated Android emulator. No physical devices."""
import argparse
from pathlib import Path
import re
import subprocess
import time

PACKAGE = "com.nb4a.tsubasa"
ACTIVITY = "io.nekohasekai.sagernet.ui.MainActivity"


def smoke(adb, serial, apk, rounds=1):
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
    # Avoid mistaking the first-run notification dialog for an app crash.
    if int(run("shell", "getprop", "ro.build.version.sdk")) >= 33:
        run("shell", "pm", "grant", PACKAGE, "android.permission.POST_NOTIFICATIONS")

    def pid():
        try:
            return run("shell", "pidof", PACKAGE)
        except subprocess.CalledProcessError as exc:
            raise RuntimeError("Plus exited during startup. Inspect adb logcat -b crash") from exc

    for attempt in range(1, rounds + 1):
        output = run("shell", "am", "start", "-S", "-W", "-n", PACKAGE + "/" + ACTIVITY,
                     timeout=240)
        print(output, flush=True)
        if "Status: ok" not in output:
            raise RuntimeError("Android did not report a successful start")
        initial = pid()
        time.sleep(10)
        focused = run("shell", "dumpsys", "activity", "activities")
        if not initial or initial != pid() or not any(
            "ResumedActivity" in line and PACKAGE + "/" + ACTIVITY in line
            for line in focused.splitlines()
        ):
            raise RuntimeError("MainActivity did not remain active, inspect emulator logcat")
        print(f"Cold start {attempt}/{rounds} passed. MainActivity is still active.", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("apk", type=Path)
    parser.add_argument("--adb", default="adb")
    parser.add_argument("--serial", required=True)
    parser.add_argument("--rounds", type=int, default=1)
    args = parser.parse_args()
    if args.rounds < 1:
        parser.error("--rounds must be positive")
    smoke(args.adb, args.serial, args.apk, args.rounds)
