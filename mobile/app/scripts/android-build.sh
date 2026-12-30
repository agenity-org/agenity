#!/bin/bash
# android-build.sh: the app for Android phones as out/Agenity.apk, signed with the key of a trial that
# everybody has. A release signs it anew with its own key (.github/workflows/release.yml).
# It needs Go, Node 22, Java 17 and the Android kit with an NDK. ANDROID_ABI=x86_64 is for an emulator on a PC.
set -euo pipefail
cd "$(dirname "$0")/.."
abi=${ANDROID_ABI:-arm64-v8a}
case $abi in arm64-v8a) go=android/arm64 ;; x86_64) go=android/amd64 ;; *) echo "android-build: ANDROID_ABI is arm64-v8a or x86_64" >&2; exit 2 ;; esac
[ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --no-audit --no-fund
ANDROID_TARGETS=$go bash scripts/core.sh android
CI=1 npx expo prebuild --platform android --no-install
(cd android && ./gradlew assembleRelease "-PreactNativeArchitectures=$abi" --console=plain)
mkdir -p out
cp android/app/build/outputs/apk/release/app-release.apk out/Agenity.apk
ls -l out/Agenity.apk
