package main

import (
	"sync"

	"golang.org/x/sys/windows"
)

var (
	iconUser32          = windows.NewLazySystemDLL("user32.dll")
	loadWindowImage     = iconUser32.NewProc("LoadImageW")
	sendIconMessage     = iconUser32.NewProc("SendMessageTimeoutW")
	windowDPI           = iconUser32.NewProc("GetDpiForWindow")
	iconSystemMetricDPI = iconUser32.NewProc("GetSystemMetricsForDpi")
	iconSystemMetric    = iconUser32.NewProc("GetSystemMetrics")
	destroyWindowIcon   = iconUser32.NewProc("DestroyIcon")
	windowIconsMu       sync.Mutex
	windowIcons         []uintptr
)

func ownMainWindow() windows.HWND {
	var found windows.HWND
	pid := windows.GetCurrentProcessId()
	// Match the app-specific window class and PID, not the localized title.
	callback := windows.NewCallback(func(hwnd windows.HWND, _ uintptr) uintptr {
		var owner uint32
		if _, err := windows.GetWindowThreadProcessId(hwnd, &owner); err != nil || owner != pid {
			return 1
		}
		var name [128]uint16
		if n, err := windows.GetClassName(hwnd, &name[0], int32(len(name))); err == nil && windows.UTF16ToString(name[:n]) == mainWindowClass {
			found = hwnd
			return 0
		}
		return 1
	})
	_ = windows.EnumWindows(callback, nil)
	return found
}

func iconMetric(hwnd windows.HWND, metric uintptr) uintptr {
	if windowDPI.Find() == nil && iconSystemMetricDPI.Find() == nil {
		dpi, _, _ := windowDPI.Call(uintptr(hwnd))
		if dpi != 0 {
			if size, _, _ := iconSystemMetricDPI.Call(metric, dpi); size != 0 {
				return size
			}
		}
	}
	size, _, _ := iconSystemMetric.Call(metric)
	return size
}

// Wails's Windows packager assigns resource group ID 3 to the app ICO, but
// its native window normally sets only ICON_SMALL. Set both sizes so the
// running window and taskbar use the same icon as the executable.
func applyWindowIcons() {
	hwnd := ownMainWindow()
	if hwnd == 0 {
		return
	}
	var module windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &module); err != nil {
		return
	}
	const (
		appIconResource = 3
		imageIcon       = 1
		wmSetIcon       = 0x0080
		abortIfHung     = 0x0002
	)
	windowIconsMu.Lock()
	defer windowIconsMu.Unlock()
	for _, icon := range []struct{ kind, widthMetric, heightMetric uintptr }{
		{1, 11, 12}, // ICON_BIG, SM_CXICON, SM_CYICON
		{0, 49, 50}, // ICON_SMALL, SM_CXSMICON, SM_CYSMICON
	} {
		handle, _, _ := loadWindowImage.Call(uintptr(module), appIconResource, imageIcon,
			iconMetric(hwnd, icon.widthMetric), iconMetric(hwnd, icon.heightMetric), 0)
		if handle != 0 {
			windowIcons = append(windowIcons, handle)
			// The window is owned by Wails's message thread. Bound the wait in
			// case the window is already being dismissed during startup.
			sendIconMessage.Call(uintptr(hwnd), wmSetIcon, icon.kind, handle, abortIfHung, 1000, 0)
		}
	}
}

// Loaded icons must remain valid for the lifetime of the native window.
func releaseWindowIcons() {
	windowIconsMu.Lock()
	defer windowIconsMu.Unlock()
	for _, handle := range windowIcons {
		destroyWindowIcon.Call(handle)
	}
	windowIcons = nil
}
