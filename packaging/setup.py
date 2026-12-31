"""Build a per-user NSIS installer from the finished portable tree."""
import os
from pathlib import Path
import subprocess
import sys
import tempfile

out = Path(sys.argv[1] if len(sys.argv) > 1 else "/workspace/out").resolve()
src = out / "Portable"
for name in ("A8 AI.exe", "cc-connect.exe"):
    if not (src / name).is_file():
        raise SystemExit(f"缺少构建产物 {name}")
with tempfile.TemporaryDirectory(dir=out) as stage:
    manifest = Path(stage) / "remove.nsh"
    lines = []
    for path in sorted(src.rglob("*"), reverse=True):
        rel = str(path.relative_to(src)).replace("/", "\\")
        if any(ch in rel for ch in '"$*?:\r\n') or path.is_symlink() or rel.lower() == "uninstall.exe":
            raise SystemExit(f"不支持的包内路径 {rel}")
        action = "RMDir" if path.is_dir() else "Delete"
        lines.append(f'{action} "$INSTDIR\\{rel}"\n')
    manifest.write_text("".join(lines), encoding="utf-8-sig")
    subprocess.run([os.getenv("MAKENSIS", "makensis"), "-V2", "-INPUTCHARSET", "UTF8",
                    f"-DOUTPUT={out / 'Setup.exe'}", f"-DPAYLOAD={src}",
                    f"-DMANIFEST={manifest}", "setup.nsi"], cwd=Path(__file__).parent, check=True)
