#!/bin/sh
set -eu

APP_NAME="dirread"
ALIAS_NAME="dls"
BIN_DIR="${PREFIX:-/usr/local}/bin"

TARGET_BIN="$BIN_DIR/$APP_NAME"
TARGET_ALIAS="$BIN_DIR/$ALIAS_NAME"

if [ ! -e "$TARGET_BIN" ] && [ ! -L "$TARGET_BIN" ] && [ ! -L "$TARGET_ALIAS" ]; then
    printf '%s is not installed in %s\n' "$APP_NAME" "$BIN_DIR"
    exit 0
fi

ELEVATE=""
if [ ! -w "$BIN_DIR" ]; then
    ELEVATE="sudo"
fi

run() {
    if [ -n "$ELEVATE" ]; then
        "$ELEVATE" "$@"
    else
        "$@"
    fi
}

run rm -f "$TARGET_BIN"
if [ -L "$TARGET_ALIAS" ] && [ "$(readlink "$TARGET_ALIAS")" = "$APP_NAME" ]; then
    run rm -f "$TARGET_ALIAS"
fi

printf 'Removed %s and %s from %s\n' "$APP_NAME" "$ALIAS_NAME" "$BIN_DIR"