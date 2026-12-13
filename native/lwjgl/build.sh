#!/usr/bin/env bash
# Этап 2: LWJGL 3.3.x, пересборка для Android arm64.
# Апстрим LWJGL не поддерживает Android: платформа детектится через LWJGLUtil,
# нативные модули собираются в their own toolchains. Скрипт патчит build config
# и собирает core+opengl+stb из исходников против нашего libGL (gl4es) и libopenal.
set -euo pipefail
source "$(dirname "$0")/../common.sh"
ensure_image

in_container "" "" -- "
  mkdir -p /homecraft/build && cd /homecraft/build
  [ -d lwjgl3 ] || git clone --depth 1 --branch lwjgl3.3.6 https://github.com/LWJGL/lwjgl3.git
  cd lwjgl3
  # патч платформенного детекта: Android -> linux + свой загрузчик путей (см. patches/)
  for p in /homecraft/native/lwjgl/patches/*.patch; do patch -p1 --forward < \$p; done
  # сборка нативных модулей NDK-тулчейном
  cd bin
  ANT_OPTS='' ant -Dplatform.build=true \\
      -Djoml.excluded=true \\
      -Dcustom-messenger.mail=homecraft \\
      -Dorg.lwjgl.opengl.lib=libGL.so \\
      compile-native \\
      || { echo 'СБОРКА НЕ ПРОШЛА — см. PLAN.md Этап 2 план Б (ANGLE)'; exit 1; }
  cp bin/Release/lwjgl/*/*.so /homecraft/native/out/lwjgl/ 2>/dev/null || true"

echo "[lwjgl] артефакты: native/out/lwjgl/*.so (lwjgl, lwjgl_opengl, lwjgl_stb)"
echo "[lwjgl] Java-часть: gradle-модуль собирается в :app через локальный maven (см. lwjgl/patches/)"
