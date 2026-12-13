FROM ubuntu:22.04

ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends \
        build-essential autoconf automake libtool pkg-config cmake ninja-build git curl unzip zip \
        python3 python3-dev file openjdk-17-jdk-headless clang lld ccache \
        libx11-dev libxrandr-dev libxi-dev libxcursor-dev libwayland-dev \
        libasound2-dev libpulse-dev meson \
    && rm -rf /var/lib/apt/lists/*

# NDK r27 — фиксированная версия для воспроизводимости
RUN curl -sSL -o /tmp/ndk.zip \
      https://dl.google.com/android/repository/android-ndk-r27-linux.zip \
    && unzip -q /tmp/ndk.zip -d /opt \
    && mv /opt/android-ndk-r27 /opt/android-ndk-r27 \
    && rm /tmp/ndk.zip
ENV ANDROID_NDK_HOME=/opt/android-ndk-r27
ENV NDK=/opt/android-ndk-r27
ENV PATH=/opt/android-ndk-r27/toolchains/llvm/prebuilt/linux-x86_64/bin:$PATH
