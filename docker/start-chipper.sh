#!/usr/bin/env bash
# Selects which prebuilt chipper binary to run based on STT_SERVICE,
# and makes sure the whisper model lives in the persistent data volume.
set -eu

APP_ROOT="/opt/wire-pod"
DATA_ROOT="${WIREPOD_DATA_DIR:-/data}"
STT="${STT_SERVICE:-vosk}"

mkdir -p "$DATA_ROOT/whisper.cpp/models"
ln -sfn "$DATA_ROOT/whisper.cpp" "$APP_ROOT/whisper.cpp"

if [[ "${STT}" == "whisper.cpp" ]]; then
    ln -sf "$APP_ROOT/bin/chipper-whisper" "$APP_ROOT/chipper/chipper"
    MODEL="${WHISPER_MODEL:-tiny}"
    export WHISPER_MODEL="${MODEL}"
    export STT_SERVICE="whisper.cpp"
    MODEL_PATH="$DATA_ROOT/whisper.cpp/models/ggml-${MODEL}.bin"
    if [[ ! -f "${MODEL_PATH}" ]]; then
        echo "start-chipper: downloading whisper model '${MODEL}' (one time)..."
        curl -fL --retry 3 -o "${MODEL_PATH}.tmp" \
            "https://huggingface.co/ggml-org/ggml-model-whisper/resolve/main/ggml-${MODEL}.bin"
        mv "${MODEL_PATH}.tmp" "${MODEL_PATH}"
    fi
else
    ln -sf "$APP_ROOT/bin/chipper-vosk" "$APP_ROOT/chipper/chipper"
    export STT_SERVICE="vosk"
fi

exec "$APP_ROOT/chipper/start.sh"