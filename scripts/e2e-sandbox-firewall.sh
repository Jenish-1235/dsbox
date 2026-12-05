#!/usr/bin/env bash
# e2e-sandbox-firewall.sh — the sandbox firewall's rules at work, on a devbox,
# without root and without touching the machine's own firewall.
#
#   scripts/e2e-sandbox-firewall.sh
#
# Two throwaway ubuntu:24.04 containers stand in for the machine and a sandbox.
# The "machine" has NET_ADMIN in its own network namespace only, an interface
# renamed caves0 on a throwaway network, and the rules from
# provision/sandbox-firewall.sh --print; the "sandbox" sends everything
# through it. The probes run once without the rules, to show what they block,
# then with them, loaded twice. Prints ok or FAIL per expectation, and exits 1
# on any FAIL.
set -euo pipefail
cd "$(dirname "$0")/.."

net=dsbox-e2e-fw-$$
host=dsbox-e2e-fw-host-$$
box=dsbox-e2e-fw-box-$$
fails=0

cleanup() {
  docker rm -f "$host" "$box" >/dev/null 2>&1 || true
  docker network rm "$net" >/dev/null 2>&1 || true
}
trap cleanup EXIT

ip_on() { docker inspect -f "{{(index .NetworkSettings.Networks \"$2\").IPAddress}}" "$1"; }
in_host() { docker exec "$host" bash -c "$1"; }
in_box() { docker exec "$box" bash -c "$1"; }
reach() { in_box "timeout 3 bash -c 'exec 3<>/dev/tcp/$1/$2'" 2>/dev/null; }
expect() {
  local want=$1 what=$2 got=no
  shift 2
  if "$@"; then got=yes; fi
  if [[ $got == "$want" ]]; then
    printf 'ok    %s\n' "$what"
  else
    printf 'FAIL  %s\n' "$what"
    fails=$((fails + 1))
  fi
}

echo "Starting the containers (installs nftables, iproute2, curl, netcat)"
docker network create "$net" >/dev/null
docker create --name "$host" --cap-add NET_ADMIN --sysctl net.ipv4.ip_forward=1 \
  ubuntu:24.04 sleep infinity >/dev/null
docker network connect "$net" "$host"
docker start "$host" >/dev/null
docker run -d --name "$box" --cap-add NET_ADMIN --network "$net" ubuntu:24.04 sleep infinity >/dev/null
pkgs='apt-get update -qq && apt-get install -y -qq iproute2 netcat-openbsd curl'
in_host "$pkgs nftables" >/dev/null 2>&1
in_box "$pkgs" >/dev/null 2>&1

# The machine: its interface on the throwaway network becomes caves0, it has
# another address (192.0.2.1, as the real one has its tailnet and VPC ones),
# it masquerades what it forwards, and it listens on 8080 at every address.
# Its iptables chains accept everything, as Tailscale's ts-forward accepts all
# that leaves on tailscale0: the rules must hold anyway.
gw=$(ip_on "$host" "$net")
in_host "dev=\$(ip -o -4 addr | awk '\$4 ~ \"^$gw/\" { print \$2 }')
  ip link set \"\$dev\" down && ip link set \"\$dev\" name caves0 && ip link set caves0 up
  ip addr add 192.0.2.1/32 dev lo
  nft add table ip nat
  nft add chain ip nat out '{ type nat hook postrouting priority srcnat; }'
  nft add rule ip nat out oifname != caves0 masquerade
  nft add table ip filter
  nft add chain ip filter INPUT '{ type filter hook input priority filter; }'
  nft add chain ip filter FORWARD '{ type filter hook forward priority filter; }'
  nft add rule ip filter INPUT accept
  nft add rule ip filter FORWARD accept"
docker exec -d "$host" nc -lk -p 8080
# caves' gateway, on the machine: it listens at every address too.
docker exec -d "$host" nc -lk -p 7422
# The sandbox: everything through the machine, and a dev server on 9090.
in_box "ip route replace default via $gw"
docker exec -d "$box" nc -lk -p 9090
boxip=$(ip_on "$box" "$net")

resolver=$(awk '$1 == "nameserver" { print $2; exit }' /run/systemd/resolve/resolv.conf)
tailnet=$(tailscale ip -4 2>/dev/null | head -n 1) || tailnet=""
blocked=("$gw 8080" "192.0.2.1 8080" "172.17.0.1 22" "100.100.100.100 53" "169.254.169.254 80")
if [[ -n $tailnet ]]; then blocked+=("$tailnet 22"); fi

printf '\nWithout the rules, the sandbox reaches:'
for t in "${blocked[@]}"; do
  # shellcheck disable=SC2086 # "address port"
  if reach $t; then printf ' %s' "${t/ /:}"; fi
done
echo

provision/sandbox-firewall.sh --print | docker exec -i "$host" nft -f -
provision/sandbox-firewall.sh --print | docker exec -i "$host" nft -f -
echo "With the rules, loaded twice:"
expect yes "the rules are one table, after loading twice" \
  test "$(in_host 'nft list tables' | grep -c 'inet devbox-sandbox')" = 1
for t in "${blocked[@]}"; do
  # shellcheck disable=SC2086
  expect no "blocked: ${t/ /:}" reach $t
done
expect yes "caves' gateway at caves0's address ($gw:7422)" reach "$gw" 7422
expect no "blocked: caves' gateway port at another address (192.0.2.1:7422)" reach 192.0.2.1 7422
expect yes "DNS to the resolver $resolver:53 (tcp)" reach "$resolver" 53
expect yes "resolves github.com" in_box 'getent hosts github.com >/dev/null'
expect yes "reaches https://github.com" in_box 'curl -sf -m 10 -o /dev/null https://github.com'
expect yes "the machine reaches the sandbox's dev server ($boxip:9090)" \
  in_host "timeout 3 bash -c 'exec 3<>/dev/tcp/$boxip/9090'"

if ((fails)); then
  printf '\n%d expectation(s) failed\n' "$fails"
  exit 1
fi
printf '\nAll as expected\n'
