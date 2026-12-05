#!/usr/bin/env bash
# sandbox-firewall.sh — caves' sandboxes reach the internet, not this machine,
# the tailnet or private networks. provision.sh (step sandboxnet) installs it
# as /usr/local/sbin/devbox-sandbox-firewall, and devbox-sandbox-firewall.service
# runs it at boot, before Docker starts any container.
#
#   devbox-sandbox-firewall          load the rules (as root)
#   devbox-sandbox-firewall --print  print them; change nothing
#
# caves runs every sandbox on its Docker network caves-sandbox, the bridge
# caves0. Of what comes in on caves0, the rules let through replies to
# connections made from outside (Caddy reaching an agent's dev server), DNS
# to the resolvers this machine uses, and caves' gateway on caves0's own
# address, ports 7422-7499. They drop anything else sent to this
# machine, at any of its addresses, and anything routed to the tailnet,
# private networks, link-local addresses (the instance metadata among them),
# multicast and reserved ranges. The rest of the internet stays open.
#
# The rules are an nftables table of their own rather than DOCKER-USER: a drop
# in any table is final, while an accept ends only the chain it is in, and the
# packet still passes the other tables' chains on the same hook.
# Tailscale's ts-forward accepts everything leaving on tailscale0, and comes
# before DOCKER-USER in FORWARD whenever tailscaled started after Docker, so a
# drop in DOCKER-USER would never see a sandbox's packets to the tailnet.
# Neither Docker nor Tailscale touches this table, so it lasts until the next
# boot, through their restarts. Loading it again replaces it whole, in one
# transaction, and touches nothing else. Table inet covers IPv6 too.
set -euo pipefail

table=devbox-sandbox
bridge=caves0
# caves' gateway ports (caves-server's gateway::BRIDGE_PORTS).
gateway_ports=7422-7499
resolv=/run/systemd/resolve/resolv.conf

# The resolvers systemd-resolved uses, which Docker also gives containers, and
# the VPC resolver's other address, as "ip <list>" and "ip6 <list>" lines.
resolvers() {
  local v4=(169.254.169.253) v6=() ns found=0
  while read -r ns; do
    found=1
    ns=${ns%%%*} # an IPv6 address may name its interface: fe80::1%eth0
    if [[ $ns == *:* ]]; then v6+=("$ns"); else v4+=("$ns"); fi
  done < <(awk '$1 == "nameserver" { print $2 }' "$resolv" 2>/dev/null)
  if ((!found)); then
    printf 'devbox-sandbox-firewall: no nameserver in %s; sandboxes may not resolve names\n' "$resolv" >&2
  fi
  printf -v ns '%s, ' "${v4[@]}"
  printf 'ip %s\n' "${ns%, }"
  if ((${#v6[@]})); then
    printf -v ns '%s, ' "${v6[@]}"
    printf 'ip6 %s\n' "${ns%, }"
  fi
}

rules() {
  local family list dns=""
  while read -r family list; do
    dns+=$'\t\t'"meta l4proto { tcp, udp } th dport 53 $family daddr { $list } accept"$'\n'
  done < <(resolvers)
  cat <<EOF
table inet $table
delete table inet $table
table inet $table {
	# Before Docker's and Tailscale's chains (priority filter), though the
	# order does not matter: a drop here is final, and an accept here leaves
	# their chains still to pass.
	chain input {
		type filter hook input priority filter - 10; policy accept;
		iifname "$bridge" jump sandbox_to_host
	}
	chain forward {
		type filter hook forward priority filter - 10; policy accept;
		iifname "$bridge" jump sandbox_out
	}
	chain sandbox_to_host {
		ct state established,related accept
		# caves' gateway (caves serve --gateway): where agents of other
		# programs reach the server, on caves0's own address only, at the
		# ports caves takes for it.
		fib daddr . iif type local tcp dport $gateway_ports accept
		drop
	}
	chain sandbox_out {
		ct state established,related accept
		# The tailnet, its resolver 100.100.100.100 too, even when this
		# machine resolves through it.
		ip daddr 100.64.0.0/10 drop
		ip6 daddr fd7a:115c:a1e0::/48 drop
${dns}		ip daddr { 0.0.0.0/8, 10.0.0.0/8, 127.0.0.0/8, 169.254.0.0/16, 172.16.0.0/12, 192.168.0.0/16, 224.0.0.0/4, 240.0.0.0/4 } drop
		ip6 daddr { ::/127, fc00::/7, fe80::/10, ff00::/8 } drop
	}
}
EOF
}

case ${1:-} in
  --print) rules ;;
  "") rules | nft -f - ;;
  *) printf 'usage: devbox-sandbox-firewall [--print]\n' >&2; exit 2 ;;
esac
