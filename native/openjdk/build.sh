#!/usr/bin/env bash
# Этап 1: OpenJDK 21 (или Temurin 21) под Android arm64 через NDK r27.
# Артефакт: out/openjdk/jre.tar.gz → files/jre в приложении. Проверка: java -version.
#
# Статус: BLOCKED в среде агента (нет Docker). Скрипт написан по документированной
# процедуре кросс-компиляции OpenJDK (doc/building.html), но не прогонялся.
# План Б ТЗ: Eclipse Temurin mobile-сборки, если upstream OpenJDK потребует слишком
# много андроидных патчей (см. patches/ ниже).
set -euo pipefail
source "$(dirname "$0")/../common.sh"
ensure_image

JDK_SRC_VER=21.0.5
JDK_TAG=jdk-21.0.5+11
SRC="$WORK/openjdk"

# 1. Исходники
[ -d "$SRC" ] || in_container "" "" -- "
  curl -sSL -o /tmp/jdk.tar.gz https://github.com/adoptium/temurin21-binaries/releases/download/${JDK_TAG}/OpenJDK21U-sources_${JDK_SRC_VER}.tar.gz \
  && mkdir -p /homecraft/build/openjdk \
  && tar xzf /tmp/jdk.tar.gz -C /homecraft/build/openjdk --strip-components=1"

# 2. Андроидные патчи: bionic не имеет of /proc self-фич, используемых в hotspot,
#    отсутствие pthread_getname_np семантики, путей /etc и т.п. Минимальный набор.
#    Каждый патч — отдельный файл, чтобы падение было точным и читаемым.
in_container "" "" -- "
  cd /homecraft/build/openjdk && for p in /homecraft/native/openjdk/patches/*.patch; do
    patch -p1 --forward < \$p || { echo \"ПАТЧ НЕ ПРИМЕНИЛСЯ: \$p\"; exit 1; }; done"

# 3. Configure + build ( кросс-сборка, цели aarch64 android )
in_container "" "" -- "
  cd /homecraft/build/openjdk && mkdir -p build-android-arm64 && cd build-android-arm64 && \
  bash ../configure \
    --openjdk-target=aarch64-linux-android26 \
    --with-toolchain-type=clang \
    --with-jvm-variants=server \
    --with-debug-level=release \
    --disable-warnings-as-errors \
    --with-jvm-features=zgc \
    --enable-headless-graphics \
    --with-extra-cflags='-D__ANDROID_API__=26 -fPIC' \
    --with-extra-cxxflags='-D__ANDROID_API__=26 -fPIC' \
    --with-extra-ldflags='-llog' \
  && make images JOBS=\$(nproc)"

# 4. Упаковка jimage → jre.tar.gz с java -version smoke-тестом (qemu не нужен:
#    проверка на устройстве на Этапе 1, внутри контейнера только структура)
in_container "" "" -- "
  cd /homecraft/build/openjdk/build-android-arm64/images && \
  tar czf /homecraft/native/out/openjdk/jre.tar.gz jdk && \
  ls -la /homecraft/native/out/openjdk/"

echo "[openjdk] артефакт: native/out/openjdk/jre.tar.gz"
echo "[openjdk] проверка Этапа 1 (java -version) выполняется на устройстве после установки в files/jre"
