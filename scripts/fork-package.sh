#!/usr/bin/env bash
# Collect one system's builds for a fork-* release. Run from the repo root
# after mygo build, with its comma-separated targets and the release tag.
set -euo pipefail

IFS=, read -ra platforms <<< "$1"
version=$(jq -er .version mygo.json)
base="https://github.com/$GITHUB_REPOSITORY/releases/download/$2"
assets="$PWD/release-assets"
mkdir -p "$assets"

for platform in "${platforms[@]}"; do
  os=${platform%/*}
  arch=${platform#*/}
  target="$os-$arch"
  dir="build/$target"
  name="Cloudy-$version-$arch"
  archive="cloudy-$version-$target.tar.gz"
  feed="update-$target.json"

  case "$os" in
    windows)
      cp "$dir/cloudy-setup-$version-$arch.exe" "$assets/$name-windows-setup.exe"
      # Use exactly the installed files, including resources and the file list.
      work=$(mktemp -d)
      tar -xzf "$dir/$archive" -C "$work"
      (cd "$work" && zip -qr "$assets/$name-windows-portable.zip" .)
      rm -rf "$work"
      ;;
    darwin)
      cp "$dir/cloudy-$version-$arch.dmg" "$assets/$name-macos.dmg"
      ;;
    linux)
      cp "$dir"/*.deb "$assets/$name-linux.deb"
      # Cloudy reads the GTK 4 feed. This fork has no GTK 3 releases to
      # fall back to, so keep MyGo's GTK 4.14 check in the shared installer.
      feed="update-$target-gtk4.json"
      sed 's/update-\$target\.json/update-$target-gtk4.json/g' "$dir/install.sh" > "$assets/install.sh"
      grep -Fq 'manifest="${releases}update-$target-gtk4.json"' "$assets/install.sh"
      sh -n "$assets/install.sh"
      ;;
    *) echo "Unsupported platform: $platform" >&2; exit 1 ;;
  esac

  # MyGo assumes a v<version> tag. Only the URLs change for fork-* tags.
  jq --arg base "$base" --arg archive "$archive" '
    .url = ($base + "/" + $archive)
    | .deltas = [.deltas[]? | .url = ($base + "/" + (.url | split("/") | last))]
  ' "$dir/update-$target.json" > "$assets/$feed"
  jq -e --arg v "$version" '
    .version == $v and all(., .deltas[];
      (.signature | type == "string" and length > 0) and
      (.signature2 | type == "string" and length > 0) and
      (.size | type == "number" and . > 0))
  ' "$assets/$feed" > /dev/null

  # A signed manifest must never refer to a missing or truncated download.
  jq -r '., .deltas[] | [.size, .url] | @tsv' "$assets/$feed" |
    while read -r size url; do
      file=${url##*/}
      if [ ! -f "$dir/$file" ] || [ "$(wc -c < "$dir/$file")" -ne "$size" ]; then
        echo "Missing file or wrong size: $dir/$file" >&2
        exit 1
      fi
      cp "$dir/$file" "$assets/"
    done
done
