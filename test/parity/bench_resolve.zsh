#!/usr/bin/env zsh
# bench_resolve.zsh [RUNS]: median wall ms for the Go `hop [-p] <q>` against zsh hop's, headless, on the four probe queries.
# - With no terminal both end at the headless report, which is where the picker's first draw would start.
# - "hop cold" is a fresh zsh sourcing hop.zsh first; "hop warm" is hop alone in an already-sourced shell.
# - Each run cds nowhere: a jump under the Go hop writes a cmdfile in the temp dir, and hop's runs are subshells.
emulate -L zsh
zmodload zsh/datetime
local here=${0:A:h}
local repo=${here:h:h} hopdir=${HOP_PARITY_HOME:-} root=${HOP_PARITY_REPO:-}
if [[ -z $hopdir || -z $root ]]; then
	print -ru2 -- "usage: HOP_PARITY_HOME=<zsh hop dir> HOP_PARITY_REPO=<repo> [HOP_PARITY_ZSHCONFIG=<config.zsh>] [HOP_PARITY_CONFIG=<config.toml>] $0 [RUNS]"
	return 2
fi
local zshcfg=${HOP_PARITY_ZSHCONFIG:-${XDG_CONFIG_HOME:-$HOME/.config}/hop/config.zsh} gocfg=${HOP_PARITY_CONFIG:-}
local -i runs=${1:-15}
local tmp
tmp=$(mktemp -d) || return 1
local bin="$tmp/hop"
(cd "$repo" && go build -o "$bin" .) || return 1
[[ -n $gocfg ]] || { gocfg=$tmp/config.toml; "$bin" import "$zshcfg" >"$gocfg" || return 1 }
# The exports are zsh hop's; the Go binary runs through gohop, since HOP_CONFIG and HOP_HISTFILE name other files to it.
export HOP_HISTFILE=/dev/null XDG_CACHE_HOME="$tmp/cache" HOP_CONFIG="$zshcfg"
gohop() { HOP_CONFIG="$gocfg" HOP_HISTFILE="$tmp/hist" "$bin" "$@" }
unset HOP_DEFAULT_KINDS HOP_JUMP FZF_DEFAULT_OPTS FZF_DEFAULT_OPTS_FILE
builtin cd -q -- "$root" || return 1

median() {
	emulate -L zsh
	local -a s=("${(@on)argv}")
	print -r -- "${s[$(( ($#s + 1) / 2 ))]}"
}

time_cmd() {
	emulate -L zsh
	local -a ms
	local -F t0
	local -i i
	for (( i = 0; i < runs; i++ )); do
		rm -f "$tmp/cmd"
		t0=$EPOCHREALTIME
		HOP_CMDFILE="$tmp/cmd" "$@" >/dev/null 2>&1 </dev/null
		ms+=("$(( (EPOCHREALTIME - t0) * 1000 ))")
	done
	printf '%.1f' "$(median "${ms[@]}")"
}

local warm='source "$1/hop.zsh"; zmodload zsh/datetime; local -F t0; local -a ms; local -i i
for (( i = 0; i < $2; i++ )); do t0=$EPOCHREALTIME; (hop ${=3}) >/dev/null 2>&1 </dev/null; ms+=("$(( (EPOCHREALTIME - t0) * 1000 ))"); done
ms=("${(@on)ms}"); printf "%.1f" "${ms[$(( ($#ms + 1) / 2 ))]}"'

printf '%-26s %10s %10s %10s %s\n' query go zsh-cold zsh-warm verdict
local q x c w v
for q in '-p vpc' '-p vpc prod' '-p eks staging' '-p acct sec tooling prod' vpc 'eks security' securty-tooling-prod 'kps zzqx'; do
	x=$(time_cmd gohop ${=q})
	c=$(time_cmd zsh -f -c 'source "$1/hop.zsh"; hop ${=2}' zsh "$hopdir" "$q")
	w=$(zsh -f -c "$warm" zsh "$hopdir" "$runs" "$q")
	v=$(HOP_CMDFILE="$tmp/v" gohop ${=q} 2>&1 </dev/null | sed -n 's/^hop: \([0-9]* targets*\) matched.*/\1/p;s/^hop: nothing matched.*/none/p')
	[[ -e $tmp/v ]] && v=jump
	rm -f "$tmp/v"
	printf '%-26s %8sms %8sms %8sms %s\n' "$q" "$x" "$c" "$w" "${v:-?}"
done
rm -rf "$tmp"
