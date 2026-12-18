package store

import (
	"encoding/base64"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Protect encrypts data for the current Windows user (DPAPI).
func Protect(b []byte) ([]byte, error) {
	if len(b) == 0 {
		return nil, nil
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}

// Unprotect decrypts DPAPI data of the current user.
func Unprotect(b []byte) ([]byte, error) {
	if len(b) == 0 {
		return nil, nil
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}

// Secret is a string stored encrypted on disk (base64 DPAPI in JSON).
type Secret string

func (s Secret) MarshalText() ([]byte, error) {
	if s == "" {
		return []byte{}, nil
	}
	enc, err := Protect([]byte(s))
	if err != nil {
		return nil, err
	}
	return []byte(base64.StdEncoding.EncodeToString(enc)), nil
}

func (s *Secret) UnmarshalText(b []byte) error {
	if len(b) == 0 {
		*s = ""
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(string(b))
	if err != nil {
		*s = ""
		return nil
	}
	dec, err := Unprotect(raw)
	if err != nil {
		*s = ""
		return nil
	}
	*s = Secret(dec)
	return nil
}
