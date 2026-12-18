package term

import "strconv"

// Key identifies a special key.
type Key int

const (
	KeyNone Key = iota
	KeyUp
	KeyDown
	KeyRight
	KeyLeft
	KeyHome
	KeyEnd
	KeyInsert
	KeyDelete
	KeyPageUp
	KeyPageDown
	KeyEnter
	KeyTab
	KeyBackspace
	KeyEscape
	KeyF1
)

// Modifier bits.
const (
	ModShift = 1
	ModAlt   = 2
	ModCtrl  = 4
)

// EncodeKey turns a special key into bytes. fn is 1..12 for KeyF1.. keys.
func EncodeKey(k Key, fn int, mods int, appCursor bool) []byte {
	m := ""
	if mods != 0 {
		m = strconv.Itoa(1 + mods)
	}
	csi := func(final string) []byte {
		if m != "" {
			return []byte("\x1b[1;" + m + final)
		}
		if appCursor {
			return []byte("\x1bO" + final)
		}
		return []byte("\x1b[" + final)
	}
	tilde := func(n string) []byte {
		if m != "" {
			return []byte("\x1b[" + n + ";" + m + "~")
		}
		return []byte("\x1b[" + n + "~")
	}
	switch k {
	case KeyUp:
		return csi("A")
	case KeyDown:
		return csi("B")
	case KeyRight:
		return csi("C")
	case KeyLeft:
		return csi("D")
	case KeyHome:
		return csi("H")
	case KeyEnd:
		return csi("F")
	case KeyInsert:
		return tilde("2")
	case KeyDelete:
		return tilde("3")
	case KeyPageUp:
		return tilde("5")
	case KeyPageDown:
		return tilde("6")
	case KeyEnter:
		if mods&ModAlt != 0 {
			return []byte("\x1b\r")
		}
		return []byte("\r")
	case KeyTab:
		if mods&ModShift != 0 {
			return []byte("\x1b[Z")
		}
		return []byte("\t")
	case KeyBackspace:
		switch {
		case mods&ModCtrl != 0:
			return []byte{0x08}
		case mods&ModAlt != 0:
			return []byte{0x1b, 0x7f}
		}
		return []byte{0x7f}
	case KeyEscape:
		return []byte{0x1b}
	case KeyF1:
		if fn >= 1 && fn <= 4 {
			f := string(rune('P' + fn - 1))
			if m != "" {
				return []byte("\x1b[1;" + m + f)
			}
			return []byte("\x1bO" + f)
		}
		codes := map[int]string{5: "15", 6: "17", 7: "18", 8: "19", 9: "20", 10: "21", 11: "23", 12: "24"}
		if c, ok := codes[fn]; ok {
			return tilde(c)
		}
	}
	return nil
}

// CtrlChar maps Ctrl+<key> to a control byte.
func CtrlChar(r rune) (byte, bool) {
	switch {
	case r >= 'a' && r <= 'z':
		return byte(r-'a') + 1, true
	case r >= 'A' && r <= 'Z':
		return byte(r-'A') + 1, true
	case r == '@' || r == '2' || r == ' ':
		return 0, true
	case r == '[' || r == '3':
		return 0x1b, true
	case r == '\\' || r == '4':
		return 0x1c, true
	case r == ']' || r == '5':
		return 0x1d, true
	case r == '^' || r == '6':
		return 0x1e, true
	case r == '_' || r == '-' || r == '/' || r == '7':
		return 0x1f, true
	case r == '8':
		return 0x7f, true
	}
	return 0, false
}
