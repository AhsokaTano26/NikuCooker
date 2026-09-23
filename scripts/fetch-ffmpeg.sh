#!/bin/sh
#
# Stages checksum-pinned FFmpeg and ffprobe binaries for every release target.
#
#   ./scripts/fetch-ffmpeg.sh
#   ./scripts/fetch-ffmpeg.sh --target darwin/arm64
#
# The release archive carries these files, so an end user never downloads from
# this upstream. This script runs only while building NikuCooker releases.

set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
STAGE="${FFMPEG_STAGE:-${ROOT}/build/ffmpeg}"
VERSION=6.1.1
BASE="${FFMPEG_BASE_URL:-https://github.com/eugeneware/ffmpeg-static/releases/download/b${VERSION}}"
REQUESTED=

case "$#" in
0) ;;
2)
	if [ "$1" != "--target" ]; then
		echo "usage: $0 [--target goos/goarch]" >&2
		exit 2
	fi
	REQUESTED=$2
	;;
*)
	echo "usage: $0 [--target goos/goarch]" >&2
	exit 2
	;;
esac

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

manifest="${FFMPEG_ASSET_MANIFEST:-${work}/manifest}"
if [ -z "${FFMPEG_ASSET_MANIFEST:-}" ]; then
	cat > "$manifest" <<'MANIFEST'
linux/amd64 linux-x64 bfe8a8fc511530457b528c48d77b5737527b504a3797a9bc4866aeca69c2dffa 25d9b6ccb05e3d9de9e04e31e2506d8dd7f9f0418981965ac6df12e8d3afd067 e6f01cb10f21032b80e78a1b0bd13d6c387d6f18eed9a37f99ea35d7e3f7bb7a ef9ccbfae3fccc2be1c0face637afb885edc2dfd13901e07ad8541ecc21bd76c
linux/arm64 linux-arm64 754a678672298bc68156adff58aa7385a592c2b30b1d0ae8750c45c915c4bac0 2ab6aba60ee84412dff9188720703376cb4e7aaf7e0b5e43aa8249f2acae5bf8 04dec67da0540177665f991e3f8f08ed1bc6b949c09ce644c37cd30082591b56 239f3669d1534a8260e867afc209b0f53fefcb9347bea8859920c074ae5a32bb
darwin/amd64 darwin-x64 929b375c1182d956c51f7ac25e0b2b0411fb01f6f407aa15c9758efeb4242106 d4da574d6e2e197bd259b47d69cf262df9e312af24ad960444f6d806d3d4c186 07bfe0aa59feabb64665dde54683d4bcfa6901d1b9eb70219ee3d6ce5c5b51a2 63f983e795802452bdb02bd77c27f3dded90a63eec20d1f3e47220823aa8d1b2
darwin/arm64 darwin-arm64 8923876afa8db5585022d7860ec7e589af192f441c56793971276d450ed3bbfa d986a8ec7b030899fe66a8a288ed809a3543338705a3ce178cfb85869c5d80be 5995e6d7b7fdb371505351fce50b9d6fd4d051f69d3468ed4dd4cbfc14a5b916 527d4ea64a17e81a72ab57103b3817ee224261b5c07844d5a99af40758315154
windows/amd64 win32-x64 8883a3dffbd0a16cf4ef95206ea05283f78908dbfb118f73c83f4951dcc06d77 f309e6223ad89d2fe54bccd420a7709b66fd27540674e92309578ed491a43c8d d751d40ef8ba97bf46964ae203bf88e7c0027b5459946ac758403c1bb032523f 9910569b1b42c01b91dd03b85abc8472a15b5aa31188e41e9654ae08cc179d07
MANIFEST
fi

verify_sha256() {
	vs_file=$1
	vs_expected=$2
	if command -v sha256sum >/dev/null 2>&1; then
		vs_actual=$(sha256sum "$vs_file" | cut -d' ' -f1)
	elif command -v shasum >/dev/null 2>&1; then
		vs_actual=$(shasum -a 256 "$vs_file" | cut -d' ' -f1)
	else
		echo "fetch-ffmpeg: no SHA-256 tool found; refusing unverified binaries" >&2
		exit 1
	fi
	if [ "$vs_actual" != "$vs_expected" ]; then
		echo "fetch-ffmpeg: checksum mismatch for $(basename "$vs_file")" >&2
		echo "  expected $vs_expected" >&2
		echo "  got      $vs_actual" >&2
		exit 1
	fi
}

fetch_asset() {
	fa_asset=$1
	fa_expected=$2
	fa_destination=$3
	fa_archive="${work}/${fa_asset}"
	curl -fsSL --retry 3 --proto '=https' -o "$fa_archive" "${BASE}/${fa_asset}"
	verify_sha256 "$fa_archive" "$fa_expected"
	gzip -dc "$fa_archive" > "$fa_destination"
}

complete_target() {
	ct_dir=$1
	ct_ffmpeg_name=$2
	ct_ffprobe_name=$3
	[ -s "${ct_dir}/${ct_ffmpeg_name}" ] &&
		[ -x "${ct_dir}/${ct_ffmpeg_name}" ] &&
		[ -s "${ct_dir}/${ct_ffprobe_name}" ] &&
		[ -x "${ct_dir}/${ct_ffprobe_name}" ] &&
		[ -s "${ct_dir}/LICENSE" ] &&
		[ -s "${ct_dir}/README" ]
}

found=0
mkdir -p "$STAGE"
while read -r target platform ffmpeg_sha ffprobe_sha license_sha readme_sha extra; do
	[ -n "${target:-}" ] || continue
	if [ -n "${extra:-}" ]; then
		echo "fetch-ffmpeg: malformed manifest line for $target" >&2
		exit 1
	fi
	if [ -n "$REQUESTED" ] && [ "$target" != "$REQUESTED" ]; then
		continue
	fi
	found=1

	goos=${target%%/*}
	goarch=${target##*/}
	destination="${STAGE}/${goos}_${goarch}"
	ffmpeg_name=ffmpeg
	ffprobe_name=ffprobe
	if [ "$goos" = windows ]; then
		ffmpeg_name=ffmpeg.exe
		ffprobe_name=ffprobe.exe
	fi

	if complete_target "$destination" "$ffmpeg_name" "$ffprobe_name"; then
		echo "  ${target}: already staged"
		continue
	fi

	echo "  ${target}: FFmpeg ${VERSION} (${platform})"
	candidate="${work}/install/${goos}_${goarch}"
	rm -rf "$candidate"
	mkdir -p "$candidate"

	fetch_asset "ffmpeg-${platform}.gz" "$ffmpeg_sha" "${candidate}/${ffmpeg_name}"
	fetch_asset "ffprobe-${platform}.gz" "$ffprobe_sha" "${candidate}/${ffprobe_name}"
	fetch_asset "${platform}.LICENSE.gz" "$license_sha" "${candidate}/LICENSE"
	fetch_asset "${platform}.README.gz" "$readme_sha" "${candidate}/README"
	chmod 0755 "${candidate}/${ffmpeg_name}" "${candidate}/${ffprobe_name}"

	if ! complete_target "$candidate" "$ffmpeg_name" "$ffprobe_name"; then
		echo "fetch-ffmpeg: incomplete staged target $target" >&2
		exit 1
	fi

	rm -rf "$destination"
	mv "$candidate" "$destination"
done < "$manifest"

if [ "$found" -eq 0 ]; then
	echo "fetch-ffmpeg: unsupported target ${REQUESTED:-<none>}" >&2
	exit 2
fi

echo "fetch-ffmpeg: FFmpeg ${VERSION} staged in ${STAGE}"
