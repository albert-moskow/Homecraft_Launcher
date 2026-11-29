#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/android"

# JDK 17 обязателен для Android Gradle Plugin 8.x; JAVA_HOME можно переопределить.
export JAVA_HOME=${JAVA_HOME:-$(/usr/libexec/java_home -v 17)}
export ANDROID_HOME=${ANDROID_HOME:-/opt/homebrew/share/android-commandlinetools}

./gradlew --no-daemon assembleRelease

OUT=../dist/android
mkdir -p "$OUT"
cp app/build/outputs/apk/release/app-release.apk "$OUT/Homecraft.apk"
shasum -a 256 "$OUT/Homecraft.apk" > "$OUT/Homecraft.apk.sha256"
echo "Created $OUT/Homecraft.apk"
cat "$OUT/Homecraft.apk.sha256"
