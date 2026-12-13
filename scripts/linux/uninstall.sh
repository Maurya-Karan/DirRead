#!/bin/sh
set -eu

APP_NAME="dirread"
ALIAS_NAME="dls"
REMOVED=0

remove_from() {
    DIR="$1"
    BIN="$DIR/$APP_NAME"
    ALIAS="$DIR/$ALIAS_NAME"

    if [ ! -e "$BIN" ] && [ ! -L "$BIN" ] && [ ! -L "$ALIAS" ]; then
        return 0
    fi

    ELEVATE=""
    if [ ! -w "$DIR" ]; then
        if command -v sudo >/dev/null 2>&1; then
            ELEVATE="sudo"
        elif command -v doas >/dev/null 2>&1; then
            ELEVATE="doas"
        else
            printf 'Error: cannot write to %s\n' "$DIR" >&2
            exit 1
        fi
    fi

    if [ -n "$ELEVATE" ]; then
        "$ELEVATE" rm -f "$BIN"
        if [ -L "$ALIAS" ] && [ "$(readlink "$ALIAS")" = "$APP_NAME" ]; then
            "$ELEVATE" rm -f "$ALIAS"
        fi
    else
        rm -f "$BIN"
        if [ -L "$ALIAS" ] && [ "$(readlink "$ALIAS")" = "$APP_NAME" ]; then
            rm -f "$ALIAS"
        fi
    fi

    printf 'Removed %s and %s from %s\n' "$APP_NAME" "$ALIAS_NAME" "$DIR"
    REMOVED=1
}

if [ -n "${PREFIX:-}" ]; then
    remove_from "${PREFIX%/}/bin"
else
    remove_from "/usr/local/bin"
    remove_from "$HOME/.local/bin"
fi

rm -f "$HOME/.config/fish/conf.d/$APP_NAME.fish"

if [ "$REMOVED" -eq 0 ]; then
    printf '%s is not installed.\n' "$APP_NAME"
fi