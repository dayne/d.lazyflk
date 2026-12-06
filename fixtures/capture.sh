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
F -a $APP logs -n 40 --no-tail > logs-$APP.txt
F -a $APP config show --json > config-$APP.json
F -a $APP volumes backups --json > backups-$APP.json
F config show --host > config-host.json
F machine stats --all --json > machine-stats.json
F disk --json > disk.json
F images --json > images.json

# each app's own actions (.lazyflk.toml next to its flk.toml), when it has them
python3 -c "
import json
for a in json.load(open('context-all.json'))['apps']:
    if a.get('config_path'): print(a['name'], a['config_path'])
" | while read -r app cfg; do
  f="$(dirname "$cfg")/.lazyflk.toml"
  if [ -f "$f" ]; then cp "$f" "lazyflk-$app.toml"; else rm -f "lazyflk-$app.toml"; fi
done

# df over flk's mount_dirs (they start with the state dir)
df -k --output=target,size,used,avail,pcent $(python3 -c "import json; print(' '.join(json.load(open('context-all.json'))['mount_dirs']))") > df.txt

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
