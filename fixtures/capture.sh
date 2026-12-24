#!/bin/sh
# Recapture fixtures/ from this host: every command here only reads. Run
# it with no flkt-* test apps on the host, then review the diff and the
# snapshots (make snapshots). The tests go by minecraft-flk's name, not by
# which other apps there are, their order or what's stopped.
# backups-sample.json and lsblk-snapshot.json aren't recaptured: they came
# from a test app and a snapshot that's gone.
set -eu
cd "$(dirname "$0")"
APP=minecraft-flk
F() { NO_COLOR=1 flk "$@"; }

# mask_log takes what identifies people out of a Minecraft server's log:
# player names become player1, player2... (learned from the lines that
# introduce one: joined, left, logged in, lost connection, UUID of player,
# Geyser's "connected with username"; a name that only shows in some other
# line of the 40 stays, so read the diff),
# what they said or ran is dropped, account UUIDs are zeroed, and every
# address that isn't the machine's own side (0.0.0.0, 127.*, flk's
# 172.30.*) becomes 203.0.113.1, a documentation address.
mask_log() {
  python3 -c '
import re, sys
lines = sys.stdin.read().split("\n")
name = r"([.*]?[A-Za-z0-9_]{2,16})"   # Bedrock players (Floodgate) lead with . or *
intro = [r"UUID of player " + name + r" is", r"\]: " + name + r" joined the game", r"\]: " + name + r" left the game",
         r"\]: " + name + r"\[/[0-9a-fA-F.:\[\]]+\] logged in", r"\]: " + name + r" lost connection",
         r"\]: " + name + r" \(/[0-9.:]+\) lost connection", r"\]: (?:\[Not Secure\] )?<" + name + r">",
         r"\]: " + name + r" issued server command", r"Disconnecting " + name + r" \(/", r"com\.mojang\.authlib\.GameProfile@\w+\[id=[^,]*,name=" + name,
         r"Player connected with username " + name, r"logged in as:? " + name, r"\"player\":\"" + name + r"\""]
names = {}
for l in lines:
    for pat in intro:
        for n in re.findall(pat, l):
            names.setdefault(n.lstrip(".*"), "player%d" % (len(names) + 1))   # Geyser writes the same player without the mark
out = []
for l in lines:
    l = re.sub(r"(\]: (?:\[Not Secure\] )?<[^>]+>).*", r"\1 (masked)", l)        # chat
    l = re.sub(r"( issued server command: ).*", r"\1(masked)", l)
    for n in sorted(names, key=len, reverse=True):
        l = re.sub(r"(?<![A-Za-z0-9_])[.*]?" + re.escape(n) + r"(?![A-Za-z0-9_])", names[n], l)
    l = re.sub(r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}", "00000000-0000-0000-0000-000000000000", l)
    l = re.sub(r"(?<![0-9.])(?!0\.0\.0\.0|127\.|172\.30\.)[0-9]{1,3}(?:\.[0-9]{1,3}){3}(?![0-9.])", "203.0.113.1", l)
    out.append(l)
sys.stdout.write("\n".join(out))
'
}

F context --all --json > context-all.json
F context --all > context-all.txt
F context --all --json --no-host > context-all-nohost.json
(cd ~ && NO_COLOR=1 flk context) > context.txt
F -a $APP context --json > context-$APP.json
F help --all --json > help-all.json
# every guide flk's own table names (a new topic needs no change here)
for t in $(python3 -c "import json; print(' '.join(json.load(open('help-all.json'))['topics']))"); do F help $t > help-$t.txt; done
F doctor --json > doctor.json
F apps list --json > apps-list.json
F ports list --json > ports-list.json
F -a $APP status --json > status-$APP.json
F -a $APP releases --json > releases-$APP.json
F -a $APP volumes list --json > volumes-$APP.json
F -a $APP secrets list --json > secrets-$APP.json
ID=$(python3 -c "import json; print(json.load(open('context-$APP.json'))['app']['machines'][0]['id'])")
F -a $APP machine status "$ID" > machine-status.json
# a real server's log: players' names, chat and addresses don't go in the repo
F -a $APP logs -n 40 --no-tail | mask_log > logs-$APP.txt
F -a $APP config show --json > config-$APP.json
# every app's backups and the backup events of the last 14 days, for the
# host's Backups tab; no test apps' events (their history stays in flk's log)
python3 -c "
import json
for a in json.load(open('context-all.json'))['apps']:
    if a.get('volumes'): print(a['name'])
" | while read -r app; do F -a "$app" volumes backups --json > "backups-$app.json"; done
F volumes backups --all --json > backups-all.json # the same in one call (flk 0.19.0), for the host's tabs
F events --all --json --since 14d | grep '"type":"backup\.' | grep -v '"app":"flkt-' > events-backups.txt
# the other host (flk peers; flk 0.24.0): every host's context in one
# call, and what the tabs of one of its apps read there with -H. No log
# of it: a real server's log, and mask_log knows Minecraft's lines only
# (the fake serves logs-boot.txt for any peer's log). Its events without
# a detail's free text of who is on.
PEER=nexus
PAPP=spaceengineers-flk
# a Steam account's ID (17 digits, 7656119...) names a person: zeroed
mask_ids() { sed -E 's/7656119[0-9]{10}/76561190000000000/g'; }
F context --all --peers --json | mask_ids > context-all-peers.json
F -H $PEER -a $PAPP releases --json | mask_ids > releases-$PAPP.json
F -H $PEER -a $PAPP volumes list --json > volumes-$PAPP.json
F -H $PEER -a $PAPP secrets list --json > secrets-$PAPP.json
F -H $PEER -a $PAPP config show --json | mask_ids > config-$PAPP.json
F -H $PEER -a $PAPP volumes backups --json > backups-$PAPP.json
# the peer's own host tabs: the same reads as this host's, there
F -H $PEER doctor --json > peer-doctor.json
F -H $PEER disk --json > peer-disk.json
F -H $PEER images --json > peer-images.json
F -H $PEER machine stats --all --json > peer-machine-stats.json
F -H $PEER volumes backups --all --json > peer-backups-all.json
F -H $PEER ports list --json > peer-ports-list.json
F -H $PEER config show --host > peer-config-host.json
F -H $PEER events --all --json --since 7d | grep -v '"app":"flkt-' | tail -n 200 > events-peer.txt
F config show --host > config-host.json
F machine stats --all --json > machine-stats.json
F disk --json > disk.json
F images --json > images.json
F images prune --dry-run > images-prune-dry-run.txt # a dry run: it only reads
# stops nothing: runs each running app's own [flk] before_host_stop, which
# only answers (flk 0.17.0); exit 2 when an app objects
F stop-all --check --json > stop-check.json || [ $? -eq 2 ]

# each app's own actions (.lazyflk.toml next to its flk.toml), when it has them
python3 -c "
import json
for a in json.load(open('context-all.json'))['apps']:
    if a.get('config_path'): print(a['name'], a['config_path'])
" | while read -r app cfg; do
  f="$(dirname "$cfg")/.lazyflk.toml"
  if [ -f "$f" ]; then cp "$f" "lazyflk-$app.toml"; else rm -f "lazyflk-$app.toml"; fi
done

# df over flk's mount_dirs (they start with the state dir), then where the
# backups and their copies go when those are local dirs (the Disk tab's order)
df -k --output=target,size,used,avail,pcent $(python3 -c "
import json
dirs = json.load(open('context-all.json'))['mount_dirs']
s = json.load(open('config-host.json'))['settings']
for k in ('backup_dir', 'backup_copy_to'):
    d = s.get(k) or ''
    if d.startswith('/') and d not in dirs: dirs.append(d)
print(' '.join(dirs))") > df.txt

# host tools, for the providers
podman ps -a --external --format json > podman-ps.json
podman images --format json > podman-images.json
lsblk -e7 -b --json -o NAME,PATH,TYPE,SIZE,FSTYPE,FSSIZE,FSAVAIL,MOUNTPOINTS,MODEL > lsblk.json
systemctl show --timestamp=utc \
  -p Id,Description,LoadState,ActiveState,SubState,UnitFileState,ActiveEnterTimestamp,StateChangeTimestamp,MainPID,Result,NRestarts \
  flk-net.service flk-machines.service ssh.service snap.mosquitto.mosquitto.service chrony.service > systemctl-show.txt
# the socket unit of each pinned service that's stopped (ssh while nobody is connecting)
systemctl show -p Id,LoadState,ActiveState ssh.socket > systemctl-show-sockets.txt
id -Gn > id-groups.txt
buildah --version > buildah-version.txt
journalctl -u chrony.service -n 40 --no-pager -o short-iso > journal-chrony.txt

# flk's version: the commit of the flk checkout on PATH
src="$(dirname "$(readlink -f "$(command -v flk)")")/.."
echo "captured at flk $(git -C "$src" log -1 --format=%h 2>/dev/null || echo '?'); update fixtures/README.md"
