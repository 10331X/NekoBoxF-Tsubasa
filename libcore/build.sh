#!/bin/bash

source ./env_java.sh || true
source ../buildScript/init/env_ndk.sh

BUILD=".build"

rm -rf $BUILD/android \
  $BUILD/java \
  $BUILD/javac-output \
  $BUILD/src

if [ -z "$GOPATH" ]; then
  GOPATH=$(go env GOPATH)
fi

# Go 1.27 needs the x/net HTTP/2 implementation for the pinned V2Ray transports.
export GOBIND=gobind-matsuri
mkdir -p "$BUILD" || exit 1
python3 ../buildScript/tsubasa/android_build.py \
  "$GOPATH"/bin/gomobile-matsuri bind -o "$PWD/libcore.aar" -v -androidapi 21 -cache "$(realpath "$BUILD")" -trimpath -ldflags='-s -w -extldflags=-Wl,--no-undefined' -tags='with_conntrack,with_gvisor,with_quic,with_wireguard,with_utls,with_clash_api,http2legacy' . || exit 1
rm -r libcore-sources.jar

proj=../app/libs
mkdir -p $proj
cp -f libcore.aar $proj
echo ">> install $(realpath $proj)/libcore.aar"
