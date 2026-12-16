# gen.zsh: the corpus, v03 and away query sets, built from the swept repo's own rows, so none is typed against one repo.
# - Sourced by sets.zsh and resolve_dump.zsh after hop.zsh, once they hold all (the rows), names and nameenv.
# - HOP_PARITY_QUERIES, HOP_PARITY_V03 and HOP_PARITY_AWAY each name a file, one query per line, that replaces a built set.
# - In an away file, @REPO@ is the swept repo written with ~, as e2e.sh types it from $HOME.

# parity_sets <root> -> corpus, v03 and away, which the caller declares.
# - corpus: every name, its first three letters, the name and a lone -, and every name plus env.
# - v03, for what hop 0.3.0 changed: kind words alone and with a name of that kind, file paths, rels typed as paths
#   in another case, under the repo's name, and with a missing last segment, and the five longest last segments, whose names clip.
# - away, typed from ~: the same rels through the repo's name and its parent, ~ paths, and the names alone.
parity_sets() {
	emulate -L zsh
	setopt local_options extended_glob
	local root=${1:A} r k rel n
	local -a f w rels tails
	local -A first tops
	for r in "${(@)all//$'\e'\[[0-9;]#m/}"; do
		f=("${(@ps:\t:)r}")
		w=(${=f[1]})
		[[ -n ${first[${w[2]}]:-} ]] || first[${w[2]}]=${w[1]}
		rel=${f[4]%/}
		tails+=("${rel:t:r}")
		# One rel per top-level dir, so the three are spread over the repo rather than siblings.
		[[ $rel == */*/* && -z ${tops[${rel%%/*}]:-} ]] && (( $#rels < 3 )) && { rels+=("$rel"); tops[${rel%%/*}]=1 }
	done

	if [[ -n ${HOP_PARITY_QUERIES:-} ]]; then
		corpus=("${(@f)$(<"$HOP_PARITY_QUERIES")}")
	else
		corpus=("${nameenv[@]}")
		for n in "${names[@]}"; do
			corpus+=("${n[1,3]}" "$n" "$n -")
		done
		corpus=("${(@ou)corpus}")
	fi
	corpus=(${corpus:#})

	if [[ -n ${HOP_PARITY_V03:-} ]]; then
		v03=("${(@f)$(<"$HOP_PARITY_V03")}")
	else
		v03=(file 'file README.md' 'File README.md' 'file zzqx')
		for k in "${_HOP_ALL_KINDS[@]}"; do
			v03+=("$k")
			[[ -n ${first[$k]:-} ]] && v03+=("$k ${first[$k]}")
		done
		for rel in "${rels[@]}"; do
			v03+=("$rel" "${(C)rel}" "${root:t}/$rel" "${rel:h}/nope" "${rel%%/*}/nope" "file $rel")
		done
		v03+=("${(@f)$(print -rl -- "${(@u)tails}" | awk '{ print length($0) "\t" $0 }' | sort -k1,1nr -k2 | head -5 | cut -f2-)}")
		v03+=("${nameenv[@][1,2]}")
	fi
	v03=(${v03:#})
	v03=("${(@u)v03}")

	local tilde=${root/#$HOME/\~} name=${root:t} parent=${root:h:t}
	if [[ -n ${HOP_PARITY_AWAY:-} ]]; then
		away=("${(@f)$(<"$HOP_PARITY_AWAY")}")
		away=("${(@)away//@REPO@/$tilde}")
	else
		away=(README.md "$name" "$parent" "$parent/$name" "file $parent/$name/README.md" "file $tilde/README.md")
		for rel in "${rels[@]}"; do
			away+=("$rel" "$name/$rel" "${(C)name}/${(C)rel}" "${rel%%/*}/nope" "$name/${rel%%/*}/nope")
		done
		away+=("${nameenv[@][1,2]}")
	fi
	away=(${away:#})
	away=("${(@u)away}")
}
