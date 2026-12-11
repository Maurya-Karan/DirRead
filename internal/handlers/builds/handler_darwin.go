//go:build darwin

package builds

/*
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>

int dirread_is_finder_frontmost(void);
int dirread_is_real_dir(const char *cpath);
*/
import "C"

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"

	"dirread/internal/handlers/types"

	"golang.design/x/hotkey"
)

const (
	scriptTimeout = 2 * time.Second
	openTimeout   = 5 * time.Second
	recordSep     = "\x1e"
)

// finderWinID caches the active Finder window ID captured during SelectedFolders
// (macOS equivalent of expHWND on Windows). Values <= 0 mean Desktop/no window.
var finderWinID atomic.Int64

// selectedFoldersScript fetches the active Finder window ID and all selected items
// in a single AppleEvent (`selection as alias list`), then resolves POSIX paths
// outside the Finder tell block using ASCII Record Separator (0x1e) so paths with
// spaces, quotes, or newlines are preserved losslessly.
const selectedFoldersScript = `
set rs to character id 30
set winID to -1
set aliasList to {}

tell application "Finder"
	if (count of Finder windows) > 0 then
		set fw to front Finder window
		if not (collapsed of fw) then
			set isDesktopSel to false
			try
				if (insertion location as text) is (desktop as text) and (target of fw as text) is not (desktop as text) then
					set isDesktopSel to true
				end if
			end try
			if not isDesktopSel then
				set winID to id of fw
			end if
		end if
	end if

	try
		set aliasList to selection as alias list
	on error
		-- Fallback if selection mixes valid folders with a virtual item or broken alias.
		set sel to selection
		repeat with itemRef in sel
			try
				set end of aliasList to (itemRef as alias)
			end try
		end repeat
	end try
end tell

set out to (winID as text) & rs
repeat with a in aliasList
	try
		set out to out & (POSIX path of a) & rs
	end try
end repeat
return out
`

// navigateFinderScript resolves the POSIX path OUTSIDE the Finder tell block
// (avoiding AppleEvent error -1728 on runtime variables), then navigates the
// captured Finder window in-place and brings Finder to the front.
const navigateFinderScript = `
on run argv
	set targetID to (item 1 of argv) as integer
	set folderPath to item 2 of argv
	set targetFolder to (POSIX file folderPath) as alias

	tell application "Finder"
		if not (exists Finder window id targetID) then return "0"
		set targetWin to Finder window id targetID
		set target of targetWin to targetFolder
		if collapsed of targetWin then set collapsed of targetWin to false
		set index of targetWin to 1
		activate
		return "1"
	end tell
end run
`

// handlers_darwin.go
func ClearTargetWindow() {
	finderWinID.Store(0)
}

// Open navigates the active Finder window for real directories, and falls back
// to macOS's `open` command for files, app bundles/packages, or closed windows.
func Open(path string, isDir bool) error {
	if isDir && isRealDir(path) {
		if winID := finderWinID.Load(); winID > 0 {
			if navigateFinder(winID, path) {
				return nil
			}
		}
	}
	return ShellOpen(path)
}

// SelectedFolders returns the full paths of all real, non-package folders
// currently highlighted inside the active Finder window (or on the Desktop).
func SelectedFolders() ([]string, error) {
	if C.dirread_is_finder_frontmost() == 0 {
		return nil, nil
	}

	out, err := runAppleScript(selectedFoldersScript)
	if err != nil {
		return nil, err
	}

	// osascript appends a single trailing newline; strip only that so folder names
	// with leading/trailing spaces remain intact.
	out = strings.TrimSuffix(out, "\n")
	out = strings.TrimSuffix(out, "\r")
	if out == "" {
		return nil, nil
	}

	parts := strings.Split(out, recordSep)
	winID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		winID = -1
	}
	finderWinID.Store(winID)

	if len(parts) <= 1 {
		return nil, nil
	}

	selected := make([]string, 0, len(parts)-1)
	for _, raw := range parts[1:] {
		if raw == "" {
			continue
		}
		p := filepath.Clean(raw)
		if isRealDir(p) {
			selected = append(selected, p)
		}
	}

	return selected, nil
}

// Close resets cached Finder window state.
func Close() {
	finderWinID.Store(0)
}

// ShellOpen opens a file or bundle with its default app, or opens a folder in Finder.
func ShellOpen(path string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = filepath.Clean(path)
	}

	ctx, cancel := context.WithTimeout(context.Background(), openTimeout)
	defer cancel()

	// absPath always starts with '/', so /usr/bin/open cannot misread it as a flag.
	return exec.CommandContext(ctx, "/usr/bin/open", absPath).Run()
}

func GetKeys(s string) ([]hotkey.Modifier, hotkey.Key) {
	s = strings.ToLower(strings.TrimSpace(s))
	hks := strings.Split(s, "+")

	var mods []hotkey.Modifier
	var key hotkey.Key
	keyFound := false

	for _, hk := range hks {
		hk = strings.TrimSpace(hk)
		if res, exists := types.Modifier[hk]; exists {
			mods = append(mods, res)
		} else if res, exists := types.KeyMap[hk]; exists && !keyFound {
			key = res
			keyFound = true
		} else {
			return []hotkey.Modifier{hotkey.ModCtrl, hotkey.ModShift}, hotkey.KeySpace
		}
	}

	if len(mods) == 0 || !keyFound {
		return []hotkey.Modifier{hotkey.ModCtrl, hotkey.ModShift}, hotkey.KeySpace
	}
	return mods, key
}

func navigateFinder(winID int64, folderPath string) bool {
	absPath, err := filepath.Abs(folderPath)
	if err != nil {
		absPath = filepath.Clean(folderPath)
	}

	out, err := runAppleScript(navigateFinderScript, strconv.FormatInt(winID, 10), absPath)
	if err != nil {
		return false
	}
	return strings.TrimSpace(out) == "1"
}

func runAppleScript(script string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), scriptTimeout)
	defer cancel()

	cmdArgs := make([]string, 0, len(args)+1)
	cmdArgs = append(cmdArgs, "-")
	cmdArgs = append(cmdArgs, args...)

	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", cmdArgs...)
	cmd.Stdin = strings.NewReader(script)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg != "" {
			return "", fmt.Errorf("osascript: %w: %s", err, errMsg)
		}
		return "", fmt.Errorf("osascript: %w", err)
	}
	return stdout.String(), nil
}

func isRealDir(path string) bool {
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	return C.dirread_is_real_dir(cpath) != 0
}
