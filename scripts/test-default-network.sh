#!/bin/sh
set -eu
project=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
SMA_CTL_SOURCE_ONLY=1 . "$project/scripts/sma-ctl.sh"
SMA_ROOT=$(mktemp -d);trap 'rm -rf "$SMA_ROOT"' EXIT
mkdir -p "$SMA_ROOT/config"
listen=0.0.0.0:9108
ufw(){ return 1; }
ip(){ printf '10.20.0.0/24 dev eth0 proto kernel scope link\n'; }
mkdir -p "$SMA_ROOT/bin"
export SMA_ROOT
cat > "$SMA_ROOT/bin/firewall-cmd" <<'MOCK'
#!/bin/sh
 case "$*" in
  --state) exit 0 ;;
  *--query-rich-rule*) case "$*" in *192.168.33.124*) exit 0 ;; *) exit 1 ;; esac ;;
  *) printf '%s\n' "$*" >> "$SMA_ROOT/events" ;;
 esac
MOCK
chmod +x "$SMA_ROOT/bin/firewall-cmd"
PATH="$SMA_ROOT/bin:$PATH"
prepare_network
[ "$(wc -l < "$SMA_ROOT/config/network-rules" | tr -d ' ')" -eq 1 ]
grep -Fq 'firewalld|9108|10.20.0.0/24' "$SMA_ROOT/config/network-rules"
remove_network
[ ! -f "$SMA_ROOT/config/network-rules" ]
! grep -q '192.168.33.124' "$SMA_ROOT/events"
grep -q -- '--remove-rich-rule=' "$SMA_ROOT/events"
listen=127.0.0.1:9108
prepare_network
[ ! -f "$SMA_ROOT/config/network-rules" ]
echo 'PASS: fresh LAN rules are scoped; existing rules retained; uninstall removes only owned rules; loopback untouched.'
