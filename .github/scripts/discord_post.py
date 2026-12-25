"""Writes version notes in the Discord updates channel.

Usage: discord_post.py release <tag>    one version, when it is published
       discord_post.py history <tag>    every version from the first up to <tag>
       add --dry to print the messages instead of sending them

The notes come from internal/selfupdate/changelog.json. The channel's webhook
link is in the DISCORD_UPDATES_WEBHOOK secret and is never printed.
"""
import json
import os
import pathlib
import sys
import time
import urllib.error
import urllib.request

SITE = "https://app.smileserver.uk"
RED = 0xE8141E
root = pathlib.Path(__file__).resolve().parents[2]


def number(v):
    return tuple(int(x) for x in v.split("."))


def message(entry, latest):
    ar_name = entry.get("label_ar", entry["version"])
    en_name = entry.get("label_en", entry["version"])
    ar = {"title": f"الجديد في Smile Booster {ar_name}", "color": RED,
          "description": "\n".join("• " + i["ar"] for i in entry["items"])}
    en = {"title": f"New in Smile Booster {en_name}", "color": RED,
          "description": "\n".join("• " + i["en"] for i in entry["items"])}
    msg = {"embeds": [ar, en], "allowed_mentions": {"parse": []}}
    if latest:
        msg["content"] = (f"@everyone\n🚀 نزلت نسخة جديدة من Smile Booster: **{entry['version']}**\n"
                          f"التحميل · Download: {SITE}")
        msg["allowed_mentions"] = {"parse": ["everyone"]}
    return msg


def split(msg):
    """Discord takes 4096 characters in one embed and 6000 in one message."""
    for e in msg["embeds"]:
        if len(e["description"]) > 4096:
            e["description"] = e["description"][:4000].rsplit("\n", 1)[0] + f"\n… {SITE}"
    if sum(len(e["title"]) + len(e["description"]) for e in msg["embeds"]) <= 5900:
        return [msg]
    first = {**msg, "embeds": msg["embeds"][:1]}
    return [first, {"embeds": msg["embeds"][1:], "allowed_mentions": {"parse": []}}]


def send(hook, msg):
    msg = {**msg, "username": "Smile Booster", "avatar_url": SITE + "/assets/icon.png"}
    body = json.dumps(msg, ensure_ascii=False).encode()
    for _ in range(5):
        req = urllib.request.Request(hook + "?wait=true", data=body, headers={
            "Content-Type": "application/json", "User-Agent": "SmileBooster-Updates (github, 1.0)"})
        try:
            with urllib.request.urlopen(req, timeout=30):
                return
        except urllib.error.HTTPError as e:
            if e.code != 429:
                sys.exit(f"Discord answered {e.code}: {e.read().decode(errors='replace')[:300]}")
            time.sleep(float(e.headers.get("Retry-After", 5)) + 1)
    sys.exit("Discord kept asking to wait")


def main():
    args = [a for a in sys.argv[1:] if a != "--dry"]
    dry = "--dry" in sys.argv
    mode, last = args[0], args[1].removeprefix("v")
    log = json.loads((root / "internal/selfupdate/changelog.json").read_text(encoding="utf-8-sig"))
    if mode == "history":
        # a version still being worked on is in the file too, so stop at the published one
        entries = sorted((e for e in log if number(e["version"]) <= number(last)), key=lambda e: number(e["version"]))
    else:
        entries = [e for e in log if e["version"] == last]
    if not entries or entries[-1]["version"] != last:
        sys.exit(f"changelog.json has no entry for {last}")
    hook = os.environ.get("DISCORD_UPDATES_WEBHOOK", "").strip()
    if not dry and not hook.startswith("https://discord.com/api/webhooks/"):
        sys.exit("The DISCORD_UPDATES_WEBHOOK secret is missing or isn't a Discord webhook link")
    for e in entries:
        for m in split(message(e, e["version"] == last)):
            if dry:
                n = sum(len(x["title"]) + len(x["description"]) for x in m["embeds"])
                print(e["version"], n, max(len(x["description"]) for x in m["embeds"]), m["allowed_mentions"], repr(m.get("content", "")))
            else:
                send(hook, m)
                time.sleep(2)
        if not dry:
            print("posted", e["version"])


main()
