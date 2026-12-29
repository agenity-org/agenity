#!/bin/bash
# core.sh android|ios: makes the library of mobile/core for one kind of phone, where the app looks for it.
# It needs Go; for Android the kit with an NDK, and for iOS a Mac with Xcode.
set -euo pipefail
cd "$(dirname "$0")/../../.."
to=mobile/app/modules/agenity-core
tools=$(mktemp -d); trap 'chmod -R u+w "$tools"; rm -rf "$tools" || true' EXIT
go build -o "$tools/" golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
export PATH="$tools:$PATH"
# checklinkname=0: a library asks Android for the networks in a way that Go allows only so.
flags=(-trimpath -ldflags '-s -w -checklinkname=0')
case ${1:-} in
  android)
    mkdir -p $to/android/libs
    gomobile bind -target="${ANDROID_TARGETS:-android/arm64,android/arm,android/amd64}" -androidapi 26 -javapkg org.agenity "${flags[@]}" -o $to/android/libs/core.aar ./mobile/core ;;
  ios)
    rm -rf $to/ios/Core.xcframework
    gomobile bind -target=ios,iossimulator -iosversion 17.0 "${flags[@]}" -o $to/ios/Core.xcframework ./mobile/core ;;
  *) echo "usage: core.sh android|ios" >&2; exit 2 ;;
esac
