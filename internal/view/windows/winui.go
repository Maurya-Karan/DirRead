package windows

import (
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"gioui.org/app"
	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
)

var (
	user32                           = windows.NewLazySystemDLL("user32.dll")
	procGetForegroundWindow          = user32.NewProc("GetForegroundWindow")
	procSetForegroundWindow          = user32.NewProc("SetForegroundWindow")
	procGetClassNameW                = user32.NewProc("GetClassNameW")
	procGetWindowThreadProcID        = user32.NewProc("GetWindowThreadProcessId")
	procSetWindowPos                 = user32.NewProc("SetWindowPos")
	procMonitorFromWindow            = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW              = user32.NewProc("GetMonitorInfoW")
	procSetThreadDpiAwarenessContext = user32.NewProc("SetThreadDpiAwarenessContext")
)

const (
	swpShowWindow            = 0x0040
	hwndTop                  = 0 // HWND_TOP: top of non-topmost Z-order
	monitorDefaultToNearest  = 2
	dpiAwarenessPerMonitorV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

type monitorInfo struct {
	CbSize    uint32
	RcMonitor winRect
	RcWork    winRect
	DwFlags   uint32
}

// GetTargetParentWindow returns the Explorer HWND and selected folder path
// only if File Explorer is focused and exactly one real folder is selected.
func GetTargetParentWindow() (uintptr, string) {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return 0, ""
	}

	var classBuf [256]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&classBuf[0])), uintptr(len(classBuf)))
	if n == 0 || windows.UTF16ToString(classBuf[:n]) != "CabinetWClass" {
		return 0, ""
	}

	var pid uint32
	procGetWindowThreadProcID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return 0, ""
	}

	hProc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0, ""
	}
	defer windows.CloseHandle(hProc)

	buf := make([]uint16, windows.MAX_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(hProc, 0, &buf[0], &size); err != nil {
		return 0, ""
	}

	exePath := windows.UTF16ToString(buf[:size])
	if !strings.EqualFold(filepath.Base(exePath), "explorer.exe") {
		return 0, ""
	}

	folderPath := getSelectedSingleFolder(hwnd)
	if folderPath == "" {
		return 0, ""
	}

	return hwnd, folderPath
}

// getSelectedSingleFolder queries Windows Shell COM for the active Explorer window's selection.
func getSelectedSingleFolder(targetHWND uintptr) string {
	if targetHWND == 0 {
		return ""
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		// S_FALSE (1) means COM is already initialized in this apartment model; still requires CoUninitialize.
		oleErr, ok := err.(*ole.OleError)
		if !ok || oleErr.Code() != 1 {
			log.Printf("CoInitializeEx failed: %v", err)
			return ""
		}
	}
	defer ole.CoUninitialize()

	unknown, err := oleutil.CreateObject("Shell.Application")
	if err != nil || unknown == nil {
		log.Printf("CreateObject failed: %v", err)
		return ""
	}
	defer unknown.Release()

	shell, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil || shell == nil {
		log.Printf("Shell QueryInterface failed: %v", err)
		return ""
	}
	defer shell.Release()

	winsVar, err := oleutil.CallMethod(shell, "Windows")
	if err != nil || winsVar == nil {
		log.Printf("Shell.Windows failed: %v", err)
		return ""
	}
	defer winsVar.Clear()

	wins := winsVar.ToIDispatch()
	if wins == nil {
		return ""
	}

	countVar, err := oleutil.GetProperty(wins, "Count")
	if err != nil || countVar == nil {
		log.Printf("Windows.Count failed: %v", err)
		return ""
	}
	count := int(countVar.Val)
	countVar.Clear()

	target := uintptr(uint32(targetHWND))

	// Check every matching HWND entry (Windows 11 tabs share the same top-level HWND).
	for i := 0; i < count; i++ {
		if path := extractSelectedFolder(wins, i, target); path != "" {
			return path
		}
	}

	return ""
}

// extractSelectedFolder checks a single Shell.Windows entry and returns the selected folder path if valid.
func extractSelectedFolder(wins *ole.IDispatch, index int, targetHWND uintptr) string {
	winVar, err := oleutil.CallMethod(wins, "Item", index)
	if err != nil || winVar == nil {
		if winVar != nil {
			winVar.Clear()
		}
		return ""
	}
	defer winVar.Clear()

	if winVar.VT == ole.VT_EMPTY || winVar.VT == ole.VT_NULL {
		return ""
	}

	winDisp := winVar.ToIDispatch()
	if winDisp == nil {
		return ""
	}

	hwndVar, err := oleutil.GetProperty(winDisp, "HWND")
	if err != nil || hwndVar == nil {
		if hwndVar != nil {
			hwndVar.Clear()
		}
		return ""
	}
	winHWND := uintptr(uint32(hwndVar.Val))
	hwndVar.Clear()

	if winHWND != targetHWND {
		return ""
	}

	docVar, err := oleutil.GetProperty(winDisp, "Document")
	if err != nil || docVar == nil {
		if docVar != nil {
			docVar.Clear()
		}
		return ""
	}
	defer docVar.Clear()

	docDisp := docVar.ToIDispatch()
	if docDisp == nil {
		return ""
	}

	selVar, err := oleutil.CallMethod(docDisp, "SelectedItems")
	if err != nil || selVar == nil {
		if selVar != nil {
			selVar.Clear()
		}
		return ""
	}
	defer selVar.Clear()

	selDisp := selVar.ToIDispatch()
	if selDisp == nil {
		return ""
	}

	selCountVar, err := oleutil.GetProperty(selDisp, "Count")
	if err != nil || selCountVar == nil {
		if selCountVar != nil {
			selCountVar.Clear()
		}
		return ""
	}
	selCount := int(selCountVar.Val)
	selCountVar.Clear()

	if selCount != 1 {
		return ""
	}

	itemVar, err := oleutil.CallMethod(selDisp, "Item", 0)
	if err != nil || itemVar == nil {
		if itemVar != nil {
			itemVar.Clear()
		}
		return ""
	}
	defer itemVar.Clear()

	itemDisp := itemVar.ToIDispatch()
	if itemDisp == nil {
		return ""
	}

	pathVar, err := oleutil.GetProperty(itemDisp, "Path")
	if err != nil || pathVar == nil {
		if pathVar != nil {
			pathVar.Clear()
		}
		return ""
	}
	defer pathVar.Clear()

	path := pathVar.ToString()
	if path == "" {
		return ""
	}

	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return ""
	}

	return path
}

func ExtractHWND(e app.ViewEvent) uintptr {
	if ev, ok := e.(app.Win32ViewEvent); ok {
		return ev.HWND
	}
	return 0
}

func withPerMonitorDPI(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	prev, _, _ := procSetThreadDpiAwarenessContext.Call(dpiAwarenessPerMonitorV2)
	if prev != 0 {
		defer procSetThreadDpiAwarenessContext.Call(prev)
	}
	fn()
}

func GetMaxOverlaySize(parentHWND uintptr, margin int) (int, int) {
	maxW, maxH := 800, 600
	withPerMonitorDPI(func() {
		area, ok := getMonitorWorkArea(parentHWND)
		if !ok {
			return
		}
		m := int32(margin)
		maxW = int(max(1, (area.Right-area.Left)-2*m))
		maxH = int(max(1, (area.Bottom-area.Top)-2*m))
	})
	return maxW, maxH
}

func PlaceWindow(hwnd, parentHWND uintptr, contentW, contentH, margin int) {
	if hwnd == 0 {
		return
	}

	withPerMonitorDPI(func() {
		area, ok := getMonitorWorkArea(parentHWND)
		if !ok {
			log.Println("failed to read monitor work area")
			return
		}

		screenW := area.Right - area.Left
		screenH := area.Bottom - area.Top
		m := int32(margin)

		maxW := max(1, screenW-2*m)
		maxH := max(1, screenH-2*m)

		w := min(int32(contentW), maxW)
		h := min(int32(contentH), maxH)

		x := area.Left + (screenW-w)/2
		y := area.Top + (screenH-h)/2

		ret, _, err := procSetWindowPos.Call(
			hwnd,
			hwndTop,
			uintptr(x),
			uintptr(y),
			uintptr(w),
			uintptr(h),
			swpShowWindow,
		)
		if ret == 0 {
			log.Printf("SetWindowPos failed: %v", err)
		}
	})
}

// getMonitorWorkArea returns the usable screen rect (excluding the taskbar) for the monitor containing hwnd.
func getMonitorWorkArea(hwnd uintptr) (winRect, bool) {
	hMon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	if hMon == 0 {
		return winRect{}, false
	}

	var mi monitorInfo
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	ret, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi)))
	if ret == 0 {
		return winRect{}, false
	}
	return mi.RcWork, true
}

// RestoreParentFocus returns focus to File Explorer only if the overlay currently owns foreground focus.
func RestoreParentFocus(overlayHWND, parentHWND uintptr) {
	if overlayHWND == 0 || parentHWND == 0 {
		return
	}
	fg, _, _ := procGetForegroundWindow.Call()
	if fg == overlayHWND {
		procSetForegroundWindow.Call(parentHWND)
	}
}
