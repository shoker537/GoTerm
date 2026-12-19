package ui

import (
	"golang.org/x/sys/windows/registry"
	"image/color"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The undecorated Gio window already extends the DWM frame over the client.
func enableAcrylic(hwnd uintptr) bool {
	const (
		immersiveDarkMode  = 20
		cornerPreference   = 33
		borderColor        = 34         // DWMWA_BORDER_COLOR
		colorNone          = 0xFFFFFFFE // DWMWA_COLOR_NONE
		systemBackdropType = 38
		transientWindow    = 3 // DWMSBT_TRANSIENTWINDOW (Desktop Acrylic)
	)
	// Keep the native window styles for DWM transitions, but leave the
	// caption, icon and system menu painting to GoTerm.
	theme := windows.NewLazySystemDLL("uxtheme.dll").NewProc("SetWindowThemeAttribute")
	if theme.Find() == nil {
		const wtaNonClient = 1
		const noDraw = 1 | 2 | 4 // WTNCA_NODRAWCAPTION | NODRAWICON | NOSYSMENU
		opts := struct{ Flags, Mask uint32 }{noDraw, noDraw}
		theme.Call(hwnd, wtaNonClient, uintptr(unsafe.Pointer(&opts)), unsafe.Sizeof(opts))
	}

	set := windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	if set.Find() != nil {
		return false
	}
	attribute := func(key uintptr, value uint32) bool {
		hr, _, _ := set.Call(hwnd, key, uintptr(unsafe.Pointer(&value)), unsafe.Sizeof(value))
		return hr == 0
	}
	attribute(immersiveDarkMode, 1)
	attribute(cornerPreference, 2)
	// Suppress the compositor border in both active and inactive states.
	attribute(borderColor, colorNone)
	// Request minimal Acrylic tint. GoTerm paints its own theme color.
	compose := windows.NewLazySystemDLL(`user32.dll`).NewProc(`SetWindowCompositionAttribute`)
	if compose.Find() == nil {
		const wcaAccentPolicy = 19
		const acrylicBlurBehind = 4
		policy := struct{ State, Flags, Tint, Animation uint32 }{State: acrylicBlurBehind, Tint: 0x01000000}
		data := struct {
			Attribute uint32
			Policy    unsafe.Pointer
			Size      uintptr
		}{wcaAccentPolicy, unsafe.Pointer(&policy), unsafe.Sizeof(policy)}
		if ok, _, _ := compose.Call(hwnd, uintptr(unsafe.Pointer(&data))); ok != 0 {
			return true
		}
	}
	return attribute(systemBackdropType, transientWindow)
}

func systemLight() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v != 0
}

// Windows stores the personalization accent as AABBGGRR.
func systemAccent() color.NRGBA {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\DWM`, registry.QUERY_VALUE)
	if err == nil {
		defer k.Close()
		if v, _, err := k.GetIntegerValue("AccentColor"); err == nil {
			return color.NRGBA{R: uint8(v), G: uint8(v >> 8), B: uint8(v >> 16), A: 255}
		}
	}
	return rgb(0x0078D4)
}
