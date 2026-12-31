"""Rebuild a private A8 preview from the current checkout, without publishing."""
import hashlib
import os
from pathlib import Path
import shutil
import struct
import subprocess
import sys
import json
from datetime import datetime, timezone
import zipfile

root = Path(__file__).resolve().parents[1]
os.chdir(root)
out = Path(os.environ.get("A8_OUT", root / "dist" / "a8")).resolve()
out.mkdir(exist_ok=True, parents=True)
portable = out / "Portable"
tags = "goolm"
env = dict(os.environ, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0")
def run(*args, **kw):
    subprocess.run(args, check=True, **kw)
def read(*args, **kw):
    return subprocess.check_output(args, **kw).decode("utf-8").strip()
def verify_pe(path):
    with path.open("rb") as f:
        assert f.read(2)==b"MZ", path
        f.seek(60)
        f.seek(struct.unpack("<I",f.read(4))[0])
        assert f.read(6)==b"PE\0\0d\x86", path
def regression():
    if os.name=="posix":
        # The upstream systemd permission fixture expects 0644 before install.
        os.umask(0o022)
    targets=["./core","./agent/...","./platform/telegram","./config","./cmd/...","./daemon","./internal/..."]
    if os.name=="nt":
        targets=["./core","./agent/codex","./agent/opencode","./platform/telegram","./config","./cmd/a8","./internal/a8"]
    with (out/"regression.txt").open("wb") as log:
        run("go","test","-p","2","-tags",tags+" a8_fulltest",*targets,stdout=log,stderr=subprocess.STDOUT)
        if os.name=="nt":
            run("go","test","-p","2","-tags",tags+" a8_fulltest","-run","^TestA8","./agent/acp","./agent/claudecode","./cmd/cc-connect",stdout=log,stderr=subprocess.STDOUT)
def build():
    if not (root/"web/dist/index.html").exists():
        npm=shutil.which("npm")
        if not npm: raise SystemExit("需要 npm 构建原版 Web 资源")
        lock=root/"web/package-lock.json"
        saved=lock.read_bytes() if lock.exists() else None
        try:
            shutil.copyfile(root/"packaging/web-npm-lock.json",lock)
            run(npm,"ci","--no-audit","--no-fund","--ignore-scripts",cwd=root/"web")
        finally:
            if saved is None: lock.unlink(missing_ok=True)
            else: lock.write_bytes(saved)
        run(npm,"run","build",cwd=root/"web")
        (root/"web/dist/.keep").touch()
    portable.mkdir(exist_ok=True)
    rev=read("git","rev-parse","--short","HEAD") if (root/".git").exists() else "source-archive"
    stamp=datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    for package,exe,extra in [("cc-connect","cc-connect.exe",""),("a8","A8 AI.exe","-H windowsgui")]:
        dest=portable/exe
        run("go","build","-tags",tags,"-ldflags",f"-s -w -X main.version=v1.5.5-a8.0.7.1 -X main.commit={rev} -X main.buildTime={stamp} {extra}","-o",dest,"./cmd/"+package,env=env)
        verify_pe(dest)
    if os.name=="nt":
        run("go","test","-tags","goolm a8_fulltest","./cmd/cc-connect","-run","TestA8FullRegistry|TestA8PlatformExamples")
        run("go","test","./cmd/a8","-count=1","-run","TestA8DPAPI|TestA8OfflineWindows",env=dict(os.environ,A8_TEST_WORKER=str(portable/"cc-connect.exe")))
    modules=read("go","list","-tags",tags,"-deps","-f",'{{if .Module}}{{.Module.Path}}|{{.Module.Version}}|{{.Module.Dir}}{{end}}',"./cmd/cc-connect","./cmd/a8",env=env)
    with (portable/"THIRD_PARTY.txt").open("w",encoding="utf-8") as f:
        f.write("Go\n"+(Path(read("go","env","GOROOT"))/"LICENSE").read_text(encoding="utf-8"))
        for line in sorted(set(modules.splitlines())):
            if "|" not in line: continue
            mod,v,base=line.split("|",2)
            if not v: continue
            f.write(f"\n\n{mod} {v}\n")
            for path in sorted(Path(base).iterdir()):
                if path.is_file() and path.name.lower().startswith(("license","licence","copying","notice")):
                    f.write(path.read_text(encoding="utf-8",errors="replace")+"\n")
        lock=json.loads((root/"packaging/web-npm-lock.json").read_text(encoding="utf-8"))
        f.write("\nWeb dependencies\n")
        for rel,meta in lock["packages"].items():
            if not rel or meta.get("dev"): continue
            f.write(f"\n{rel} {meta.get('version','')} {meta.get('license','')}\n")
            base=root/"web"/rel
            if not base.is_dir():continue
            for notice in sorted(base.iterdir()):
                if notice.is_file() and notice.name.lower().startswith(("license","licence","copying","notice")):
                    f.write(notice.read_text(encoding="utf-8",errors="replace")+"\n")
def zipfiles(dest,files):
    with zipfile.ZipFile(dest,"w",zipfile.ZIP_DEFLATED,compresslevel=8) as z:
        for path,name in files:z.write(path,name)
    with zipfile.ZipFile(dest) as z:assert z.testzip() is None
def package():
    if read("git","status","--porcelain","--untracked-files=no"):raise SystemExit("请先提交修改")
    for name in ("A8 AI.exe","cc-connect.exe"): verify_pe(portable/name)
    docs=["LICENSE","快速开始.txt","使用指南.md","TEST_REPORT.md","KNOWN_ISSUES.md","ACCEPTANCE.md","FEATURE_MATRIX.md",
          "docs/a8-07.md","docs/a8-06.md","docs/a8-platforms.md","docs/a8-auth.md","docs/a8-sessions.zh-CN.md","docs/a8-tasks.zh-CN.md","platform/telegram/A8.md","packaging/README.zh-CN.md"]
    for name in docs:shutil.copyfile(root/name,portable/Path(name).name)
    allowed={Path(n).name for n in docs}|{"A8 AI.exe","cc-connect.exe","THIRD_PARTY.txt"}
    if {p.name for p in portable.iterdir()}!=allowed:raise SystemExit("请检查便携版目录中的文件")
    run(sys.executable,"packaging/setup.py",out)
    verify_pe(out/"Setup.exe")
    zipfiles(out/"Portable.zip",[(f,"A8 AI/"+f.name) for f in sorted(portable.iterdir())])
    run("git","archive","--format=zip","--prefix=A8-AI/","-o",out/"Source.zip","HEAD")
    names=["Setup.exe","Portable.zip","Source.zip","TEST_REPORT.md","使用指南.md","ACCEPTANCE.md","KNOWN_ISSUES.md","LICENSE","FEATURE_MATRIX.md","HANDOFF.md","快速开始.txt"]
    for n in names[3:]:shutil.copyfile(root/n,out/n)
    if (out/"regression.txt").exists():names.append("regression.txt")
    def checksums(items):
        return "".join(hashlib.sha256((out/n).read_bytes()).hexdigest()+"  "+n+"\n" for n in items)
    (out/"SHA256SUMS.txt").write_text(checksums(names),encoding="utf-8")
    bundle="A8-AI-Windows-x64-v0.7.1-preview.zip"
    zipfiles(out/bundle,[(out/n,n) for n in names+["SHA256SUMS.txt"]])
    (out/"Release.sha256").write_text(checksums([bundle]),encoding="utf-8")
if __name__=="__main__":
    for op in sys.argv[1:] or ["test","build","package"]:
        {"test":regression,"build":build,"package":package}[op]()
