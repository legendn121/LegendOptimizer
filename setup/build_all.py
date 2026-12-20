"""Builds Legend Optimizer, Legend Presence and a setup exe for each.
Paths below are from the build machine; change them to where your copies live.
Run from anywhere: python3 /home/claude/build_all.py"""
import json, os, shutil, subprocess

VER = "1.1.0"
OUT = "/mnt/user-data/outputs/release"
os.makedirs(OUT, exist_ok=True)

def rc(path, name, exe, manifest_desc=None, ver=VER):
    v = ver.split(".") + ["0"]
    vv = ",".join(v[:4])
    text = f'''1 ICON "app.ico"
1 24 "app.manifest"
1 VERSIONINFO
FILEVERSION {vv}
PRODUCTVERSION {vv}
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
      VALUE "FileVersion", "{ver}.0"
      VALUE "InternalName", "{name.replace(' ', '-')}"
      VALUE "LegalCopyright", "Copyright (c) 2026 Legend, MIT License"
      VALUE "OriginalFilename", "{exe}"
      VALUE "ProductName", "{name}"
      VALUE "ProductVersion", "{ver}.0"
    END
  END
  BLOCK "VarFileInfo"
  BEGIN
    VALUE "Translation", 0x409, 1200
  END
END
'''
    open(os.path.join(path, "app.rc"), "w").write(text)
    man = f'''<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="Legend.{name.replace(' ', '')}" version="{'.'.join(v[:4])}" processorArchitecture="*"/>
  <description>{name}</description>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security>
      <requestedPrivileges>
        <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
      </requestedPrivileges>
    </security>
  </trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}}"/>
    </application>
  </compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness>
    </windowsSettings>
  </application>
</assembly>
'''
    open(os.path.join(path, "app.manifest"), "w").write(man)
    subprocess.run(["llvm-rc", "/fo", "app.res", "app.rc"], cwd=path, check=True)
    subprocess.run(["llvm-cvtres", "/machine:x64", "/out:rsrc_windows_amd64.syso", "app.res"], cwd=path, check=True)
    os.remove(os.path.join(path, "app.res"))

def gobuild(path, out):
    env = dict(os.environ, GOOS="windows", GOARCH="amd64")
    subprocess.run(["go", "build", "-trimpath", "-ldflags", "-s -w -H windowsgui", "-o", out, "."], cwd=path, env=env, check=True)

APPS = [
    dict(src="/home/claude/pcopt", name="Legend Optimizer", exe="Legend Optimizer.exe", key="LegendOptimizer",
         icon_png="/home/claude/pcopt/ui/icon.png", presence=False, old=[],
         blurb="A Windows 11 tune-up tool: see what's using your memory, switch off what you don't need, and install your apps in one click. Nothing is ever deleted, and every change can be undone."),
    dict(src="/home/claude/dstatus", name="Legend Presence", exe="Legend Presence.exe", key="LegendPresence",
         icon_png="/home/claude/dstatus/ui/art/face.png", presence=True, old=["Discord Status.exe"],
         blurb="Set your own Discord status in a few clicks. Pick a profile like Minecraft or Poetry, add pictures, buttons and a timer, and it shows on your profile."),
]

INST = "/home/claude/installer"
for a in APPS:
    # the app itself
    rc(a["src"], a["name"], a["exe"])
    app_out = os.path.join(OUT, a["exe"])
    gobuild(a["src"], app_out)
    # its setup
    pay = os.path.join(INST, "payload")
    shutil.rmtree(pay, ignore_errors=True); os.makedirs(pay)
    import gzip
    with open(app_out, "rb") as fi, gzip.open(os.path.join(pay, "app.exe.gz"), "wb", 9) as fo:
        fo.write(fi.read())
    json.dump(dict(name=a["name"], exe=a["exe"], key=a["key"], version=VER, blurb=a["blurb"], presence=a["presence"], oldExes=a["old"]),
              open(os.path.join(pay, "config.json"), "w"), indent=2)
    shutil.copy(a["icon_png"], os.path.join(INST, "ui", "icon.png"))
    shutil.copy(os.path.join(a["src"], "app.ico"), os.path.join(INST, "app.ico"))
    rc(INST, a["name"] + " Setup", a["name"] + " Setup.exe")
    gobuild(INST, os.path.join(OUT, a["name"] + " Setup.exe"))
    print("built", a["name"])

for f in sorted(os.listdir(OUT)):
    print(f, os.path.getsize(os.path.join(OUT, f)) // 1024, "KB")
