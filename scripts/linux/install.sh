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
if [ -w "$BIN_DIR" ] || { [ ! -e "$BIN_DIR" ] && [ -w "$(dirname -- "$BIN_DIR")" ]; }; then
    ELEVATE=""
elif command -v sudo >/dev/null 2>&1; then
    ELEVATE="sudo"
elif command -v doas >/dev/null 2>&1; then
    ELEVATE="doas"
else
    # Fallback for restricted systems without sudo/doas.
    BIN_DIR="$HOME/.local/bin"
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

# Only touch PATH if we had to fall back to a non-PATH directory.
case ":$PATH:" in
    *":$BIN_DIR:"*|*":$BIN_DIR/:"*) ;;
    *)
        SHELL_NAME=$(basename -- "${SHELL:-sh}")
        case "$SHELL_NAME" in
            zsh)  RC_FILE="$HOME/.zshrc" ;;
            bash) RC_FILE="$HOME/.bashrc" ;;
            fish)
                mkdir -p "$HOME/.config/fish/conf.d"
                printf 'fish_add_path "%s"\n' "$BIN_DIR" > "$HOME/.config/fish/conf.d/$APP_NAME.fish"
                RC_FILE=""
                ;;
            *)    RC_FILE="$HOME/.profile" ;;
        esac
        if [ -n "$RC_FILE" ]; then
            LINE="export PATH=\"$BIN_DIR:\$PATH\""
            grep -Fxs "$LINE" "$RC_FILE" >/dev/null 2>&1 || printf '\n%s\n' "$LINE" >> "$RC_FILE"
            printf 'Added %s to %s (open a new terminal to use it).\n' "$BIN_DIR" "$RC_FILE"
        fi
        ;;
esac

printf 'Installed %s and %s in %s. Run "%s" to start.\n' "$APP_NAME" "$ALIAS_NAME" "$BIN_DIR" "$ALIAS_NAME"