package main

import (
	"testing"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func monitor(physicalW, physicalH, logicalW, logicalH int, current, primary bool) runtime.Screen {
	var s runtime.Screen
	s.PhysicalSize.Width, s.PhysicalSize.Height = physicalW, physicalH
	s.Size.Width, s.Size.Height = logicalW, logicalH
	s.IsCurrent, s.IsPrimary = current, primary
	return s
}

func TestStartupWindowSize(t *testing.T) {
	for _, tc := range []struct {
		name          string
		screens       []runtime.Screen
		width, height int
		maximise      bool
	}{
		{"FHD", []runtime.Screen{monitor(1920, 1080, 1920, 1080, true, true)}, 0, 0, true},
		{"QHD 125 percent", []runtime.Screen{monitor(2560, 1440, 2048, 1152, true, true)}, 0, 0, true},
		{"4K 100 percent", []runtime.Screen{monitor(3840, 2160, 3840, 2160, true, true)}, 2560, 1440, false},
		{"4K 150 percent", []runtime.Screen{monitor(3840, 2160, 2560, 1440, true, true)}, 1707, 960, false},
		{"4K 125 percent", []runtime.Screen{monitor(3840, 2160, 3072, 1728, true, true)}, 2048, 1152, false},
		{"ultrawide 1440p", []runtime.Screen{monitor(3440, 1440, 3440, 1440, true, true)}, 0, 0, true},
		{"current screen over primary", []runtime.Screen{monitor(3840, 2160, 3840, 2160, false, true), monitor(1920, 1080, 1920, 1080, true, false)}, 0, 0, true},
		{"primary fallback", []runtime.Screen{monitor(1920, 1080, 1920, 1080, false, false), monitor(3840, 2160, 3840, 2160, false, true)}, 2560, 1440, false},
		{"unavailable monitor", nil, 0, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			width, height, maximise := startupWindowSize(tc.screens)
			if width != tc.width || height != tc.height || maximise != tc.maximise {
				t.Fatalf("got (%d, %d, %t), want (%d, %d, %t)", width, height, maximise, tc.width, tc.height, tc.maximise)
			}
		})
	}
}
