#!/bin/sh
set -eu

if [ "$#" -ne 2 ]; then
    echo "Usage: build.sh <upstream-git-repository> <new-output-directory>" >&2
    exit 2
fi

SOURCE_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
UPSTREAM=$(CDPATH= cd -- "$1" && pwd)
OUTPUT=$2
REVISION=d26fcb98ea0f15b73ef19ac753bacf0344ce33b2

if [ -e "$OUTPUT" ]; then
    echo "Output directory already exists: $OUTPUT" >&2
    exit 1
fi
mkdir -p "$OUTPUT"
OUTPUT=$(CDPATH= cd -- "$OUTPUT" && pwd)
BUILD=$(mktemp -d "${TMPDIR:-/tmp}/moyu-chatgpt2api-build.XXXXXXXX")
trap 'rm -rf "$BUILD"' EXIT HUP INT TERM

git -C "$UPSTREAM" archive "$REVISION" | tar -xf - -C "$BUILD"
patch -t -d "$BUILD" -p1 < "$SOURCE_DIR/upstream-v2.1.0.patch"
mkdir -p "$BUILD/internal/moyu"
cp "$SOURCE_DIR/migrate.go" "$BUILD/internal/moyu/migrate.go"
cp "$SOURCE_DIR/legacy_key_test.go" "$BUILD/internal/repository/moyu_legacy_key_test.go"
cp "$SOURCE_DIR/legacy_model_test.go" "$BUILD/internal/service/moyu_legacy_model_test.go"
(
    cd "$BUILD"
    CGO_ENABLED=0 go test -run '^TestMoyu' ./internal/repository ./internal/service
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
        go build -trimpath -buildvcs=false -ldflags '-s -w' -o "$OUTPUT/chatgpt2api" .
)
cp -R "$BUILD/web" "$OUTPUT/web"
cp "$SOURCE_DIR/bootstrap.sh" "$SOURCE_DIR/compose.yaml" "$SOURCE_DIR/health.py" "$OUTPUT/"
