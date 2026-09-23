#!/bin/sh
# Stage checksum-pinned, redistributable FFmpeg and ffprobe binaries.

set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
STAGE="${FFMPEG_STAGE:-${ROOT}/build/ffmpeg}"
LICENSE="${ROOT}/third_party/ffmpeg/GPL-3.0.txt"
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

if [ ! -s "$LICENSE" ]; then
	echo "fetch-ffmpeg: bundled GPL-3.0 license is missing" >&2
	exit 1
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

manifest="${FFMPEG_ASSET_MANIFEST:-${work}/manifest}"
if [ -z "${FFMPEG_ASSET_MANIFEST:-}" ]; then
	cat > "$manifest" <<'MANIFEST'
linux/amd64|tar.xz|7.0.2|John Van Sickle (immutable publicala mirror)|https://ffmpeg.org/releases/ffmpeg-7.0.2.tar.xz|https://johnvansickle.com/ffmpeg/release-readme.txt|https://github.com/publicala/ffmpeg-static/releases/download/v7.0.2/ffmpeg-7.0.2-amd64-static.tar.xz|abda8d77ce8309141f83ab8edf0596834087c52467f6badf376a6a2a4c87cf67|-|-
linux/arm64|tar.xz|7.0.2|John Van Sickle (immutable publicala mirror)|https://ffmpeg.org/releases/ffmpeg-7.0.2.tar.xz|https://johnvansickle.com/ffmpeg/release-readme.txt|https://github.com/publicala/ffmpeg-static/releases/download/v7.0.2/ffmpeg-7.0.2-arm64-static.tar.xz|f4149bb2b0784e30e99bdda85471c9b5930d3402014e934a5098b41d0f7201b1|-|-
darwin/amd64|split-zip|9.0.2|Martin Riedl|https://ffmpeg.org/releases/ffmpeg-9.0.2.tar.xz|https://git.martin-riedl.de/ffmpeg/build-script|https://ffmpeg.martin-riedl.de/download/macos/amd64/1789931006_9.0.2/ffmpeg.zip|7c6b4125b191cbf773832dc51f424cf2b6bb7da43007d1e066f95909e47cacd4|https://ffmpeg.martin-riedl.de/download/macos/amd64/1789931006_9.0.2/ffprobe.zip|2322438ed2f6319a691291b247d09c69dcaa3a982460d1f269a7e1af335cfdfd
darwin/arm64|split-zip|9.0.2|Martin Riedl|https://ffmpeg.org/releases/ffmpeg-9.0.2.tar.xz|https://git.martin-riedl.de/ffmpeg/build-script|https://ffmpeg.martin-riedl.de/download/macos/arm64/1789931890_9.0.2/ffmpeg.zip|c8ed4c4e6978a03c485edbfe4e0a5dc2380f8a30bba5150531b31b094492d924|https://ffmpeg.martin-riedl.de/download/macos/arm64/1789931890_9.0.2/ffprobe.zip|fcbe839537485eaee7a7a8bc5cbc0f90d53617e80943e8a5b2e31cb851197ea6
windows/amd64|zip|9.0.2|Gyan Doshi|https://github.com/FFmpeg/FFmpeg/commit/946fcce07b|https://www.gyan.dev/ffmpeg/builds/|https://github.com/GyanD/codexffmpeg/releases/download/9.0.2/ffmpeg-9.0.2-essentials_build.zip|60f467265b1e312373dbcd92200c2618a74850f98d3d078e94296bb3fa2047ba|-|-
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
	fa_url=$1
	fa_expected=$2
	fa_destination=$3
	curl -fsSL --retry 3 --proto '=https' -o "$fa_destination" "$fa_url"
	verify_sha256 "$fa_destination" "$fa_expected"
}

find_one() {
	fo_root=$1
	fo_name=$2
	fo_path=$(find "$fo_root" -type f -name "$fo_name" -print | head -n 1)
	if [ -z "$fo_path" ]; then
		echo "fetch-ffmpeg: archive does not contain $fo_name" >&2
		exit 1
	fi
	printf '%s\n' "$fo_path"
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
while IFS='|' read -r target format version provider source_url build_url asset1_url asset1_sha asset2_url asset2_sha extra; do
	[ -n "${target:-}" ] || continue
	if [ -n "${extra:-}" ] || [ -z "${asset2_sha:-}" ]; then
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

	echo "  ${target}: FFmpeg ${version} (${provider})"
	candidate="${work}/install/${goos}_${goarch}"
	extracted="${work}/extract/${goos}_${goarch}"
	rm -rf "$candidate" "$extracted"
	mkdir -p "$candidate" "$extracted"

	asset1="${work}/${goos}_${goarch}-1"
	fetch_asset "$asset1_url" "$asset1_sha" "$asset1"
	case "$format" in
	tar.xz)
		tar -xJf "$asset1" -C "$extracted"
		cp "$(find_one "$extracted" ffmpeg)" "${candidate}/${ffmpeg_name}"
		cp "$(find_one "$extracted" ffprobe)" "${candidate}/${ffprobe_name}"
		;;
	zip)
		unzip -q "$asset1" -d "$extracted"
		cp "$(find_one "$extracted" "$ffmpeg_name")" "${candidate}/${ffmpeg_name}"
		cp "$(find_one "$extracted" "$ffprobe_name")" "${candidate}/${ffprobe_name}"
		;;
	split-zip)
		if [ "$asset2_url" = - ] || [ "$asset2_sha" = - ]; then
			echo "fetch-ffmpeg: split-zip target $target has no ffprobe asset" >&2
			exit 1
		fi
		asset2="${work}/${goos}_${goarch}-2"
		fetch_asset "$asset2_url" "$asset2_sha" "$asset2"
		unzip -q "$asset1" -d "${extracted}/ffmpeg"
		unzip -q "$asset2" -d "${extracted}/ffprobe"
		cp "$(find_one "${extracted}/ffmpeg" ffmpeg)" "${candidate}/${ffmpeg_name}"
		cp "$(find_one "${extracted}/ffprobe" ffprobe)" "${candidate}/${ffprobe_name}"
		;;
	*)
		echo "fetch-ffmpeg: unsupported archive format $format for $target" >&2
		exit 1
		;;
	esac

	cp "$LICENSE" "${candidate}/LICENSE"
	cat > "${candidate}/README" <<METADATA
NikuCooker bundled FFmpeg build metadata

Target: ${target}
Version: ${version}
Provider: ${provider}
License: GNU GPL version 3 or later (see LICENSE)
Corresponding source: ${source_url}
Build information: ${build_url}
Binary asset: ${asset1_url}
Binary SHA-256: ${asset1_sha}
Second binary asset: ${asset2_url}
Second binary SHA-256: ${asset2_sha}

NikuCooker invokes these unmodified executables as separate processes.
METADATA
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

echo "fetch-ffmpeg: verified FFmpeg staged in ${STAGE}"
