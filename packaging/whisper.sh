#!/usr/bin/env bash
# whisper.sh <linux|windows|darwin|android> <amd64|arm64> <output>   Builds the program that turns voice messages into text.
set -euo pipefail
system=$1 arch=$2 out=$(cd "$(dirname "$3")" && pwd)/$(basename "$3")
commit=c331e9ca30b539cb5104150cabd654b6d6cd011c
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
git -C "$work" init -q
git -C "$work" fetch -q --depth 1 https://github.com/ggml-org/whisper.cpp "$commit"
git -C "$work" checkout -q FETCH_HEAD

options=(-DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF -DGGML_NATIVE=OFF -DGGML_OPENMP=OFF -DGGML_METAL=OFF -DGGML_BLAS=OFF -DGGML_ACCELERATE=OFF
  -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_SERVER=OFF -DWHISPER_SDL2=OFF)
[ "$arch" = amd64 ] && options+=(-DGGML_AVX2=ON -DGGML_FMA=ON -DGGML_F16C=ON -DGGML_BMI2=ON) cpu=x86_64 # speech.go checks for AVX2
[ "$arch" = arm64 ] && options+=(-DGGML_CPU_ARM_ARCH=armv8.2-a+dotprod) cpu=aarch64                      # and for this
static="-static -static-libgcc -static-libstdc++"
case $system-$arch in
  linux-amd64) options+=("-DCMAKE_EXE_LINKER_FLAGS=$static") ;;
  linux-arm64) options+=(-DCMAKE_SYSTEM_NAME=Linux -DCMAKE_SYSTEM_PROCESSOR=aarch64 -DCMAKE_C_COMPILER=aarch64-linux-gnu-gcc -DCMAKE_CXX_COMPILER=aarch64-linux-gnu-g++ "-DCMAKE_EXE_LINKER_FLAGS=$static") ;;
  windows-*) options+=(-DCMAKE_SYSTEM_NAME=Windows -DCMAKE_SYSTEM_PROCESSOR=x86_64 -DCMAKE_C_COMPILER=x86_64-w64-mingw32-gcc-posix -DCMAKE_CXX_COMPILER=x86_64-w64-mingw32-g++-posix
    -DCMAKE_C_FLAGS=-D_WIN32_WINNT=0x0A00 -DCMAKE_CXX_FLAGS=-D_WIN32_WINNT=0x0A00 "-DCMAKE_EXE_LINKER_FLAGS=$static") ;;
  darwin-*) options+=("-DCMAKE_OSX_ARCHITECTURES=${cpu/aarch64/arm64}" "-DCMAKE_SYSTEM_PROCESSOR=${cpu/aarch64/arm64}" -DCMAKE_SYSTEM_NAME=Darwin -DCMAKE_OSX_DEPLOYMENT_TARGET=12.0) ;;
  android-*) abi=arm64-v8a; [ "$arch" = amd64 ] && abi=x86_64
    options+=("-DCMAKE_TOOLCHAIN_FILE=$ANDROID_NDK_HOME/build/cmake/android.toolchain.cmake" "-DANDROID_ABI=$abi" -DANDROID_PLATFORM=android-26 -DANDROID_STL=c++_static
      "-DCMAKE_EXE_LINKER_FLAGS=-Wl,-z,max-page-size=16384") ;;
esac
cmake -S "$work" -B "$work/build" "${options[@]}" >"$work/log" 2>&1 || { tail -40 "$work/log"; exit 1; }
cmake --build "$work/build" -j --target whisper-cli >"$work/log" 2>&1 || { tail -40 "$work/log"; exit 1; }
program=$(find "$work/build/bin" -name 'whisper-cli*' -type f | head -1)
case $system in
  linux) "$([ "$arch" = arm64 ] && echo aarch64-linux-gnu-)strip" "$program" ;;
  windows) x86_64-w64-mingw32-strip "$program" ;;
  darwin) strip "$program" && codesign --force -s - "$program" ;;
  android) "$ANDROID_NDK_HOME"/toolchains/llvm/prebuilt/linux-x86_64/bin/llvm-strip "$program" ;;
esac
cp "$program" "$out"; ls -lh "$out"
