#!/bin/bash
# Builds the iPhone app from a clean checkout on a Mac with Xcode, without signing:
#
#   scripts/ios-build.sh            build/chepherd-rc.app, for the simulator
#   scripts/ios-build.sh pictures   the same, then build/pictures/sign-in.png from a simulator
#
# DEVELOPER_DIR chooses another Xcode than the one the Mac has set. It works with
# the bash 3.2 of macOS.
set -euo pipefail

what=${1:-app}
case $what in app | pictures) ;; *) echo "usage: $0 [app|pictures]" >&2; exit 2 ;; esac
cd "$(dirname "$0")/.."
root=$PWD
out=$root/build
rm -rf "$out/chepherd-rc.app" "$out/pictures" "$out/derived"
mkdir -p "$out"

xcodebuild -version
for tool in xcodegen:xcodegen rsvg-convert:librsvg; do
  command -v "${tool%%:*}" > /dev/null && continue
  command -v brew > /dev/null || { echo "${tool%%:*} is missing, and there is no Homebrew to install it with" >&2; exit 1; }
  HOMEBREW_NO_AUTO_UPDATE=1 brew install "${tool##*:}"
done

cd "$root/mobile/ios"
xcodegen
icon=App/Assets.xcassets/AppIcon.appiconset
rsvg-convert -w 1024 -h 1024 "$icon/chepherd-icon.svg" -o "$icon/chepherd-icon-1024.png"
# ENABLE_DEBUG_DYLIB=NO: the debug and the preview library are linked at the same
# time and write one dependency file; now and then it is corrupt and the build
# fails. This build needs neither library.
xcodebuild build \
  -project chepherd-rc.xcodeproj \
  -scheme chepherd-rc \
  -configuration Debug \
  -destination 'generic/platform=iOS Simulator' \
  -derivedDataPath "$out/derived" \
  ENABLE_DEBUG_DYLIB=NO \
  CODE_SIGN_IDENTITY="" \
  CODE_SIGNING_REQUIRED=NO \
  CODE_SIGNING_ALLOWED=NO
ditto "$out/derived/Build/Products/Debug-iphonesimulator/chepherd-rc.app" "$out/chepherd-rc.app"
rm -rf "$out/derived"
echo "built $out/chepherd-rc.app"
[ "$what" = pictures ] || exit 0

# The first iPhone this Mac has; the models change with Xcode.
sim=$(xcrun simctl list devices available | sed -n 's/^ *iPhone.*(\([0-9A-F-]\{36\}\)).*/\1/p' | sed -n 1p)
[ -n "$sim" ] || { echo "this Xcode has no iPhone simulator" >&2; exit 1; }
was_open=$(xcrun simctl list devices booted | sed -n "/$sim/p")
xcrun simctl bootstatus "$sim" -b # it starts the simulator, unless it runs already
xcrun simctl install "$sim" "$out/chepherd-rc.app"
xcrun simctl launch "$sim" io.chepherd.rc
mkdir -p "$out/pictures"
sleep 8
xcrun simctl io "$sim" screenshot "$out/pictures/sign-in.png"
[ -n "$was_open" ] || xcrun simctl shutdown "$sim"
