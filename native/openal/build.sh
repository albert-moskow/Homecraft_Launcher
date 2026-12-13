#!/usr/bin/env bash
# Этап 6: OpenAL Soft (LGPL-2.1) — звук; апстрим официально поддерживает Android-сборку.
set -euo pipefail
source "$(dirname "$0")/../common.sh"
ensure_image

in_container "" "" -- "
  mkdir -p /homecraft/build && cd /homecraft/build
  [ -d openal-soft ] || git clone --depth 1 --branch 1.23.1 https://github.com/kcat/openal-soft.git
  cd openal-soft && mkdir -p build && cd build
  cmake .. -DCMAKE_TOOLCHAIN_FILE=\$NDK/build/cmake/android.toolchain.cmake \
    -DANDROID_ABI=\$ABI -DANDROID_PLATFORM=android-26 \
    -DCMAKE_BUILD_TYPE=Release -DLIBTYPE=SHARED \
    -DALSOFT_EXAMPLES=OFF -DALSOFT_UTILS=OFF -DALSOFT_TESTS=OFF \
    && make -j\$(nproc)"

mkdir -p "$OUT/openal"
in_container "" "" -- "cp /homecraft/build/openal-soft/build/libopenal.so /homecraft/native/out/openal/libopenal_${ABI}.so"
echo "[openal] артефакт: native/out/openal/libopenal_${ABI}.so"
