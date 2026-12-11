//go:build windows

package builds

import (
	"errors"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"dirread/internal/types"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.design/x/hotkey"
	"golang.org/x/sys/windows"
)

type comJob struct {
	fn   func(shell *ole.IDispatch) error
	done chan error
}

var (
	mu      sync.Mutex
	jobs    chan comJob
	quit    chan struct{}
	stopped chan struct{}
	closed  bool
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procGetClassNameW       = user32.NewProc("GetClassNameW")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procShowWindow          = user32.NewProc("ShowWindow")
	procIsIconic            = user32.NewProc("IsIconic")

	cabinetClass = [...]uint16{'C', 'a', 'b', 'i', 'n', 'e', 't', 'W', 'C', 'l', 'a', 's', 's'}
	exploreClass = [...]uint16{'E', 'x', 'p', 'l', 'o', 'r', 'e', 'W', 'C', 'l', 'a', 's', 's'}
)

const swRestore = 9

var expHWND atomic.Uintptr

// handlers_windows.go
func ClearTargetWindow() {
	expHWND.Store(0)
}

func Open(path string, isDir bool) error {
	if isDir {
		if hwnd := expHWND.Load(); hwnd != 0 {
			var navigated bool
			err := runOnCOM(func(shell *ole.IDispatch) error {
				navigated = navigateExplorerCOM(shell, hwnd, path)
				return nil
			})
			if err == nil && navigated {
				return nil
			}
		}
	}
	return ShellOpen(path)
}

// SelectedFolders returns the full paths of all real folders currently
// highlighted inside the active File Explorer window.
func SelectedFolders() ([]string, bool, error) {
	fg, _, _ := procGetForegroundWindow.Call()
	if fg == 0 || !isExplorerWindow(fg) {
		return nil, false, nil
	}
	expHWND.Store(fg)
	var selected []string
	err := runOnCOM(func(shell *ole.IDispatch) error {
		winsVar, err := oleutil.CallMethod(shell, "Windows")
		if err != nil {
			return err
		}
		defer winsVar.Clear()

		wins := winsVar.ToIDispatch()
		if wins == nil {
			return nil
		}

		countVar, err := oleutil.GetProperty(wins, "Count")
		if err != nil {
			return err
		}
		count := int(countVar.Val)
		countVar.Clear()

		for i := 0; i < count; i++ {
			readSelectedInWindow(wins, i, fg, &selected)
		}
		return nil
	})

	return selected, true, err
}

// Close releases the cached COM handle and shuts down the COM worker thread.
func Close() {
	mu.Lock()
	if closed {
		mu.Unlock()
		return
	}
	closed = true
	q, s := quit, stopped
	mu.Unlock()

	if q != nil {
		close(q)
		<-s
	}
}

func isExplorerWindow(hwnd uintptr) bool {
	var buf [32]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return false
	}
	class := buf[:n]
	return slices.Equal(class, cabinetClass[:]) || slices.Equal(class, exploreClass[:])
}

func readSelectedInWindow(wins *ole.IDispatch, i int, fg uintptr, out *[]string) {
	itemVar, err := oleutil.CallMethod(wins, "Item", i)
	if err != nil {
		return
	}
	defer itemVar.Clear()

	item := itemVar.ToIDispatch()
	if item == nil {
		return
	}

	hwndVar, err := oleutil.GetProperty(item, "HWND")
	if err != nil {
		return
	}
	hwnd := uintptr(hwndVar.Val)
	hwndVar.Clear()
	if hwnd != fg {
		return
	}

	docVar, err := oleutil.GetProperty(item, "Document")
	if err != nil {
		return
	}
	defer docVar.Clear()

	doc := docVar.ToIDispatch()
	if doc == nil {
		return
	}

	selVar, err := oleutil.CallMethod(doc, "SelectedItems")
	if err != nil {
		return
	}
	defer selVar.Clear()

	sel := selVar.ToIDispatch()
	if sel == nil {
		return
	}

	countVar, err := oleutil.GetProperty(sel, "Count")
	if err != nil {
		return
	}
	count := int(countVar.Val)
	countVar.Clear()
	if count == 0 {
		return
	}

	for j := 0; j < count; j++ {
		if path, ok := readFolderItemPath(sel, j); ok {
			*out = append(*out, path)
		}
	}
}

func readFolderItemPath(sel *ole.IDispatch, index int) (string, bool) {
	fiVar, err := oleutil.CallMethod(sel, "Item", index)
	if err != nil {
		return "", false
	}
	defer fiVar.Clear()

	fi := fiVar.ToIDispatch()
	if fi == nil {
		return "", false
	}

	// Fast reject: skip regular files before allocating BSTR/Go strings or hitting disk.
	isFolderVar, err := oleutil.GetProperty(fi, "IsFolder")
	if err != nil {
		return "", false
	}
	isFolder := isFolderVar.Val != 0
	isFolderVar.Clear()
	if !isFolder {
		return "", false
	}

	pathVar, err := oleutil.GetProperty(fi, "Path")
	if err != nil {
		return "", false
	}
	path := pathVar.ToString()
	pathVar.Clear()

	if path == "" || !isRealDir(path) {
		return "", false
	}
	return path, true
}

// isRealDir rejects .zip archives and virtual shell folders (which report IsFolder == true).
func isRealDir(path string) bool {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	attrs, err := windows.GetFileAttributes(p)
	if err != nil {
		return false
	}
	return attrs&windows.FILE_ATTRIBUTE_DIRECTORY != 0
}

func runOnCOM(fn func(shell *ole.IDispatch) error) error {
	jCh, qCh, err := getWorker()
	if err != nil {
		return err
	}

	req := comJob{fn: fn, done: make(chan error, 1)}
	select {
	case jCh <- req:
		return <-req.done
	case <-qCh:
		return errors.New("explorer: closed")
	}
}

func getWorker() (chan comJob, chan struct{}, error) {
	mu.Lock()
	defer mu.Unlock()

	if closed {
		return nil, nil, errors.New("explorer: closed")
	}
	if jobs != nil {
		return jobs, quit, nil
	}

	j := make(chan comJob)
	q := make(chan struct{})
	s := make(chan struct{})
	ready := make(chan error, 1)

	go func() {
		defer close(s)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
			var oleErr *ole.OleError
			if !errors.As(err, &oleErr) || oleErr.Code() != 0x00000001 { // allow S_FALSE
				ready <- err
				return
			}
		}
		defer ole.CoUninitialize()

		var shell *ole.IDispatch
		defer func() {
			if shell != nil {
				shell.Release()
			}
		}()

		ready <- nil

		for {
			select {
			case <-q:
				return
			case req := <-j:
				if shell == nil {
					disp, err := createShell()
					if err != nil {
						req.done <- err
						continue
					}
					shell = disp
				}
				err := req.fn(shell)
				if err != nil {
					// Reset cached handle if Shell/COM broke (e.g., explorer.exe restarted).
					shell.Release()
					shell = nil
				}
				req.done <- err
			}
		}
	}()

	if err := <-ready; err != nil {
		return nil, nil, err
	}

	jobs, quit, stopped = j, q, s
	return jobs, quit, nil
}

func createShell() (*ole.IDispatch, error) {
	unknown, err := oleutil.CreateObject("Shell.Application")
	if err != nil {
		return nil, err
	}
	defer unknown.Release()
	return unknown.QueryInterface(ole.IID_IDispatch)
}

// ShellOpen opens a file with its default application, or opens a folder in a new Explorer window.
func ShellOpen(path string) error {
	verbPtr, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verbPtr, pathPtr, nil, nil, windows.SW_SHOWNORMAL)
}

// navigateExplorerCOM MUST be called from your dedicated COM worker goroutine
// (the same locked OS thread that created the cached Shell.Application IDispatch).
func navigateExplorerCOM(shellApp *ole.IDispatch, targetHWND uintptr, folderPath string) bool {
	if shellApp == nil || targetHWND == 0 {
		return false
	}

	windowsVar, err := oleutil.CallMethod(shellApp, "Windows")
	if err != nil {
		return false
	}
	defer windowsVar.Clear()

	winList := windowsVar.ToIDispatch()
	if winList == nil {
		return false
	}

	countVar, err := oleutil.GetProperty(winList, "Count")
	if err != nil {
		return false
	}
	count := int(countVar.Val)
	countVar.Clear()

	parentPath := filepath.Clean(filepath.Dir(folderPath))
	var fallbackIdx = -1

	// Pass 1: find the exact matching HWND (preferring the matching tab on Win11).
	for i := 0; i < count; i++ {
		itemVar, err := oleutil.CallMethod(winList, "Item", i)
		if err != nil {
			continue
		}
		winDisp := itemVar.ToIDispatch()
		if winDisp == nil {
			itemVar.Clear()
			continue
		}

		hwndVar, err := oleutil.GetProperty(winDisp, "HWND")
		if err != nil {
			itemVar.Clear()
			continue
		}
		winHWND := uintptr(hwndVar.Val)
		hwndVar.Clear()

		if winHWND != targetHWND {
			itemVar.Clear()
			continue
		}

		if fallbackIdx == -1 {
			fallbackIdx = i
		}

		// On Win11 multi-tab Explorer, verify this tab is showing the parent folder.
		if tabPath := getExplorerTabPath(winDisp); tabPath != "" && strings.EqualFold(filepath.Clean(tabPath), parentPath) {
			res, navErr := oleutil.CallMethod(winDisp, "Navigate2", folderPath)
			if res != nil {
				res.Clear()
			}
			itemVar.Clear()
			if navErr == nil {
				focusWindow(targetHWND)
				return true
			}
			return false
		}

		itemVar.Clear()
	}

	// Pass 2: fallback to the first window matching targetHWND.
	if fallbackIdx >= 0 {
		itemVar, err := oleutil.CallMethod(winList, "Item", fallbackIdx)
		if err == nil {
			if winDisp := itemVar.ToIDispatch(); winDisp != nil {
				res, navErr := oleutil.CallMethod(winDisp, "Navigate2", folderPath)
				if res != nil {
					res.Clear()
				}
				itemVar.Clear()
				if navErr == nil {
					focusWindow(targetHWND)
					return true
				}
				return false
			}
			itemVar.Clear()
		}
	}

	return false
}

func getExplorerTabPath(winDisp *ole.IDispatch) string {
	docVar, err := oleutil.GetProperty(winDisp, "Document")
	if err != nil {
		return ""
	}
	defer docVar.Clear()
	doc := docVar.ToIDispatch()
	if doc == nil {
		return ""
	}

	folderVar, err := oleutil.GetProperty(doc, "Folder")
	if err != nil {
		return ""
	}
	defer folderVar.Clear()
	folder := folderVar.ToIDispatch()
	if folder == nil {
		return ""
	}

	selfVar, err := oleutil.GetProperty(folder, "Self")
	if err != nil {
		return ""
	}
	defer selfVar.Clear()
	self := selfVar.ToIDispatch()
	if self == nil {
		return ""
	}

	pathVar, err := oleutil.GetProperty(self, "Path")
	if err != nil {
		return ""
	}
	defer pathVar.Clear()
	return pathVar.ToString()
}

func focusWindow(hwnd uintptr) {
	if r, _, _ := procIsIconic.Call(hwnd); r != 0 {
		procShowWindow.Call(hwnd, swRestore)
	}
	procSetForegroundWindow.Call(hwnd)
}

func GetKeys(s string) ([]hotkey.Modifier, hotkey.Key) {
	s = strings.ToLower(strings.TrimSpace(s))
	hks := strings.Split(s, "+")
	var mods []hotkey.Modifier
	var key hotkey.Key
	for _, hk := range hks {

		if res, exists := types.Modifier[hk]; exists {
			mods = append(mods, res)
		} else if res, exists := types.KeyMap[hk]; exists {
			key = res
		} else {
			return []hotkey.Modifier{hotkey.ModCtrl, hotkey.ModShift}, hotkey.KeySpace
		}
	}
	return mods, key
}
