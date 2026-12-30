#!/bin/bash
# Builds the iPhone app from a clean checkout on a Mac with Xcode 26. It needs no secret, no login
# and no certificate:
#
#   mobile/app/scripts/ios-build.sh               mobile/app/out/Agenity.ipa, not signed: whoever installs it signs it
#   mobile/app/scripts/ios-build.sh --simulator   mobile/app/out/Agenity.app, for the simulator of this Mac
#
# It works with the bash 3.2 of macOS.
set -euo pipefail

GO=1.27.5 GO_arm64=fc3e42ad253316ca380b8c79650e5949a2070035240bcba14020400eef19d2b0 GO_amd64=830cfc7aa9cac957f03908131bee2a0e0e5d5b22f1596e2b5dcdd8740e1ee597
NODE=22.24.0 NODE_arm64=3c50870c74752340f1413be9b5005f1b1d71dbbe8e1a890a9425568614a75b5b NODE_x64=c31d8e8e0312aa534472f9bbc08745cc00df11ec32038a29a52c34a486478741

case "$*" in '') sdk=iphoneos ;; --simulator) sdk=iphonesimulator ;; *) echo "usage: ios-build.sh [--simulator]" >&2; exit 2 ;; esac
cd "$(dirname "$0")/.."
# Each package has a number of its own, the UTC time of its build as <day>.<hour and minute>: 20261230.1405. An iPhone
# compares it part by part, and takes a package over another one of the same version only when its number is higher.
now=$(date -u +%Y%m%d%H%M)
export IOS_BUILD_NUMBER=${now%????}.$((10#${now#????????}))
# A shell without a login does not find Homebrew, and without UTF-8 CocoaPods stops.
export PATH="$PATH:/opt/homebrew/bin:/usr/local/bin" LC_ALL=en_US.UTF-8

new_enough() { local v; v=$(xcrun --sdk iphoneos --show-sdk-version 2>/dev/null) && [ "${v%%.*}" -ge 26 ]; }
for xcode in /Applications/Xcode*.app; do # another one for this script alone; for the whole Mac it needs a password
  if new_enough; then break; fi
  export DEVELOPER_DIR=$xcode/Contents/Developer
done
new_enough || { echo "ios-build: Xcode 26 or newer is missing" >&2; exit 1; }
xcodebuild -version

tools=$(mktemp -d); trap 'chmod -R u+w "$tools"; rm -rf "$tools" || true' EXIT
fetch() { # <address> <sum> <folder>
  mkdir -p "$3"; curl -fsSL --retry 3 "$1" -o "$tools/got.tar.gz"
  echo "$2  $tools/got.tar.gz" | shasum -a 256 -c - >/dev/null || { echo "ios-build: $1 is not what it should be" >&2; exit 1; }
  tar -xzf "$tools/got.tar.gz" -C "$3" --strip-components=1
}
arm=no; if [ "$(uname -m)" = arm64 ]; then arm=yes; fi
if ! go version >/dev/null 2>&1; then
  if [ $arm = yes ]; then fetch "https://go.dev/dl/go$GO.darwin-arm64.tar.gz" $GO_arm64 "$tools/go"; else fetch "https://go.dev/dl/go$GO.darwin-amd64.tar.gz" $GO_amd64 "$tools/go"; fi
  export PATH="$tools/go/bin:$PATH" GOPATH="$tools/gopath" GOFLAGS=-modcacherw
fi
if ! node -e 'process.exit(+process.versions.node.split(".")[0] >= 22 ? 0 : 1)' 2>/dev/null; then
  if [ $arm = yes ]; then fetch "https://nodejs.org/dist/v$NODE/node-v$NODE-darwin-arm64.tar.gz" $NODE_arm64 "$tools/node"; else fetch "https://nodejs.org/dist/v$NODE/node-v$NODE-darwin-x64.tar.gz" $NODE_x64 "$tools/node"; fi
  export PATH="$tools/node/bin:$PATH"
fi
if ! pod --version >/dev/null 2>&1; then
  command -v brew >/dev/null || { echo "ios-build: CocoaPods is missing, and there is no Homebrew to install it with" >&2; exit 1; }
  HOMEBREW_NO_AUTO_UPDATE=1 brew install cocoapods
fi
echo "ios-build: $(go version), node $(node --version), CocoaPods $(pod --version)"

bash scripts/core.sh ios
npm ci --no-audit --no-fund
CI=1 npx expo prebuild --platform ios --no-install --clean
(cd ios && pod install)

build=(-quiet -workspace ios/Agenity.xcworkspace -scheme Agenity -configuration Release -derivedDataPath ios/build -sdk $sdk SKIP_BUNDLING_METRO_IP=1)
rm -rf out; mkdir out
if [ $sdk = iphonesimulator ]; then
  # Signed with "-", which needs no account: without any signature the simulator has no keychain for the app.
  xcodebuild build "${build[@]}" -destination 'generic/platform=iOS Simulator' ARCHS="$(uname -m)" ONLY_ACTIVE_ARCH=NO CODE_SIGN_IDENTITY=- CODE_SIGN_STYLE=Manual DEVELOPMENT_TEAM=
  ditto "$(cd ios/build/Build/Products/Release-iphonesimulator/Agenity.app && pwd -P)" out/Agenity.app
  app=out/Agenity.app
else
  xcodebuild build "${build[@]}" -destination 'generic/platform=iOS' CODE_SIGNING_ALLOWED=NO
  mkdir out/Payload
  ditto "$(cd ios/build/Build/Products/Release-iphoneos/Agenity.app && pwd -P)" out/Payload/Agenity.app
  app=out/Payload/Agenity.app
fi
id=$(plutil -extract CFBundleIdentifier raw -o - $app/Info.plist)
[ "$id" = org.agenity.app ] || { echo "ios-build: the app calls itself $id" >&2; exit 1; }
number=$(plutil -extract CFBundleVersion raw -o - $app/Info.plist)
[ "$number" = "$IOS_BUILD_NUMBER" ] || { echo "ios-build: the app has the number $number, not $IOS_BUILD_NUMBER" >&2; exit 1; }
echo "ios-build: version $(plutil -extract CFBundleShortVersionString raw -o - $app/Info.plist), number $number"
for text in NSMicrophoneUsageDescription NSSpeechRecognitionUsageDescription NSCameraUsageDescription NSFaceIDUsageDescription NSLocalNetworkUsageDescription; do
  # iOS ends an app that uses one of these without a text that says what for
  { said=$(plutil -extract $text raw -o - $app/Info.plist) && [ -n "$said" ]; } || { echo "ios-build: $text is missing in the app" >&2; exit 1; }
done
if [ $sdk = iphoneos ]; then (cd out && ditto -c -k --keepParent Payload Agenity.ipa && rm -rf Payload); fi
du -sh out/*
