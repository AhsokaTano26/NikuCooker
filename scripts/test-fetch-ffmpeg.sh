#!/bin/sh

set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
FETCH="${ROOT}/scripts/fetch-ffmpeg.sh"

if [ ! -x "$FETCH" ]; then
	echo "test-fetch-ffmpeg: missing executable $FETCH" >&2
	exit 1
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

fixtures="${work}/fixtures"
fakebin="${work}/bin"
manifest="${work}/manifest"
mkdir -p "$fixtures" "$fakebin"

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d' ' -f1
	else
		shasum -a 256 "$1" | cut -d' ' -f1
	fi
}

make_asset() {
	name=$1
	content=$2
	printf '%s\n' "$content" | gzip -c > "${fixtures}/${name}"
}

make_asset ffmpeg-linux-x64.gz ffmpeg-linux-x64
make_asset ffprobe-linux-x64.gz ffprobe-linux-x64
make_asset linux-x64.LICENSE.gz license-linux-x64
make_asset linux-x64.README.gz readme-linux-x64

make_asset ffmpeg-linux-arm64.gz ffmpeg-linux-arm64
make_asset ffprobe-linux-arm64.gz ffprobe-linux-arm64
make_asset linux-arm64.LICENSE.gz license-linux-arm64
make_asset linux-arm64.README.gz readme-linux-arm64

make_asset ffmpeg-darwin-x64.gz ffmpeg-darwin-x64
make_asset ffprobe-darwin-x64.gz ffprobe-darwin-x64
make_asset darwin-x64.LICENSE.gz license-darwin-x64
make_asset darwin-x64.README.gz readme-darwin-x64

make_asset ffmpeg-darwin-arm64.gz ffmpeg-darwin-arm64
make_asset ffprobe-darwin-arm64.gz ffprobe-darwin-arm64
make_asset darwin-arm64.LICENSE.gz license-darwin-arm64
make_asset darwin-arm64.README.gz readme-darwin-arm64

make_asset ffmpeg-win32-x64.gz ffmpeg-win32-x64
make_asset ffprobe-win32-x64.gz ffprobe-win32-x64
make_asset win32-x64.LICENSE.gz license-win32-x64
make_asset win32-x64.README.gz readme-win32-x64

manifest_line() {
	target=$1
	platform=$2
	printf '%s %s %s %s %s %s\n' \
		"$target" \
		"$platform" \
		"$(sha256 "${fixtures}/ffmpeg-${platform}.gz")" \
		"$(sha256 "${fixtures}/ffprobe-${platform}.gz")" \
		"$(sha256 "${fixtures}/${platform}.LICENSE.gz")" \
		"$(sha256 "${fixtures}/${platform}.README.gz")"
}

{
	manifest_line linux/amd64 linux-x64
	manifest_line linux/arm64 linux-arm64
	manifest_line darwin/amd64 darwin-x64
	manifest_line darwin/arm64 darwin-arm64
	manifest_line windows/amd64 win32-x64
} > "$manifest"

cat > "${fakebin}/curl" <<'SH'
#!/bin/sh
set -eu
out=
url=
while [ "$#" -gt 0 ]; do
	case "$1" in
	-o)
		out=$2
		shift 2
		;;
	http://*|https://*)
		url=$1
		shift
		;;
	*) shift ;;
	esac
done
[ -n "$out" ] && [ -n "$url" ]
asset=${url##*/}
printf '%s\n' "$asset" >> "${FFMPEG_CURL_LOG}"
cp "${FFMPEG_FIXTURES}/${asset}" "$out"
SH
chmod 0755 "${fakebin}/curl"

run_fetch() {
	stage=$1
	shift
	PATH="${fakebin}:$PATH" \
	FFMPEG_FIXTURES="$fixtures" \
	FFMPEG_CURL_LOG="${work}/curl.log" \
	FFMPEG_ASSET_MANIFEST="$manifest" \
	FFMPEG_BASE_URL="https://fixtures.invalid" \
	FFMPEG_STAGE="$stage" \
		"$FETCH" "$@"
}

stage="${work}/all"
: > "${work}/curl.log"
run_fetch "$stage"

for target in linux_amd64 linux_arm64 darwin_amd64 darwin_arm64; do
	for file in ffmpeg ffprobe LICENSE README; do
		[ -s "${stage}/${target}/${file}" ] || {
			echo "missing ${target}/${file}" >&2
			exit 1
		}
	done
	[ -x "${stage}/${target}/ffmpeg" ]
	[ -x "${stage}/${target}/ffprobe" ]
done

for file in ffmpeg.exe ffprobe.exe LICENSE README; do
	[ -s "${stage}/windows_amd64/${file}" ] || {
		echo "missing windows_amd64/${file}" >&2
		exit 1
	}
done

selected="${work}/selected"
: > "${work}/curl.log"
run_fetch "$selected" --target darwin/arm64
[ "$(find "$selected" -mindepth 1 -maxdepth 1 -type d | wc -l | tr -d ' ')" = 1 ]
[ -d "${selected}/darwin_arm64" ]
[ "$(wc -l < "${work}/curl.log" | tr -d ' ')" = 4 ]
if grep -v 'darwin-arm64' "${work}/curl.log" >/dev/null; then
	echo "targeted fetch downloaded another platform" >&2
	exit 1
fi

before=$(wc -l < "${work}/curl.log" | tr -d ' ')
run_fetch "$selected" --target darwin/arm64
after=$(wc -l < "${work}/curl.log" | tr -d ' ')
[ "$before" = "$after" ] || {
	echo "complete cache was downloaded again" >&2
	exit 1
}

rm "${selected}/darwin_arm64/README"
run_fetch "$selected" --target darwin/arm64
after_repair=$(wc -l < "${work}/curl.log" | tr -d ' ')
[ "$after_repair" -eq $((after + 4)) ] || {
	echo "partial cache was accepted" >&2
	exit 1
}

bad_manifest="${work}/bad-manifest"
sed 's/^[^ ]* [^ ]* [^ ]*/linux\/amd64 linux-x64 deadbeef/' "$manifest" > "$bad_manifest"
if PATH="${fakebin}:$PATH" \
	FFMPEG_FIXTURES="$fixtures" \
	FFMPEG_CURL_LOG="${work}/curl.log" \
	FFMPEG_ASSET_MANIFEST="$bad_manifest" \
	FFMPEG_BASE_URL="https://fixtures.invalid" \
	FFMPEG_STAGE="${work}/bad" \
	"$FETCH" --target linux/amd64 >/dev/null 2>&1; then
	echo "checksum mismatch was accepted" >&2
	exit 1
fi

if run_fetch "${work}/unknown" --target plan9/amd64 >/dev/null 2>&1; then
	echo "unknown target was accepted" >&2
	exit 1
fi

echo "test-fetch-ffmpeg: all checks passed"
