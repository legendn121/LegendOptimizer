"""Builds the app and its setup into dist/.

    python3 setup/build.py

Needs Go 1.24+ and LLVM (llvm-rc and llvm-cvtres, for the icon and version
info), both on PATH. Works on Windows, Linux and macOS.
"""

import gzip
import json
import os
import shutil
import subprocess
from pathlib import Path

VERSION = "1.3.0"
NAME = "Legend Optimizer"
KEY = "LegendOptimizer"  # registry key and install folder
OLD_EXES = []  # names earlier versions used
BLURB = "See what is using your memory, turn off the Windows settings you don't need and install your apps. Every change can be undone."
ICON = "ui/icon.png"
PRESENCE = False

SETUP = Path(__file__).resolve().parent
ROOT = SETUP.parent
DIST = ROOT / "dist"

RC = """1 ICON "app.ico"
1 24 "app.manifest"
1 VERSIONINFO
FILEVERSION {commas}
PRODUCTVERSION {commas}
FILEFLAGSMASK 0x3fL
FILEFLAGS 0x0L
FILEOS 0x40004L
FILETYPE 0x1L
FILESUBTYPE 0x0L
BEGIN
  BLOCK "StringFileInfo"
  BEGIN
    BLOCK "040904B0"
    BEGIN
      VALUE "CompanyName", "Legend"
      VALUE "FileDescription", "{name}"
      VALUE "FileVersion", "{version}.0"
      VALUE "InternalName", "{internal}"
      VALUE "LegalCopyright", "Copyright (c) 2026 Legend, MIT License"
      VALUE "OriginalFilename", "{name}.exe"
      VALUE "ProductName", "{name}"
      VALUE "ProductVersion", "{version}.0"
    END
  END
  BLOCK "VarFileInfo"
  BEGIN
    VALUE "Translation", 0x409, 1200
  END
END
"""


def resources(folder, name):
    """Turns app.rc, app.ico and app.manifest into the .syso file Go links in."""
    commas = VERSION.replace(".", ",") + ",0"
    (folder / "app.rc").write_text(RC.format(commas=commas, name=name, version=VERSION, internal=name.replace(" ", "-")))
    subprocess.run(["llvm-rc", "/fo", "app.res", "app.rc"], cwd=folder, check=True)
    subprocess.run(["llvm-cvtres", "/machine:x64", "/out:rsrc_windows_amd64.syso", "app.res"], cwd=folder, check=True)
    (folder / "app.res").unlink()


def go_build(folder, out):
    env = dict(os.environ, GOOS="windows", GOARCH="amd64")
    subprocess.run(["go", "build", "-trimpath", "-ldflags", "-s -w -H windowsgui", "-o", str(out), "."], cwd=folder, env=env, check=True)


def main():
    DIST.mkdir(exist_ok=True)
    app = DIST / f"{NAME}.exe"
    resources(ROOT, NAME)
    go_build(ROOT, app)

    # The setup carries the app inside it.
    payload = SETUP / "payload"
    payload.mkdir(exist_ok=True)
    with gzip.open(payload / "app.exe.gz", "wb", 9) as f:
        f.write(app.read_bytes())
    config = dict(name=NAME, exe=app.name, key=KEY, version=VERSION, blurb=BLURB, presence=PRESENCE, oldExes=OLD_EXES)
    (payload / "config.json").write_text(json.dumps(config, indent=2))
    shutil.copy(ROOT / ICON, SETUP / "ui" / "icon.png")
    shutil.copy(ROOT / "app.ico", SETUP / "app.ico")
    resources(SETUP, f"{NAME} Setup")
    go_build(SETUP, DIST / f"{NAME} Setup.exe")

    for f in sorted(DIST.glob("*.exe")):
        print(f"{f.name}  {f.stat().st_size / 1e6:.1f} MB")


if __name__ == "__main__":
    main()
