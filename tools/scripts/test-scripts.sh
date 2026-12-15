#!/usr/bin/env bash
# Runs a package's test scripts against the API, each in its own process, in parallel:
#
#   tools/scripts/test-scripts.sh [-update] PKG_DIR [SCRIPT...]
#   tools/scripts/test-scripts.sh -update internal/plugin/service/grafana basic vpc
#
# Without scripts, runs every testdata/*.md. -update records the outputs (SCRIPT_UPDATE=1),
# otherwise they're compared. Each process runs the package's test function, so a service it
# creates for all the scripts is created once per script: use "task test-acc" for one process.
# Reads AIVEN_TOKEN and AIVEN_PROJECT_NAME from the environment. Logs go to a new directory
# under $TMPDIR, printed at the start. Ctrl-C stops the tests without destroying what they
# created.
set -uo pipefail

usage() {
	sed -n '2,12s/^# \{0,1\}//p' "$0" >&2
	exit 2
}

update=0
case "${1:-}" in
-h | --help | "") usage ;;
-update)
	update=1
	shift
	;;
esac
[[ $# -ge 1 ]] || usage
arg="$1"
shift

root=$(git rev-parse --show-toplevel) || exit 1
dir=$(cd "$arg" 2>/dev/null && pwd -P) || {
	echo "$arg isn't a directory" >&2
	exit 2
}
pkg="${dir#"$(cd "$root" && pwd -P)"/}"
if [[ "$pkg" == /* || ! -d "$root/$pkg/testdata" ]]; then
	echo "$arg: want a package directory with testdata in $root" >&2
	exit 2
fi

for v in AIVEN_TOKEN AIVEN_PROJECT_NAME; do
	if [[ -z "${!v:-}" ]]; then
		echo "$v is not set" >&2
		exit 2
	fi
done
cd "$root" || exit 1

# The test function that calls script.RunDir.
funcs=$(awk '
	/^func [A-Za-z0-9_]+\(/ { f = $2; sub(/\(.*/, "", f) }
	/^[ \t]*\/\// { next }
	/script\.RunDir\(/ && f ~ /^Test/ { print f }
' "$pkg"/*_test.go | sort -u)
if [[ $(wc -w <<<"$funcs") -ne 1 ]]; then
	echo "want one test function that calls script.RunDir in $pkg, got: ${funcs:-none}" >&2
	exit 2
fi

scripts=("$@")
if [[ ${#scripts[@]} -eq 0 ]]; then
	for f in "$pkg"/testdata/*.md; do
		scripts+=("$(basename "$f" .md)")
	done
fi
seen=" "
for s in "${scripts[@]}"; do
	if [[ ! -f "$pkg/testdata/$s.md" ]]; then
		echo "$pkg/testdata/$s.md doesn't exist" >&2
		exit 2
	fi
	if [[ "$seen" == *" $s "* ]]; then
		echo "$s is given twice" >&2
		exit 2
	fi
	seen+="$s "
done

logs="${TMPDIR:-/tmp}"
logs="$(mktemp -d "${logs%/}/test-scripts.XXXXXX")" || exit 1
bin="$logs/test.bin"
go test -c -o "$bin" "./$pkg" || exit 1

if [[ $update == 1 ]]; then
	export SCRIPT_UPDATE=1
else
	unset SCRIPT_UPDATE
fi
export TF_ACC=1

# The background jobs ignore SIGINT, so Ctrl-C stops them with SIGTERM.
trap 'echo "stopped: the tests may have left resources behind" >&2; trap - TERM; kill -TERM 0' INT TERM

pids=()
for s in "${scripts[@]}"; do
	re="$(printf '%s' "$s" | sed 's/[][\\.*^$+?(){}|]/\\&/g')"
	{
		(cd "$pkg" && exec "$bin" -test.run "^${funcs}\$/^${re}\$" -test.v -test.count 1 -test.timeout 3h) >"$logs/$s.log" 2>&1
		echo $? >"$logs/$s.rc"
	} &
	pids+=($!)
	echo "started  $s, log: $logs/$s.log"
done

# Reports each script as it ends.
failed=0
finished=" "
left=${#scripts[@]}
start=$SECONDS
while [[ $left -gt 0 ]]; do
	sleep 5
	for i in "${!scripts[@]}"; do
		s="${scripts[$i]}"
		[[ "$finished" != *" $s "* ]] || continue
		if [[ ! -f "$logs/$s.rc" ]]; then
			kill -0 "${pids[$i]}" 2>/dev/null && continue
			# A job writes its exit code before it ends, unless it was killed.
			[[ -f "$logs/$s.rc" ]] || echo killed >"$logs/$s.rc"
		fi
		finished+="$s "
		left=$((left - 1))
		took="$(((SECONDS - start) / 60))m$(((SECONDS - start) % 60))s"
		if [[ $(<"$logs/$s.rc") != 0 ]]; then
			echo "FAILED   $s ($took), see $logs/$s.log"
			failed=1
		elif ! grep -qF -- "--- PASS: ${funcs}/${s} " "$logs/$s.log"; then
			echo "FAILED   $s ($took): it ran no test, see $logs/$s.log"
			failed=1
		else
			echo "ok       $s ($took)"
		fi
	done
done
wait
exit $failed
