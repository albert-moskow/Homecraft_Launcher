#!/usr/bin/env bash
# Общая обвязка нативных сборок: Docker-контейнер + NDK r27 + пути.
# Все скрипты компонентов получают: $WORK, $NDK, $OUT, $ABIS.
set -euo pipefail

NATIVE_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
WORK="${NATIVE_ROOT}/build"          # исходники и сборка (gitignored)
OUT="${NATIVE_ROOT}/out"             # артефакты
ABIS="${ABIS:-arm64-v8a}"

NDK_VERSION=r27
IMAGE=homecraft-native:ndk27

mkdir -p "$WORK" "$OUT"

# Однократная подготовка образа: ubuntu 22.04 + NDK r27 + инструменты сборки
ensure_image() {
  if ! docker image inspect "$IMAGE" >/dev/null 2>&1; then
    docker build -t "$IMAGE" -f "${NATIVE_ROOT}/Dockerfile" "${NATIVE_ROOT}"
  fi
}

# ./in-container <src-dir> <abi> -- <команды>
in_container() {
  local src="$1"; local abi="$2"; shift 2; shift
  local triple
  case "$abi" in
    arm64-v8a) triple=aarch64-linux-android ;;
    armeabi-v7a) triple=armv7a-linux-androideabi ;;
  esac
  docker run --rm -t \
    -v "$NATIVE_ROOT:/homecraft" -w "/homecraft" \
    -e "TRIPLE=$triple" -e "ABI=$abi" -e "API=26" \
    "$IMAGE" bash -lc "$*"
}

ndk_root() { echo "/opt/android-ndk-r27"; }

echo "[common] work=$WORK out=$OUT abis=$ABIS"
