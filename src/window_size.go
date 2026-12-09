package main

import (
	"context"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	qhdWidth  = 2560
	qhdHeight = 1440
)

// startupWindowSize selects the screen Wails actually created the window on.
// Screen.Size uses logical pixels, but the target is physical QHD pixels.
func startupWindowSize(screens []runtime.Screen) (width, height int, maximise bool) {
	var screen *runtime.Screen
	for i := range screens {
		s := &screens[i]
		if s.Size.Width <= 0 || s.Size.Height <= 0 || s.PhysicalSize.Width <= 0 || s.PhysicalSize.Height <= 0 {
			continue
		}
		if s.IsCurrent {
			screen = s
			break
		}
		if screen == nil || s.IsPrimary {
			screen = s
		}
	}
	if screen == nil {
		return 0, 0, true
	}
	physical, logical := screen.PhysicalSize, screen.Size
	if physical.Width <= qhdWidth || physical.Height <= qhdHeight {
		return 0, 0, true
	}
	// Account for display scaling (e.g. 125%, 150%, 200%). Round to the
	// nearest Wails logical pixel; SetSize converts it back to physical DPI.
	width = (qhdWidth*logical.Width + physical.Width/2) / physical.Width
	height = (qhdHeight*logical.Height + physical.Height/2) / physical.Height
	// Wails exposes the full monitor rather than its work area. On a screen
	// with only a sliver of extra space, maximise to respect the taskbar.
	if width < 540 || height < 420 || logical.Width-width < 64 || logical.Height-height < 64 {
		return 0, 0, true
	}
	return width, height, false
}

func initializeWindow(ctx context.Context) {
	// Always reveal the window, even if monitor enumeration is unavailable.
	defer runtime.WindowShow(ctx)
	// Set the native large and small icons before the taskbar sees the window.
	applyWindowIcons()
	screens, _ := runtime.ScreenGetAll(ctx)
	width, height, maximise := startupWindowSize(screens)
	if maximise {
		runtime.WindowMaximise(ctx)
		return
	}
	runtime.WindowSetSize(ctx, width, height)
	runtime.WindowCenter(ctx)
}
