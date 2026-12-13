#!/bin/sh
set -eu

APP_NAME="dirread"
ALIAS_NAME="dls"
BIN_DIR="${PREFIX:-/usr/local}/bin"

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
SRC_BIN="$SCRIPT_DIR/$APP_NAME"

if [ ! -f "$SRC_BIN" ]; then
    printf 'Error: "%s" not found next to install.sh\n' "$APP_NAME" >&2
    exit 1
fi

ELEVATE=""
if [ ! -w "$BIN_DIR" ] && ! { [ ! -e "$BIN_DIR" ] && [ -w "$(dirname -- "$BIN_DIR")" ]; }; then
    ELEVATE="sudo"
fi

run() {
    if [ -n "$ELEVATE" ]; then
        "$ELEVATE" "$@"
    else
        "$@"
    fi
}

run mkdir -p "$BIN_DIR"
run install -m 755 "$SRC_BIN" "$BIN_DIR/$APP_NAME"
run rm -f "$BIN_DIR/$ALIAS_NAME"
run ln -s "$APP_NAME" "$BIN_DIR/$ALIAS_NAME"

# Clear macOS Gatekeeper quarantine locally so the binary runs without warnings.
run xattr -d com.apple.quarantine "$BIN_DIR/$APP_NAME" 2>/dev/null || true

printf 'Installed %s and %s in %s. Run "%s" to start.\n' "$APP_NAME" "$ALIAS_NAME" "$BIN_DIR" "$ALIAS_NAME"