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
payload="${work}/payload"
fakebin="${work}/bin"
manifest="${work}/manifest"
mkdir -p "$fixtures" "$payload" "$fakebin"

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d' ' -f1
	else
		shasum -a 256 "$1" | cut -d' ' -f1
	fi
}

make_tar_asset() {
	asset=$1
	root=$2
	arch=$3
	dir="${payload}/${root}"
	rm -rf "$dir"
	mkdir -p "$dir"
	printf 'ffmpeg-%s\n' "$arch" > "${dir}/ffmpeg"
	printf 'ffprobe-%s\n' "$arch" > "${dir}/ffprobe"
	tar -cJf "${fixtures}/${asset}" -C "$payload" "$root"
}

make_split_zip_assets() {
	arch=$1
	for tool in ffmpeg ffprobe; do
		dir="${payload}/${arch}-${tool}"
		rm -rf "$dir"
		mkdir -p "$dir"
		printf '%s-%s\n' "$tool" "$arch" > "${dir}/${tool}"
		(cd "$dir" && zip -q "${fixtures}/${arch}-${tool}.zip" "$tool")
	done
}

make_windows_zip_asset() {
	dir="${payload}/ffmpeg-win64"
	rm -rf "$dir"
	mkdir -p "${dir}/bin"
	printf 'ffmpeg-windows-amd64\n' > "${dir}/bin/ffmpeg.exe"
	printf 'ffprobe-windows-amd64\n' > "${dir}/bin/ffprobe.exe"
	(cd "$payload" && zip -qr "${fixtures}/windows-amd64.zip" ffmpeg-win64)
}

make_tar_asset linux-amd64.tar.xz ffmpeg-linux-amd64 linux-amd64
make_tar_asset linux-arm64.tar.xz ffmpeg-linux-arm64 linux-arm64
make_split_zip_assets darwin-amd64
make_split_zip_assets darwin-arm64
make_windows_zip_asset

line() {
	target=$1
	format=$2
	version=$3
	provider=$4
	asset1=$5
	asset2=${6:--}
	sha2=-
	if [ "$asset2" != - ]; then
		sha2=$(sha256 "${fixtures}/${asset2}")
	fi
	if [ "$asset2" = - ]; then
		asset2_url=-
	else
		asset2_url="https://fixtures.invalid/${asset2}"
	fi
	printf '%s|%s|%s|%s|%s|%s|https://fixtures.invalid/%s|%s|%s|%s\n' \
		"$target" "$format" "$version" "$provider" \
		"https://source.invalid/${target}" "https://build.invalid/${provider}" \
		"$asset1" "$(sha256 "${fixtures}/${asset1}")" "$asset2_url" "$sha2"
}

{
	line linux/amd64 tar.xz 7.0.2 john linux-amd64.tar.xz
	line linux/arm64 tar.xz 7.0.2 john linux-arm64.tar.xz
	line darwin/amd64 split-zip 9.0.2 martin darwin-amd64-ffmpeg.zip darwin-amd64-ffprobe.zip
	line darwin/arm64 split-zip 9.0.2 martin darwin-arm64-ffmpeg.zip darwin-arm64-ffprobe.zip
	line windows/amd64 zip 9.0.2 gyan windows-amd64.zip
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
grep -F 'Provider: martin' "${stage}/darwin_arm64/README" >/dev/null
grep -F 'Version: 9.0.2' "${stage}/windows_amd64/README" >/dev/null
grep -F 'Corresponding source: https://source.invalid/linux/amd64' "${stage}/linux_amd64/README" >/dev/null

selected="${work}/selected"
: > "${work}/curl.log"
run_fetch "$selected" --target darwin/arm64
[ "$(find "$selected" -mindepth 1 -maxdepth 1 -type d | wc -l | tr -d ' ')" = 1 ]
[ -d "${selected}/darwin_arm64" ]
[ "$(wc -l < "${work}/curl.log" | tr -d ' ')" = 2 ]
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
[ "$after_repair" -eq $((after + 2)) ] || {
	echo "partial cache was accepted" >&2
	exit 1
}

bad_manifest="${work}/bad-manifest"
sed 's/|[0-9a-f][0-9a-f]*|/|deadbeef|/' "$manifest" > "$bad_manifest"
if PATH="${fakebin}:$PATH" \
	FFMPEG_FIXTURES="$fixtures" \
	FFMPEG_CURL_LOG="${work}/curl.log" \
	FFMPEG_ASSET_MANIFEST="$bad_manifest" \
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
