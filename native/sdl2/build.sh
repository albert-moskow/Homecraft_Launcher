#!/usr/bin/env bash
# Этап 6: SDL2 — геймпад и ввод (мост тач→мышь/клавиатура живёт в app, SDL даёт контуры устройств).
set -euo pipefail
source "$(dirname "$0")/../common.sh"
ensure_image

in_container "" "" -- "
  mkdir -p /homecraft/build && cd /homecraft/build
  [ -d SDL ] || git clone --depth 1 --branch release-2.30.7 https://github.com/libsdl-org/SDL.git
  cd SDL && mkdir -p build && cd build
  cmake .. -DCMAKE_TOOLCHAIN_FILE=\$NDK/build/cmake/android.toolchain.cmake \
    -DANDROID_ABI=\$ABI -DANDROID_PLATFORM=android-26 \
    -DCMAKE_BUILD_TYPE=Release -DSDL_SHARED=ON -DSDL_STATIC=OFF \
    -DSDL_AUDIO=ON -DSDL_HIDAPI=ON \
    && make -j\$(nproc)"

mkdir -p "$OUT/sdl2"
in_container "" "" -- "cp /homecraft/build/SDL/build/libSDL2.so /homecraft/native/out/sdl2/libSDL2_${ABI}.so"
echo "[sdl2] артефакт: native/out/sdl2/libSDL2_${ABI}.so"
