package store

import (
	"bytes"
	"crypto/md5"
	"crypto/rc4"
	"crypto/sha256"
	"encoding/base64"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// XShellDirs returns existing XShell session folders (all versions).
func XShellDirs() []string {
	home, _ := os.UserHomeDir()
	var out []string
	for _, base := range []string{filepath.Join(home, "Documents", "NetSarang Computer"), filepath.Join(home, "Documents", "NetSarang")} {
		ents, _ := os.ReadDir(base)
		for _, e := range ents {
			p := filepath.Join(base, e.Name(), "Xshell", "Sessions")
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				out = append(out, p)
			}
		}
		if p := filepath.Join(base, "Xshell", "Sessions"); dirExists(p) {
			out = append(out, p)
		}
	}
	return out
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// CountXShell counts .xsh files available for import.
func CountXShell() int {
	n := 0
	for _, d := range XShellDirs() {
		filepath.WalkDir(d, func(p string, de os.DirEntry, err error) error {
			if err == nil && !de.IsDir() && strings.EqualFold(filepath.Ext(p), ".xsh") {
				n++
			}
			return nil
		})
	}
	return n
}

// ImportXShell reads all .xsh sessions. Subfolders become groups.
func ImportXShell(dirs []string) (hosts []*Host, withPass int, err error) {
	user := os.Getenv("USERNAME")
	sid := currentSID()
	for _, d := range dirs {
		filepath.WalkDir(d, func(p string, de os.DirEntry, e error) error {
			if e != nil || de.IsDir() || !strings.EqualFold(filepath.Ext(p), ".xsh") {
				return nil
			}
			h := parseXsh(p, user, sid)
			if h == nil {
				return nil
			}
			rel, _ := filepath.Rel(d, filepath.Dir(p))
			if rel != "." {
				h.Group = strings.ReplaceAll(rel, string(filepath.Separator), " / ")
			} else {
				h.Group = "XShell"
			}
			if h.Password != "" {
				withPass++
			}
			hosts = append(hosts, h)
			return nil
		})
	}
	return hosts, withPass, nil
}

func decodeText(b []byte) string {
	if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
		b = b[2:]
		u := make([]uint16, len(b)/2)
		for i := range u {
			u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
		}
		return string(utf16.Decode(u))
	}
	return string(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
}

func parseIni(s string) map[string]map[string]string {
	out := map[string]map[string]string{}
	sec := ""
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			sec = line[1 : len(line)-1]
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if out[sec] == nil {
			out[sec] = map[string]string{}
		}
		out[sec][k] = v
	}
	return out
}

func parseXsh(path, user, sid string) *Host {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	ini := parseIni(decodeText(b))
	conn := ini["CONNECTION"]
	if conn == nil || conn["Host"] == "" {
		return nil
	}
	if p := strings.ToUpper(conn["Protocol"]); p != "" && p != "SSH" {
		return nil
	}
	auth := ini["CONNECTION:AUTHENTICATION"]
	port, _ := strconv.Atoi(conn["Port"])
	if port == 0 {
		port = 22
	}
	h := &Host{
		Name:        strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
		Host:        conn["Host"],
		Port:        port,
		User:        auth["UserName"],
		Description: conn["Description"],
		Source:      "xshell",
	}
	ver, _ := strconv.ParseFloat(ini["SessionInfo"]["Version"], 64)
	if enc := auth["Password"]; enc != "" {
		if pw, ok := decryptXShell(enc, ver, user, sid); ok {
			h.Password = Secret(pw)
		}
	}
	return h
}

func reverse(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

// decryptXShell tries the known XShell key derivations and validates by checksum.
func decryptXShell(enc string, ver float64, user, sid string) (string, bool) {
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil || len(raw) == 0 {
		return "", false
	}
	if ver > 0 && ver < 5.1 {
		k := md5.Sum([]byte("!X@s#h$e%l^l&"))
		c, _ := rc4.NewCipher(k[:])
		out := make([]byte, len(raw))
		c.XORKeyStream(out, raw)
		return string(out), true
	}
	if len(raw) <= 32 {
		return "", false
	}
	ct, sum := raw[:len(raw)-32], raw[len(raw)-32:]
	var cands []string
	for _, u := range []string{user, reverse(user)} {
		for _, s := range []string{sid, reverse(sid)} {
			cands = append(cands, u+s, s+u, reverse(u+s), reverse(s+u))
		}
	}
	cands = append(cands, sid, user)
	for _, cand := range cands {
		k := sha256.Sum256([]byte(cand))
		c, _ := rc4.NewCipher(k[:])
		out := make([]byte, len(ct))
		c.XORKeyStream(out, ct)
		if h := sha256.Sum256(out); bytes.Equal(h[:], sum) {
			return string(out), true
		}
	}
	return "", false
}

func currentSID() string {
	tok := windows.GetCurrentProcessToken()
	u, err := tok.GetTokenUser()
	if err != nil {
		return ""
	}
	return u.User.Sid.String()
}
