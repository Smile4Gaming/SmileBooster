"""Writes the GitHub release notes for one version.

Usage: release_notes.py <version> <path to SmileBoosterSetup.exe> [signed]

The notes keep the line "SHA-256 of SmileBoosterSetup.exe: `...`": the app reads
it to check the installer before it updates itself.
"""
import hashlib
import json
import pathlib
import sys

version, exe = sys.argv[1], pathlib.Path(sys.argv[2])
signed = len(sys.argv) > 3 and sys.argv[3] == "signed"
root = pathlib.Path(__file__).resolve().parents[2]
log = json.loads((root / "internal/selfupdate/changelog.json").read_text(encoding="utf-8"))
entry = next((e for e in log if e.get("version") == version), None)
if entry is None:
    sys.exit(f"changelog.json has no entry for {version}")
sha = hashlib.sha256(exe.read_bytes()).hexdigest()

out = [
    "## Download · التحميل",
    "",
    "Download **SmileBoosterSetup.exe** from **Assets** below.",
    "نزّل ملف **SmileBoosterSetup.exe** من **Assets** تحت.",
    "",
    "Install steps and requirements: [English](https://github.com/Smile4Gaming/SmileBooster#how-to-install) · [العربي](https://github.com/Smile4Gaming/SmileBooster#طريقة-التثبيت)",
    "",
    '> If Windows shows "Windows protected your PC", click **More info**, then **Run anyway**.',
    '> لو طلعت رسالة "Windows protected your PC"، اضغط **More info** بعدين **Run anyway**.',
    "",
    f"### New in {version}",
    "",
]
out += [f"- {i['en']}" for i in entry["items"]]
out += ["", f"### الجديد في {version}", ""]
out += [f"- {i['ar']}" for i in entry["items"]]
out += [""]
if signed:
    out += [
        "Free code signing provided by [SignPath.io](https://about.signpath.io/), certificate by [SignPath Foundation](https://signpath.org/). "
        "[Code signing policy](https://github.com/Smile4Gaming/SmileBooster/blob/main/CODE_SIGNING.md)",
        "",
    ]
out += [f"SHA-256 of SmileBoosterSetup.exe: `{sha}`"]
print("\n".join(out))
