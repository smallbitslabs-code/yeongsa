#!/usr/bin/env bash
# Converts audio that browsers cannot play (AC-3, E-AC-3, DTS, TrueHD, PCM and
# so on) to AAC, so that prep does not hide the video or drop a language.
# Video and subtitles are copied as they are. Run it by hand, before prep.
set -uo pipefail

usage() {
  cat <<'EOF'
Usage: convert-audio.sh [options] FILE_OR_FOLDER...

Lists the videos (.mkv .mp4 .m4v .mov) whose audio browsers cannot play.
Nothing changes without --apply.

  --apply             convert them; each original is kept as <name>.orig
  --delete-originals  with --apply, replace the originals instead
  --surround          keep up to 5.1 channels instead of mixing to stereo
  -h, --help          show this help
EOF
}

apply=0 keep=1 surround=0 paths=()
while (($#)); do
  case $1 in
    --apply) apply=1 ;;
    --delete-originals) keep=0 ;;
    --surround) surround=1 ;;
    -h | --help) usage && exit 0 ;;
    --) shift && paths+=("$@") && break ;;
    -*) echo "unknown option: $1" >&2 && usage >&2 && exit 2 ;;
    *) paths+=("$1") ;;
  esac
  shift
done
((${#paths[@]})) || { usage >&2; exit 2; }
for tool in ffmpeg ffprobe; do
  command -v "$tool" >/dev/null || { echo "$tool is not installed: sudo apt install ffmpeg" >&2; exit 2; }
done

checked=0 found=0 failed=0 tmp=""
trap '[[ -z $tmp ]] || rm -f -- "$tmp"' EXIT
trap 'exit 130' INT TERM

fail() {
  echo "FAILED   $1: $2" >&2
  failed=$((failed + 1))
}

# Only local files are read and written, whatever a file name or its content says.
probe() {
  ffprobe -v error -protocol_whitelist file "${@:2}" "file:$1"
}

duration() {
  probe "$1" -show_entries format=duration -of csv=p=0
}

# Catches a damaged source that ffmpeg could only partly read.
as_long_as() {
  local before after
  before=$(duration "$1") && after=$(duration "$2") &&
    awk -v a="$before" -v b="$after" 'BEGIN { exit !(b >= a - 3 - a / 100) }'
}

# The same rule as prep (internal/prep/plan.go).
playable() {
  case $1 in aac | mp3 | opus | flac) return 0 ;; *) return 1 ;; esac
}

# convert FILE ARGS... writes a new file next to FILE, checks it, then swaps it in.
convert() {
  local file=$1 ext=${1##*.} dir map=(-map 0) flags=()
  shift
  dir=$(dirname -- "$file")
  if ((keep)) && [[ -e $file.orig ]]; then
    fail "$file" "$file.orig already exists; move it away first"
    return
  fi
  case ${ext,,} in
    mp4 | m4v | mov)
      # Data tracks such as timecodes cannot always be copied.
      map=(-map 0:v -map 0:a -map "0:s?")
      flags=(-movflags +faststart -strict experimental)
      ;;
  esac
  # A hidden name, so that prep and web never see a half-written file.
  tmp="$dir/.convert-audio.$$.$ext"
  if ! ffmpeg -nostdin -v error -stats -y -protocol_whitelist file -i "file:$file" \
    "${map[@]}" -c copy "$@" "${flags[@]}" "file:$tmp"; then
    fail "$file" "ffmpeg could not convert it"
  elif ! as_long_as "$file" "$tmp"; then
    fail "$file" "the result is shorter than the original, which may be damaged"
  elif ! chmod --reference="$file" -- "$tmp"; then
    fail "$file" "could not set permissions"
  elif ((keep)) && ! mv -n -- "$file" "$file.orig"; then
    fail "$file" "could not keep the original"
  elif ! mv -f -- "$tmp" "$file"; then
    ((keep)) && mv -n -- "$file.orig" "$file"
    fail "$file" "could not put the new file in place"
  fi
  rm -f -- "$tmp"
  tmp=""
}

check() {
  local file=$1 info line video="" pix="" i key value
  local -a type=() codec=() fmt=() channels=() lang=() title=() extra=() cover=()
  checked=$((checked + 1))
  if ! info=$(probe "$file" -of flat -show_entries \
    stream=codec_type,codec_name,pix_fmt,channels:stream_tags=language,title:stream_disposition=attached_pic,comment,visual_impaired); then
    fail "$file" "cannot read this file"
    return
  fi
  while IFS= read -r line; do
    [[ $line =~ ^streams\.stream\.([0-9]+)\.([a-z_.]+)=(.*)$ ]] || continue
    i=${BASH_REMATCH[1]} key=${BASH_REMATCH[2]} value=${BASH_REMATCH[3]}
    value=${value#\"} value=${value%\"}
    case $key in
      codec_type) type[i]=$value ;;
      codec_name) codec[i]=$value ;;
      pix_fmt) fmt[i]=$value ;;
      channels) channels[i]=$value ;;
      tags.language) lang[i]=$value ;;
      tags.title) title[i]=$value ;;
      disposition.attached_pic) cover[i]=$value ;;
      disposition.comment | disposition.visual_impaired) [[ $value == 1 ]] && extra[i]=1 ;;
    esac
  done <<<"$info"

  # Which tagged languages already have a playable main track?
  local -A covered=()
  local audio=()
  for i in "${!type[@]}"; do
    case ${type[i]} in
      video)
        if [[ -z $video && ${cover[i]:-0} != 1 ]]; then
          video=${codec[i]:-} pix=${fmt[i]:-}
        fi
        ;;
      audio)
        audio+=("$i")
        [[ ${title[i]:-} =~ [Cc]ommentary|[Dd]escripti ]] && extra[i]=1
        if playable "${codec[i]:-}" && [[ -z ${extra[i]:-} && -n ${lang[i]:-} && ${lang[i]} != und ]]; then
          covered[${lang[i]}]=1
        fi
        ;;
    esac
  done

  local args=() what=() n=0 name rate
  for i in "${audio[@]}"; do
    name=${lang[i]:-und}
    if ! playable "${codec[i]:-}" && [[ -z ${covered[$name]:-} ]]; then
      what+=("${codec[i]:-unknown} ($name, ${channels[i]:-?} channels)")
      rate=192k
      args+=("-c:a:$n" aac)
      if ((${channels[i]:-2} > 2)); then
        if ((!surround)); then
          args+=("-ac:a:$n" 2)
        else
          rate=384k
          # The plain 5.1 layout: some browsers reject the others.
          ((channels[i] < 6)) || args+=("-filter:a:$n" aformat=channel_layouts=5.1)
        fi
      fi
      args+=("-b:a:$n" "$rate")
    fi
    n=$((n + 1))
  done
  ((${#what[@]})) || return 0

  # Converting is pointless if prep would hide the video anyway.
  local hidden=""
  case $video in
    h264) [[ -z $pix || $pix == yuv420p || $pix == yuvj420p ]] || hidden="$pix H.264 video" ;;
    hevc | vp9 | av1) ;;
    "") hidden="no video" ;;
    *) hidden="$video video" ;;
  esac
  if [[ -n $hidden ]]; then
    echo "SKIP     $file: not converted, because prep would still hide it ($hidden)"
    return
  fi

  found=$((found + 1))
  local list
  printf -v list '%s, ' "${what[@]}"
  echo "CONVERT  $file: ${list%, }"
  ((!apply)) || convert "$file" "${args[@]}"
}

for path in "${paths[@]}"; do
  [[ $path == -* ]] && path=./$path
  if [[ -f $path ]]; then
    check "$path"
  elif [[ -d $path ]]; then
    # Hidden names are skipped, which includes prep's own .prep folders.
    while IFS= read -r -d '' file <&3; do
      check "$file"
    done 3< <(find -H "$path" -mindepth 1 -name '.*' -prune -o -type f \
      \( -iname '*.mkv' -o -iname '*.mp4' -o -iname '*.m4v' -o -iname '*.mov' \) -print0 | sort -z)
  else
    fail "$path" "no such file or folder"
  fi
done

echo
echo "$checked checked, $found to convert, $failed failed"
if ((!apply && found)); then
  echo "Nothing was changed. Run again with --apply to convert."
fi
((failed == 0))
