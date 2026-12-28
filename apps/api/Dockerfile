FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS golang

FROM golang AS go-tools
ARG TARGETARCH
ENV CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build <<'EOF'
set -eu
export GOFLAGS='-trimpath -ldflags=-s'
mkdir -p /tools
# Build buf and protoc-gen-doc with patched transitive Go dependencies.
mkdir /tmp/build-buf && (
  cd /tmp/build-buf
  go mod init build-buf
  go get -tool github.com/bufbuild/buf/cmd/buf@v1.76.0
  go get golang.org/x/net@v0.65.0
  go build -o /tools/buf github.com/bufbuild/buf/cmd/buf
)
mkdir /tmp/build-doc && (
  cd /tmp/build-doc
  go mod init build-doc
  go get -tool github.com/pseudomuto/protoc-gen-doc/cmd/protoc-gen-doc@v1.5.1
  go get golang.org/x/crypto@v0.61.0 \
         google.golang.org/protobuf@v1.36.12 \
         github.com/golang/protobuf@v1.5.4 \
         github.com/gogo/protobuf@v1.3.2
  go build -o /tools/protoc-gen-doc github.com/pseudomuto/protoc-gen-doc/cmd/protoc-gen-doc
)
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
go install connectrpc.com/connect/cmd/protoc-gen-connect-go@v1.21.1
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2
find /go/bin -type f -exec cp {} /tools/ \;
# go mod tidy needs the standard library sources but not the compiler toolchain.
go build -o /tools/go cmd/go
cd /usr/local/go/src
rm -rf cmd
find . -name '*_test.go' -delete
find . -type d -name testdata -prune -exec rm -rf {} +
EOF

FROM golang AS build
WORKDIR /usr/src/app
COPY go.work go.work.sum ./
COPY apps/api/go.mod apps/api/go.sum apps/api/*.go ./apps/api/
COPY apps/api/internal ./apps/api/internal
COPY apps/api/pkg ./apps/api/pkg
COPY packages/proto/go.mod packages/proto/go.sum ./packages/proto/
COPY packages/proto/gen/go ./packages/proto/gen/go
ARG TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build -trimpath -ldflags=-s -o /api ./apps/api

FROM --platform=$BUILDPLATFORM node:26-bookworm-slim@sha256:91800df00693b328158b9ed5ed77eb28d63afdba500fed37789eed57dc17e214 AS js-tools
# Pure-JS pnpm 10 runs on Bookworm's Node 18 across all six API architectures;
# strip its bundled node-gyp payload (unused for pure JS/TS SDK installs).
RUN npm install --global --prefix /tools --ignore-scripts --omit=optional --no-audit --no-fund \
    pnpm@10.34.10 @bufbuild/protoc-gen-es@1.10.1 @connectrpc/protoc-gen-connect-es@1.7.0 \
    && rm -rf /tools/lib/node_modules/pnpm/dist/node_modules /tools/lib/node_modules/pnpm/dist/node-gyp-bin

# Upstream C# and JS binaries do not cover the full API release matrix.
FROM --platform=$BUILDPLATFORM rust:1.100-bookworm@sha256:ee8a3230f0354f37138a93947f3e75893448215e160623e125340aa2da114b1d AS native-tools
ADD --checksum=sha256:8e91230f428e83d062a958e95950599e07fe60b7f13aec288215bf9423936290 https://codeload.github.com/grpc/grpc/tar.gz/refs/tags/v1.60.2 /grpc.tar.gz
ADD --checksum=sha256:35bca1729532b0a77280bf28ab5937438e3dcccd6b31a282d9ae84c896b6f6e3 https://codeload.github.com/protocolbuffers/protobuf-javascript/tar.gz/refs/tags/v3.21.2 /js.tar.gz
# Bookworm's libprotoc-dev omits internal headers used by the JS generator.
ADD --checksum=sha256:22fdaf641b31655d4b2297f9981fa5203b2866f8332d3c6333f6b0107bb320de https://codeload.github.com/protocolbuffers/protobuf/tar.gz/refs/tags/v21.12 /protobuf.tar.gz
ARG TARGETARCH
RUN <<'EOF'
set -eu
case "$TARGETARCH" in
  amd64)   arch=amd64;   rust=x86_64-unknown-linux-gnu ;;
  arm64)   arch=arm64;   rust=aarch64-unknown-linux-gnu ;;
  arm)     arch=armhf;   rust=armv7-unknown-linux-gnueabihf ;;
  386)     arch=i386;    rust=i686-unknown-linux-gnu ;;
  ppc64le) arch=ppc64el; rust=powerpc64le-unknown-linux-gnu ;;
  s390x)   arch=s390x;   rust=s390x-unknown-linux-gnu ;;
  *) exit 1 ;;
esac
gnu=$(echo "$rust" | sed 's/-unknown-/-/; s/^armv7-/arm-/')
compiler=
if [ "$arch" != "$(dpkg --print-architecture)" ]; then
  dpkg --add-architecture "$arch"
  compiler="g++-$(echo "$gnu" | tr _ -)"
  rustup target add "$rust"
fi
apt-get update
apt-get install -y --no-install-recommends $compiler libabsl-dev
# Extract the target libraries without requiring the build host and target to share a libc revision.
(cd /tmp && apt-get download libprotoc-dev:"$arch"=3.21.12-3+deb12u1 libprotobuf-dev:"$arch"=3.21.12-3+deb12u1 zlib1g-dev:"$arch")
for deb in /tmp/*.deb; do dpkg-deb -x "$deb" /target-libs; done
set -- /target-libs/usr/lib/*/libprotoc.a /target-libs/usr/lib/*/libprotobuf.a /target-libs/usr/lib/*/libz.a
mkdir -p /tools/bin
tar xzf /grpc.tar.gz
tar xzf /js.tar.gz
tar xzf /protobuf.tar.gz protobuf-21.12/src
cd /grpc-1.60.2
# Protobuf 22 shortened csharp_names.h to names.h without changing these APIs.
ln -s csharp_names.h /protobuf-21.12/src/google/protobuf/compiler/csharp/names.h
"$gnu-g++" -std=c++17 -O2 -s -I. -Iinclude -I/protobuf-21.12/src src/compiler/csharp_generator.cc src/compiler/csharp_plugin.cc src/compiler/proto_parser_helper.cc "$@" -o /tools/bin/grpc_csharp_plugin
ln -s grpc_csharp_plugin /tools/bin/protoc-gen-grpc
cd /protobuf-javascript-3.21.2
# The plugin protocol requires canonical paths; upstream emits ./order_pb.js.
sed -i 's|options.output_dir + "/" +|(options.output_dir == "." ? "" : options.output_dir + "/") +|g' generator/js_generator.cc
"$gnu-g++" -std=c++17 -O2 -s -I. -I/protobuf-21.12/src generator/*.cc "$@" -o /tools/bin/protoc-gen-js
printf 'export RUSTFLAGS="-C linker=%s-gcc" TARGET="%s"\n' "$gnu" "$rust" >/target
EOF
RUN --mount=type=cache,target=/usr/local/cargo/registry <<'EOF'
set -eu
. /target
export CARGO_TARGET_DIR=/build CARGO_PROFILE_RELEASE_STRIP=true PATH="/tools/bin:$PATH"
cargo install --locked --root /tools --target "$TARGET" protoc-gen-prost@0.5.0 protoc-gen-tonic@0.5.0
EOF

# This Bookworm slim manifest includes s390x as well as the other five API targets.
FROM debian:bookworm-slim@sha256:7b140f374b289a7c2befc338f42ebe6441b7ea838a042bbd5acbfca6ec875818
WORKDIR /usr/src/app
ARG DEBIAN_FRONTEND=noninteractive
# Keep the two man pages registered by update-alternatives on the slim image.
RUN printf 'path-include /usr/share/man/man1/%s.1.gz\n' more node nodejs >> /etc/dpkg/dpkg.cfg.d/docker \
    && update-alternatives --remove pager /bin/more \
    && apt-get update && apt-get upgrade -y --no-install-recommends \
    && apt-get install -y --no-install-recommends ca-certificates git wget nodejs \
       protobuf-compiler=3.21.12-3+deb12u1 protobuf-compiler-grpc-java-plugin=1.41.3+ds-1 \
    && rm -rf /var/lib/apt/lists/* \
    && ln -s /usr/bin/grpc_java_plugin /usr/local/bin/protoc-gen-grpc-java
COPY --from=go-tools /tools/ /usr/local/bin/
COPY --from=go-tools /usr/local/go/src/ /usr/local/go/src/
COPY --from=js-tools /tools/ /usr/local/
COPY --from=native-tools /tools/bin/ /usr/local/bin/
ENV GOROOT=/usr/local/go
RUN <<'EOF'
set -eu
mkdir -p /usr/local/share/hasir
manifest=/usr/local/share/hasir/plugin-checksums.json
printf '{' >"$manifest"
separator=''
while read -r binary version; do
  path=$(command -v "$binary")
  sum=$(sha256sum "$path")
  printf '%s\n  "%s":{"sha256":"%s","version":"%s"}' "$separator" "$binary" "${sum%% *}" "$version" >>"$manifest"
  separator=,
done <<'VERSIONS'
buf 1.76.0
protoc 3.21.12
protoc-gen-go 1.36.12
protoc-gen-connect-go 1.21.1
protoc-gen-go-grpc 1.6.2
protoc-gen-doc 1.5.1
protoc-gen-es 1.10.1
protoc-gen-connect-es 1.7.0
protoc-gen-js 3.21.2
protoc-gen-prost 0.5.0
protoc-gen-tonic 0.5.0
protoc-gen-grpc-java 1.41.3
grpc_csharp_plugin 1.60.2
protoc-gen-grpc 1.60.2
pnpm 10.34.10
VERSIONS
printf '\n}\n' >>"$manifest"
useradd --uid 10001 --create-home hasir
install -d -o hasir -g hasir /data/buf-cache /data/repos /data/sdk /data/ssh cache sdk
ln -s /data/repos repos
EOF
COPY --from=build /api .
COPY apps/api/migrations ./migrations
USER 10001:10001

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s \
  CMD wget -q --spider "http://127.0.0.1:${PORT:-8080}/healthz" || exit 1

ENTRYPOINT ["/usr/src/app/api"]
