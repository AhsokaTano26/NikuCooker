#!/bin/sh
# Verify a staged FFmpeg pair on the machine it was built for.

set -eu

if [ "$#" -ne 3 ] || [ "$2" != "--target" ]; then
	echo "usage: $0 staged-directory --target goos/goarch" >&2
	exit 2
fi

dir=$1
target=$3
goos=${target%%/*}

case "$target" in
linux/amd64|linux/arm64) expected_version=7.0.2 ;;
darwin/amd64|darwin/arm64|windows/amd64) expected_version=9.0.2 ;;
*)
	echo "verify-ffmpeg: unsupported target $target" >&2
	exit 2
	;;
esac

ffmpeg_name=ffmpeg
ffprobe_name=ffprobe
if [ "$goos" = windows ]; then
	ffmpeg_name=ffmpeg.exe
	ffprobe_name=ffprobe.exe
fi

ffmpeg="${dir}/${ffmpeg_name}"
ffprobe="${dir}/${ffprobe_name}"

for tool in "$ffmpeg" "$ffprobe"; do
	if [ ! -s "$tool" ]; then
		echo "verify-ffmpeg: $(basename "$tool") is missing or empty" >&2
		exit 1
	fi
	if [ ! -x "$tool" ]; then
		echo "verify-ffmpeg: $(basename "$tool") is not executable" >&2
		exit 1
	fi
done

if ! ffmpeg_version=$("$ffmpeg" -version 2>&1); then
	echo "verify-ffmpeg: ffmpeg did not run" >&2
	echo "$ffmpeg_version" >&2
	exit 1
fi
if ! printf '%s\n' "$ffmpeg_version" | grep -F "ffmpeg version ${expected_version}" >/dev/null; then
	echo "verify-ffmpeg: unexpected ffmpeg version" >&2
	echo "$ffmpeg_version" >&2
	exit 1
fi
if printf '%s\n' "$ffmpeg_version" | grep -F -- '--enable-nonfree' >/dev/null; then
	echo "verify-ffmpeg: non-redistributable --enable-nonfree build is forbidden" >&2
	exit 1
fi

if ! ffprobe_version=$("$ffprobe" -version 2>&1); then
	echo "verify-ffmpeg: ffprobe did not run" >&2
	echo "$ffprobe_version" >&2
	exit 1
fi
if ! printf '%s\n' "$ffprobe_version" | grep -F "ffprobe version ${expected_version}" >/dev/null; then
	echo "verify-ffmpeg: unexpected ffprobe version" >&2
	echo "$ffprobe_version" >&2
	exit 1
fi

if ! filters=$("$ffmpeg" -hide_banner -filters 2>&1); then
	echo "verify-ffmpeg: ffmpeg could not list filters" >&2
	echo "$filters" >&2
	exit 1
fi
if ! printf '%s\n' "$filters" | grep -Eq '(^|[[:space:]])subtitles([[:space:]]|$)'; then
	echo "verify-ffmpeg: subtitles filter is missing (libass is required)" >&2
	exit 1
fi

if ! encoders=$("$ffmpeg" -hide_banner -encoders 2>&1); then
	echo "verify-ffmpeg: ffmpeg could not list encoders" >&2
	echo "$encoders" >&2
	exit 1
fi
if ! printf '%s\n' "$encoders" | grep -Eq '(^|[[:space:]])(libx264|h264_videotoolbox|h264_nvenc|h264_vaapi|h264_qsv)([[:space:]]|$)'; then
	echo "verify-ffmpeg: supported H.264 encoder is missing" >&2
	exit 1
fi

echo "verify-ffmpeg: ${target} uses FFmpeg ${expected_version} with libass and a supported H.264 encoder"
