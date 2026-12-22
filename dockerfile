# syntax=docker/dockerfile:1.6

FROM --platform=$BUILDPLATFORM golang:1.27.4-bookworm AS builder

ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT
ARG VOSK_VERSION=0.3.45
ARG COMMIT_SHA=unknown

ENV DEBIAN_FRONTEND=noninteractive \
    CGO_ENABLED=1

RUN set -eux; \ 
    apt-get update; \ 
    apt-get install -y --no-install-recommends \ 
        build-essential \ 
        ca-certificates \ 
        cmake \ 
        curl \ 
        git \ 
        libasound2-dev \ 
        libopus-dev \ 
        libopusfile-dev \ 
        libsox-dev \ 
        libsodium-dev \ 
        pkg-config \ 
        unzip \ 
        wget \ 
        gcc-aarch64-linux-gnu \ 
        g++-aarch64-linux-gnu \ 
        gcc-arm-linux-gnueabihf \ 
        g++-arm-linux-gnueabihf; \ 
    if [ "${TARGETARCH}" = "arm64" ]; then \ 
        dpkg --add-architecture arm64; \ 
        apt-get update; \ 
        apt-get install -y --no-install-recommends \ 
            libasound2-dev:arm64 \ 
            libopus-dev:arm64 \ 
            libopusfile-dev:arm64 \ 
            libsox-dev:arm64 \ 
            libsodium-dev:arm64; \ 
    elif [ "${TARGETARCH}" = "arm" ]; then \ 
        dpkg --add-architecture armhf; \ 
        apt-get update; \ 
        apt-get install -y --no-install-recommends \ 
            libasound2-dev:armhf \ 
            libopus-dev:armhf \ 
            libopusfile-dev:armhf \ 
            libsox-dev:armhf \ 
            libsodium-dev:armhf; \ 
    fi; \ 
    rm -rf /var/lib/apt/lists/*

WORKDIR /src

COPY chipper/go.mod chipper/go.sum ./chipper/
# the whisper.cpp Go bindings are vendored locally (go.mod has a replace directive),
# so they must exist before "go mod download" runs
COPY whisper-go-bindings ./whisper-go-bindings/

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd chipper && go mod download

COPY . .

RUN find . -type f -name '*.sh' -exec sed -i 's/\r$//' {} +

RUN set -eux; \
    case "${TARGETARCH}" in \
        amd64) VOSK_PKG="vosk-linux-x86_64-${VOSK_VERSION}.zip" ;; \
        arm64) VOSK_PKG="vosk-linux-aarch64-${VOSK_VERSION}.zip" ;; \
        arm) VOSK_PKG="vosk-linux-armv7l-${VOSK_VERSION}.zip" ;; \
        *) echo "Unsupported architecture: ${TARGETARCH}" >&2; exit 1 ;; \
    esac; \
    mkdir -p /opt/vosk; \
    curl -fsSL -o /tmp/vosk.zip "https://github.com/alphacep/vosk-api/releases/download/v${VOSK_VERSION}/${VOSK_PKG}"; \
    unzip /tmp/vosk.zip -d /tmp; \
    VOSK_DIR="$(find /tmp -maxdepth 1 -type d -name 'vosk*' | head -n1)"; \
    mv "${VOSK_DIR}" /opt/vosk/libvosk; \
    rm -rf /tmp/vosk.zip /tmp/vosk-*

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    set -eux; \
    BUILD_COMMIT="${COMMIT_SHA}"; \
    if [ "${BUILD_COMMIT}" = "unknown" ] || [ -z "${BUILD_COMMIT}" ]; then \
        BUILD_COMMIT=$(git rev-parse --short HEAD || echo "dev"); \
    fi; \
    GOOS_VALUE="${TARGETOS}"; \
    GOARCH_VALUE="${TARGETARCH}"; \
    if [ -z "${GOOS_VALUE}" ]; then \
        GOOS_VALUE=$(go env GOOS); \
    fi; \
    if [ -z "${GOARCH_VALUE}" ]; then \
        GOARCH_VALUE=$(go env GOARCH); \
    fi; \
    if [ "${TARGETARCH}" = "arm" ]; then \
        GOARM_VALUE="${TARGETVARIANT#v}"; \
        if [ -z "${GOARM_VALUE}" ]; then GOARM_VALUE=7; fi; \
        export GOARM=${GOARM_VALUE}; \
    fi; \
    mkdir -p /build; \
    cd /src/chipper; \
    CC_VALUE=""; \
    CXX_VALUE=""; \
    if [ "${GOARCH_VALUE}" = "arm64" ]; then \
        CC_VALUE="aarch64-linux-gnu-gcc"; \
        CXX_VALUE="aarch64-linux-gnu-g++"; \
    elif [ "${GOARCH_VALUE}" = "arm" ]; then \
        CC_VALUE="arm-linux-gnueabihf-gcc"; \
        CXX_VALUE="arm-linux-gnueabihf-g++"; \
    fi; \
    if [ -n "${CC_VALUE}" ]; then \
        export CC=${CC_VALUE}; \
    fi; \
    if [ -n "${CXX_VALUE}" ]; then \
        export CXX=${CXX_VALUE}; \
    fi; \
    LIB_DIR="/usr/lib/x86_64-linux-gnu"; \
    if [ "${GOARCH_VALUE}" = "arm64" ]; then \
        LIB_DIR="/usr/lib/aarch64-linux-gnu"; \
    elif [ "${GOARCH_VALUE}" = "arm" ]; then \
        LIB_DIR="/usr/lib/arm-linux-gnueabihf"; \
    fi; \
    export PKG_CONFIG_PATH="${LIB_DIR}/pkgconfig"; \
    export PKG_CONFIG_LIBDIR="${PKG_CONFIG_PATH}"; \
    export CGO_CFLAGS="-I/opt/vosk/libvosk"; \
    export CGO_LDFLAGS="-L/opt/vosk/libvosk -L${LIB_DIR} -lvosk -lopus -lopusfile -lsodium -lasound -ldl -lpthread"; \
    GOOS=${GOOS_VALUE} GOARCH=${GOARCH_VALUE} \
    go build -tags "nolibopusfile" -ldflags "-s -w -X github.com/kercre123/wire-pod/chipper/pkg/vars.CommitSHA=${BUILD_COMMIT}" \
        -o /build/chipper-vosk ./cmd/vosk; \
    echo "Building whisper.cpp (static, pinned commit)..."; \
    git clone https://github.com/ggml-org/whisper.cpp.git /src/whisper.cpp; \
    cd /src/whisper.cpp; \
    git checkout 7fd6fa809749078aa00edf945e959c898f2bd1af; \
    rm -rf build; \
    GGML_ARCH_FLAGS=""; \
    if [ "${GOARCH_VALUE}" = "arm64" ]; then \
        # ggml's -mcpu=native probing fails inside container VMs, leaving \
        # NEON intrinsics compiled without dotprod/i8mm target flags \
        # ("target specific option mismatch"). Set the arch explicitly; \
        # armv8.2-a+dotprod+i8mm covers Apple Silicon and modern server ARM. \
        GGML_ARCH_FLAGS="-DGGML_NATIVE=OFF -DGGML_CPU_ARM_ARCH=armv8.2-a+dotprod+i8mm"; \
    fi; \
    # The pinned whisper.cpp only sets POSITION_INDEPENDENT_CODE when building
    # shared libs; with static libs the .a files are non-PIC and the Go/cgo
    # external linker (PIE output) fails with R_X86_64_PC32 relocation errors.
    # Enable PIC globally so the static libs link into either PIE or non-PIE.
    cmake -B build -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF -DCMAKE_POSITION_INDEPENDENT_CODE=ON -DGGML_OPENMP=OFF -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_EXAMPLES=OFF ${GGML_ARCH_FLAGS}; \
    cmake --build build --config Release -j"$(nproc)"; \
    cd /src/chipper; \
    echo "Building chipper with whisper.cpp STT..."; \
    CGO_CFLAGS="-I/src/whisper.cpp -I/src/whisper.cpp/include -I/src/whisper.cpp/ggml/include" \
    CGO_LDFLAGS="-L/src/whisper.cpp/build -L/src/whisper.cpp/build/src -L/src/whisper.cpp/build/ggml/src" \
    GOOS=${GOOS_VALUE} GOARCH=${GOARCH_VALUE} \
    go build -tags "nolibopusfile" -ldflags "-s -w -X github.com/kercre123/wire-pod/chipper/pkg/vars.CommitSHA=${BUILD_COMMIT}" \
        -o /build/chipper-whisper ./cmd/experimental/whisper.cpp; \
    echo "${BUILD_COMMIT}" >/build/.wirepod-version


FROM ubuntu:22.04 AS runtime

ARG COMMIT_SHA=unknown

ENV DEBIAN_FRONTEND=noninteractive \
    WIREPOD_DATA_DIR=/data \
    LD_LIBRARY_PATH=/opt/vosk/libvosk

RUN apt-get update \ 
    && apt-get install -y --no-install-recommends \ 
        avahi-daemon \ 
        avahi-utils \ 
        bash \ 
        ca-certificates \ 
        curl \ 
        git \ 
        iproute2 \ 
        libasound2 \ 
        libatomic1 \ 
        libopus0 \ 
        libopusfile0 \ 
        libsodium23 \ 
        libsox3 \ 
        tzdata \ 
        unzip \ 
        wget \ 
    && rm -rf /var/lib/apt/lists/*

WORKDIR /opt/wire-pod

COPY --from=builder /opt/vosk/libvosk /opt/vosk/libvosk
COPY --from=builder /src /opt/wire-pod
COPY --from=builder /build/chipper-vosk /opt/wire-pod/bin/chipper-vosk
COPY --from=builder /build/chipper-whisper /opt/wire-pod/bin/chipper-whisper
COPY --from=builder /build/.wirepod-version /opt/wire-pod/.wirepod-version

RUN chmod +x \
        /opt/wire-pod/setup.sh \
        /opt/wire-pod/update.sh \
        /opt/wire-pod/chipper/start.sh \
        /opt/wire-pod/docker/entrypoint.sh \
        /opt/wire-pod/docker/start-chipper.sh

VOLUME ["/data"]

EXPOSE 80 443 8080 8084

LABEL org.opencontainers.image.revision="${COMMIT_SHA}"

ENTRYPOINT ["/opt/wire-pod/docker/entrypoint.sh"]
CMD ["/opt/wire-pod/docker/start-chipper.sh"]
