#!/bin/sh

set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
VERIFY="${ROOT}/scripts/verify-ffmpeg.sh"

if [ ! -x "$VERIFY" ]; then
	echo "test-verify-ffmpeg: missing executable $VERIFY" >&2
	exit 1
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

cat > "${work}/media-fixture" <<'SH'
#!/bin/sh
set -eu
name=${0##*/}
mode=${VERIFY_FIXTURE_MODE:-ok}
version=${VERIFY_FIXTURE_VERSION:-7.0.2}

case "$name:$mode" in
ffmpeg*:ffmpeg-fails) exit 7 ;;
ffprobe*:ffprobe-fails) exit 8 ;;
esac

case "${1:-}" in
-version)
	case "$name:$mode" in
	ffmpeg*:wrong-ffmpeg-version) echo "ffmpeg version 5.0" ;;
	ffprobe*:wrong-ffprobe-version) echo "ffprobe version 5.0" ;;
	ffmpeg*:*)
		echo "ffmpeg version ${version}-static"
		if [ "$mode" = nonfree ]; then
			echo "configuration: --enable-gpl --enable-nonfree --enable-libass"
		else
			echo "configuration: --enable-gpl --enable-libass"
		fi
		;;
	ffprobe*:*) echo "ffprobe version ${version}-static" ;;
	esac
	;;
-hide_banner)
	case "${2:-}:$mode" in
	-filters:no-subtitles) echo " T.. scale V->V scale video" ;;
	-filters:*) echo " T.. subtitles V->V render subtitles" ;;
	-encoders:no-encoder) echo " V..... mpeg4 MPEG-4" ;;
	-encoders:*) echo " V..... libx264 H.264" ;;
	*) exit 9 ;;
	esac
	;;
*) exit 10 ;;
esac
SH
chmod 0755 "${work}/media-fixture"

make_dir() {
	dir=$1
	suffix=$2
	mkdir -p "$dir"
	cp "${work}/media-fixture" "${dir}/ffmpeg${suffix}"
	cp "${work}/media-fixture" "${dir}/ffprobe${suffix}"
	chmod 0755 "${dir}/ffmpeg${suffix}" "${dir}/ffprobe${suffix}"
}

posix="${work}/path with spaces/posix"
windows="${work}/windows"
make_dir "$posix" ""
make_dir "$windows" ".exe"

VERIFY_FIXTURE_MODE=ok VERIFY_FIXTURE_VERSION=7.0.2 "$VERIFY" "$posix" --target linux/amd64 >/dev/null
VERIFY_FIXTURE_MODE=ok VERIFY_FIXTURE_VERSION=9.0.2 "$VERIFY" "$posix" --target darwin/arm64 >/dev/null
VERIFY_FIXTURE_MODE=ok VERIFY_FIXTURE_VERSION=9.0.2 "$VERIFY" "$windows" --target windows/amd64 >/dev/null

expect_failure() {
	mode=$1
	want=$2
	dir=${3:-$posix}
	target=${4:-linux/amd64}
	if VERIFY_FIXTURE_MODE="$mode" "$VERIFY" "$dir" --target "$target" >"${work}/out" 2>&1; then
		echo "mode $mode unexpectedly passed" >&2
		exit 1
	fi
	if ! grep -F "$want" "${work}/out" >/dev/null; then
		echo "mode $mode did not report '$want':" >&2
		sed 's/^/  /' "${work}/out" >&2
		exit 1
	fi
}

expect_failure ffmpeg-fails "ffmpeg did not run"
expect_failure ffprobe-fails "ffprobe did not run"
expect_failure wrong-ffmpeg-version "unexpected ffmpeg version"
expect_failure wrong-ffprobe-version "unexpected ffprobe version"
expect_failure no-subtitles "subtitles filter is missing"
expect_failure no-encoder "supported H.264 encoder is missing"
expect_failure nonfree "non-redistributable --enable-nonfree"

rm "${windows}/ffmpeg.exe"
expect_failure ok "ffmpeg.exe is missing" "$windows" windows/amd64

echo "test-verify-ffmpeg: all checks passed"
