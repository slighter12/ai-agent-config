#!/bin/sh
# run-trail.sh: the review base and run files of one implement run.
#
# The run directory lives in ${TMPDIR:-/tmp}/run-trail/<repo-key>/<slug>/, outside the
# project and every worktree. Output is key=value lines on stdout.
# Exit codes: 0 ok; 2 rejected call (stderr says why); 3 needs the user (the
# first stdout line is needs_user=<reason>); 1 unexpected git or system failure.
#
# The script reads git state and writes only its own run directory: it never
# commits, merges, rebases, or deletes anything.

set -euf
umask 077

PROG=run-trail
NL='
'

usage() {
	cat >&2 <<'EOF'
usage: run-trail.sh [--dir DIR] <command> [options]

--dir DIR names the trail directory in place of --slug, before or after the command.

  init      --slug S --mode A|B|fallback [--integration BRANCH] [--parent BRANCH|none] [--fresh]
  status    --slug S
  base      --slug S [--target REF | --wip [--committed REV]]
  scope     --allow PATTERN... (--staged | --since REV)
  worktrees
EOF
	exit 2
}

die() {
	printf '%s: error: %s\n' "$PROG" "$*" >&2
	exit 2
}

fail() {
	printf '%s: error: %s\n' "$PROG" "$*" >&2
	exit 1
}

# needs_user REASON [detail...] prints the reason first, then one detail per
# line, and exits 3.
needs_user() {
	printf 'needs_user=%s\n' "$1"
	shift
	for detail in "$@"; do
		[ -z "$detail" ] || printf '%s\n' "$detail"
	done
	exit 3
}

g() {
	git -c core.quotePath=false --no-pager "$@"
}

# full_commit REV prints the full commit ID of one revision. Assign its output
# on a line of its own, so a rejected revision stops the script.
full_commit() {
	case $1 in
	'') die "empty revision" ;;
	-*) die "a revision never starts with '-': $1" ;;
	*..*) die "evidence is one commit, never a revision range: $1" ;;
	esac
	g rev-parse --verify --quiet "$1^{commit}" || die "not a commit: $1"
}

has_commit() {
	g rev-parse --verify --quiet "$1^{commit}" >/dev/null 2>&1
}

valid_id() {
	case $1 in
	'' | . | .. | -* | *[!A-Za-z0-9._-]*) return 1 ;;
	esac
}

require_repo() {
	g rev-parse --git-dir >/dev/null 2>&1 || die "not inside a git repository"
}

repo_key() {
	common=$(g rev-parse --git-common-dir) || fail "cannot read the git common directory"
	common_abs=$(cd "$common" && pwd -P) || fail "cannot resolve $common"
	printf '%s' "$common_abs" | cksum | awk '{print $1}'
}

# resolve_trail sets KEY, TRAIL, and STATE from --dir or from the slug;
# "create" makes the slug's directory.
resolve_trail() {
	KEY=$(repo_key)
	if [ -n "$DIR" ]; then
		[ -d "$DIR" ] || die "--dir is not a directory: $DIR"
		TRAIL=${DIR%/}
	else
		valid_id "$SLUG" || die "--slug takes letters, digits, '.', '_', and '-': '$SLUG'"
		root=${TMPDIR:-/tmp}
		TRAIL=${root%/}/run-trail/$KEY/$SLUG
		[ "$1" != create ] || mkdir -p "$TRAIL" || fail "cannot create $TRAIL"
	fi
	STATE=$TRAIL/state
}

state_get() {
	sed -n "s/^$1=//p" "$STATE" | head -n 1
}

require_trail() {
	resolve_trail open
	[ -f "$STATE" ] || die "no run trail at $TRAIL; run init first, or pass the trail directory with --dir"
	[ "$(state_get repo_key)" = "$KEY" ] || die "the trail at $TRAIL belongs to another repository"
	MODE=$(state_get mode)
	CAPTURE=$(state_get capture)
	PARENT=$(state_get parent)
	INTEGRATION=$(state_get integration)
}

# review_base prints BASE_SHA: the merge-base of the parent side and the run's
# tip when that is one commit descending from the capture, else the capture.
# The parent side is the parent branch in Mode B and its upstream in Mode A;
# a Sequential Fallback run lands on the parent, so it keeps the capture.
review_base() {
	parent_side=
	tip=HEAD
	if [ "$PARENT" != none ]; then
		case $MODE in
		B) parent_side=$PARENT tip=refs/heads/$INTEGRATION ;;
		A) parent_side=$PARENT@{upstream} ;;
		esac
	fi
	if [ -n "$parent_side" ] && has_commit "$parent_side" && has_commit "$tip"; then
		bases=$(g merge-base --all "$parent_side" "$tip" || true)
		if [ "$(printf '%s\n' "$bases" | grep -c . || true)" = 1 ] && g merge-base --is-ancestor "$CAPTURE" "$bases"; then
			printf '%s' "$bases"
			return 0
		fi
	fi
	printf '%s' "$CAPTURE"
}

print_state() {
	printf 'dir=%s\n' "$TRAIL"
	printf 'mode=%s\n' "$MODE"
	printf 'parent=%s\n' "$PARENT"
	[ -z "$INTEGRATION" ] || printf 'integration=%s\n' "$INTEGRATION"
	printf 'capture=%s\n' "$CAPTURE"
	printf 'base=%s\n' "$(review_base)"
}

cmd_init() {
	SLUG= MODE= PARENT= INTEGRATION= FRESH=
	while [ $# -gt 0 ]; do
		case $1 in
		--fresh) FRESH=1 && shift && continue ;;
		esac
		[ $# -ge 2 ] || die "$1 needs a value"
		case $1 in
		--slug) SLUG=$2 ;;
		--dir) DIR=$2 ;;
		--mode) MODE=$2 ;;
		--parent) PARENT=$2 ;;
		--integration) INTEGRATION=$2 ;;
		*) die "unknown init option: $1" ;;
		esac
		shift 2
	done
	[ -z "$FRESH" ] || [ -z "$DIR" ] || die "--fresh names a trail by --slug, never by --dir"
	case $MODE in
	A | B | fallback) ;;
	*) die "--mode takes A, B, or fallback" ;;
	esac
	if [ "$MODE" = B ]; then
		[ -n "$INTEGRATION" ] || die "--mode B needs --integration <branch>"
		g check-ref-format --branch "$INTEGRATION" >/dev/null 2>&1 || die "not a branch name: $INTEGRATION"
	fi
	head=$(full_commit HEAD)
	if [ -z "$PARENT" ]; then
		PARENT=$(g branch --show-current 2>/dev/null || true)
		if [ -z "$PARENT" ]; then
			[ "$MODE" != B ] || needs_user parent-unknown "hint=HEAD is detached: ask the user for the parent branch and pass --parent <branch>"
			PARENT=none
		fi
	fi
	if [ "$PARENT" != none ]; then
		parent_sha=$(full_commit "$PARENT")
		: "$parent_sha"
		[ "$PARENT" != "$INTEGRATION" ] ||
			needs_user parent-is-integration "hint=run init on the branch the integration branch starts from, before creating it"
	fi
	resolve_trail create
	if [ -f "$STATE" ]; then
		[ "$(state_get repo_key)" = "$KEY" ] || die "the trail at $TRAIL belongs to another repository"
		# Re-running init is a no-op only while HEAD has not moved since it ran.
		if [ -z "$FRESH" ] && [ "$(state_get mode)" = "$MODE" ] &&
			[ "$(state_get parent)" = "$PARENT" ] && [ "$(state_get integration)" = "$INTEGRATION" ] &&
			[ "$(state_get capture)" = "$head" ]; then
			CAPTURE=$head
			print_state
			printf 'exists=1\n'
			return 0
		fi
		[ -n "$FRESH" ] || needs_user trail-already-exists "dir=$TRAIL" \
			"hint=a run already used this slug: resume it with status and base, or ask the user before starting over with init --fresh"
		# --fresh keeps the old trail under an archive name; it never deletes it.
		archive=$TRAIL.archived-$(date -u +%Y%m%dT%H%M%SZ)
		[ ! -e "$archive" ] || die "archive $archive already exists; retry in a second"
		mv "$TRAIL" "$archive" || fail "cannot archive $TRAIL"
		mkdir "$TRAIL" || fail "cannot create $TRAIL"
		printf 'archived=%s\n' "$archive"
	fi
	CAPTURE=$head
	printf 'mode=%s\ncapture=%s\nparent=%s\nintegration=%s\nrepo_key=%s\nrepo=%s\n' \
		"$MODE" "$CAPTURE" "$PARENT" "$INTEGRATION" "$KEY" "$(g rev-parse --show-toplevel)" >"$STATE"
	print_state
}

cmd_status() {
	SLUG=
	while [ $# -gt 0 ]; do
		[ $# -ge 2 ] || die "$1 needs a value"
		case $1 in
		--slug) SLUG=$2 ;;
		--dir) DIR=$2 ;;
		*) die "unknown status option: $1" ;;
		esac
		shift 2
	done
	require_trail
	print_state
}

cmd_base() {
	SLUG= TARGET= WIP= COMMITTED=
	while [ $# -gt 0 ]; do
		case $1 in
		--wip) WIP=1 && shift && continue ;;
		esac
		[ $# -ge 2 ] || die "$1 needs a value"
		case $1 in
		--slug) SLUG=$2 ;;
		--dir) DIR=$2 ;;
		--target) TARGET=$2 ;;
		--committed) COMMITTED=$2 ;;
		*) die "unknown base option: $1" ;;
		esac
		shift 2
	done
	[ -z "$WIP" ] || [ -z "$TARGET" ] || die "--wip and --target exclude each other"
	[ -z "$COMMITTED" ] || [ -n "$WIP" ] || die "--committed applies only with --wip"
	require_trail
	base=$(review_base)
	if [ -n "$WIP" ]; then
		line="code-review: $base -> WIP"
		if [ -n "$COMMITTED" ]; then
			committed_sha=$(full_commit "$COMMITTED")
			line="$line $committed_sha"
		fi
	else
		if [ -z "$TARGET" ]; then
			if [ "$MODE" = B ]; then
				TARGET=$INTEGRATION
			else
				TARGET=$(g branch --show-current 2>/dev/null || true)
				TARGET=${TARGET:-HEAD}
			fi
		fi
		target_sha=$(full_commit "$TARGET")
		line="code-review: $base -> $TARGET $target_sha"
	fi
	printf 'base=%s\n' "$base"
	printf 'review_line=%s\n' "$line"
}

cmd_scope() {
	ALLOW= SOURCE= SINCE=
	while [ $# -gt 0 ]; do
		case $1 in
		--staged) SOURCE=staged && shift && continue ;;
		esac
		[ $# -ge 2 ] || die "$1 needs a value"
		case $1 in
		--dir) DIR=$2 ;;
		--allow) ALLOW="${ALLOW:+$ALLOW$NL}$2" ;;
		--since) SOURCE=since SINCE=$2 ;;
		*) die "unknown scope option: $1" ;;
		esac
		shift 2
	done
	[ -n "$ALLOW" ] || die "scope needs at least one --allow <write-scope-entry>"
	require_repo
	case $SOURCE in
	staged) files=$(g diff --cached --no-renames --name-only) ;;
	since)
		since_sha=$(full_commit "$SINCE")
		files=$(g diff --no-renames --name-only "$since_sha...HEAD")
		;;
	*) die "scope needs --staged or --since <rev>" ;;
	esac
	# One '*' or '?' stays inside a path segment; '**' and a trailing '/' cross
	# directories.
	result=$(printf '%s\n' "$files" | RUN_TRAIL_ALLOW=$ALLOW awk '
		function glob_re(p,    re, i, c, n) {
			if (substr(p, length(p), 1) == "/") p = p "**"
			n = length(p)
			re = "^"
			for (i = 1; i <= n; i++) {
				c = substr(p, i, 1)
				if (c == "*" && substr(p, i + 1, 1) == "*") {
					i++
					if (substr(p, i + 1, 1) == "/") { i++; re = re "(.*/)?" } else re = re ".*"
				} else if (c == "*") re = re "[^/]*"
				else if (c == "?") re = re "[^/]"
				else if (index(".[]()+{}^$|\\", c)) re = re "\\" c
				else re = re c
			}
			return re "$"
		}
		BEGIN { n = split(ENVIRON["RUN_TRAIL_ALLOW"], pat, "\n"); for (i = 1; i <= n; i++) re[i] = glob_re(pat[i]) }
		$0 != "" {
			checked++
			for (i = 1; i <= n; i++) if ($0 ~ re[i]) next
			print "out_of_scope=" $0
		}
		END { print "checked=" checked + 0 }')
	outside=$(printf '%s\n' "$result" | grep '^out_of_scope=' || true)
	if [ -n "$outside" ]; then
		IFS=$NL
		# shellcheck disable=SC2086
		needs_user out-of-scope $result
	fi
	printf '%s\n' "$result"
}

cmd_worktrees() {
	while [ $# -gt 0 ]; do
		[ "$1" = --dir ] && [ $# -ge 2 ] || die "worktrees takes only --dir"
		DIR=$2
		shift 2
	done
	require_repo
	count=0
	first=1
	path=
	branch=
	report() {
		[ -n "$path" ] || return 0
		if [ -n "$first" ]; then
			first=
			return 0
		fi
		count=$((count + 1))
		printf 'leftover=%s branch=%s\n' "$path" "${branch:-detached}"
		if [ -d "$path" ] && [ -n "$(git -C "$path" status --porcelain 2>/dev/null)" ]; then
			printf 'dirty=%s\n' "$path"
		fi
	}
	porcelain=$(g worktree list --porcelain)
	old_ifs=$IFS
	IFS=$NL
	for line in $porcelain; do
		case $line in
		'worktree '*)
			report
			path=${line#worktree } branch=
			;;
		'branch refs/heads/'*) branch=${line#branch refs/heads/} ;;
		esac
	done
	IFS=$old_ifs
	report
	printf 'leftover_count=%d\n' "$count"
}

DIR=
while [ $# -gt 0 ]; do
	case $1 in
	--dir)
		[ $# -ge 2 ] || die "--dir needs a value"
		DIR=$2
		shift 2
		;;
	*) break ;;
	esac
done
[ $# -gt 0 ] || usage
command=$1
shift
case $command in
init | status | base) require_repo ;;
esac
case $command in
init) cmd_init "$@" ;;
status) cmd_status "$@" ;;
base) cmd_base "$@" ;;
scope) cmd_scope "$@" ;;
worktrees) cmd_worktrees "$@" ;;
-h | --help | help) usage ;;
*) die "unknown command: $command" ;;
esac
