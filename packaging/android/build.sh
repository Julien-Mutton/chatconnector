#!/usr/bin/env bash
# build.sh <version> <output.apk> <processor...>   processors: arm64 amd64
# Signs with $KEYSTORE and $KEYSTORE_PASSWORD. Without them it makes a debuggable app for tests, signed with a throwaway key.
set -euo pipefail
version=$1 out=$(realpath -m "$2"); shift 2
root=$(cd "$(dirname "$0")/../.." && pwd) here=$(cd "$(dirname "$0")" && pwd)
tools=$(ls -d "$ANDROID_HOME"/build-tools/*/ | sort -V | tail -1)
platform=$(ls -d "$ANDROID_HOME"/platforms/android-3[4-9] | sort -V | tail -1)/android.jar
clang=$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64/bin
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
mkdir -p "$work"/{res,gen,classes,apk}

for arch in "$@"; do
  case $arch in arm64) abi=arm64-v8a cc=aarch64 ;; amd64) abi=x86_64 cc=x86_64 ;; esac
  mkdir -p "$work/apk/lib/$abi"
  (cd "$root" && CGO_ENABLED=1 GOOS=android GOARCH=$arch CC=$clang/$cc-linux-android26-clang go build -tags sqlite_fts5 -trimpath \
    -ldflags "-s -w -X main.version=$version -extldflags=-Wl,-z,max-page-size=16384" -o "$work/apk/lib/$abi/libchatconnector.so" .)
  "$root/packaging/whisper.sh" android "$arch" "$work/apk/lib/$abi/libwhisper.so"
done

debug=()
if [ -z "${KEYSTORE:-}" ]; then
  debug=(--debug-mode) KEYSTORE=$work/test.p12 KEYSTORE_PASSWORD=throwaway
  keytool -genkeypair -keystore "$KEYSTORE" -storetype PKCS12 -storepass "$KEYSTORE_PASSWORD" -alias chatconnector -keyalg RSA -keysize 2048 -validity 100 -dname CN=test 2>/dev/null
fi
export KEYSTORE_PASSWORD
IFS=. read -r major minor patch <<<"$(grep -oE '[0-9]+\.[0-9]+\.[0-9]+' <<<"$version" || echo 0.0.1)"

cp -r "$here/res/." "$work/res"
"$tools/aapt2" compile --dir "$work/res" -o "$work/res.zip"
"$tools/aapt2" link "${debug[@]}" -I "$platform" --manifest "$here/AndroidManifest.xml" --java "$work/gen" \
  --version-code $((major * 10000 + minor * 100 + patch)) --version-name "$version" -o "$work/app.apk" "$work/res.zip"
javac -nowarn --release 11 -cp "$platform" -d "$work/classes" $(find "$here/java" "$work/gen" -name '*.java')
"$tools/d8" --release --min-api 26 --lib "$platform" --output "$work/apk" $(find "$work/classes" -name '*.class')
(cd "$work/apk" && zip -qr "$work/app.apk" classes.dex lib)
"$tools/zipalign" -f -P 16 4 "$work/app.apk" "$work/aligned.apk"
"$tools/apksigner" sign --ks "$KEYSTORE" --ks-pass env:KEYSTORE_PASSWORD --out "$out" "$work/aligned.apk"
"$tools/apksigner" verify "$out"
rm -f "$out.idsig"; ls -lh "$out"
