#!/usr/bin/env bash
# Этап 2: gl4es (MIT) — трансляция OpenGL 2.x/1.x в GLES2. Хорошо собирается NDK-тулчейном.
set -euo pipefail
source "$(dirname "$0")/../common.sh"
ensure_image

in_container "" "" -- "
  mkdir -p /homecraft/build && cd /homecraft/build
  [ -d gl4es ] || git clone --depth 1 --branch v1.1.4 https://github.com/ptitSeb/gl4es.git
  cd gl4es && mkdir -p build && cd build
  cmake .. -DCMAKE_TOOLCHAIN_FILE=\$NDK/build/cmake/android.toolchain.cmake \
    -DANDROID_ABI=\$ABI -DANDROID_PLATFORM=android-26 \
    -DCMAKE_BUILD_TYPE=Release -DNOX11=ON -DNOEGL=OFF -DNOTEXIMAGE=OFF \
    && make -j\$(nproc)"

mkdir -p "$OUT/gl4es"
in_container "" "" -- "cp /homecraft/build/gl4es/build/libGL.so /homecraft/native/out/gl4es/libGL_${ABI}.so"
echo "[gl4es] артефакт: native/out/gl4es/libGL_${ABI}.so"
