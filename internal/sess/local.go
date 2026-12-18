package sess

import (
	"context"
	"os"
	"os/exec"

	"github.com/UserExistsError/conpty"
)

// Local is a local shell running in a Windows pseudo console.
type Local struct {
	cpty *conpty.ConPty
}

// LocalShells lists available local shells as name -> command line.
func LocalShells() [][2]string {
	var out [][2]string
	if p, err := exec.LookPath("pwsh.exe"); err == nil {
		out = append(out, [2]string{"PowerShell 7", `"` + p + `" -NoLogo`})
	}
	out = append(out, [2]string{"Windows PowerShell", "powershell.exe -NoLogo"})
	out = append(out, [2]string{"Командная строка", "cmd.exe"})
	if _, err := exec.LookPath("wsl.exe"); err == nil {
		out = append(out, [2]string{"WSL", "wsl.exe ~"})
	}
	return out
}

// StartLocal launches cmdline in a ConPTY of the given size.
func StartLocal(cmdline string, cols, rows int) (*Local, error) {
	home, _ := os.UserHomeDir()
	env := append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=GoTerm")
	c, err := conpty.Start(cmdline, conpty.ConPtyDimensions(cols, rows), conpty.ConPtyWorkDir(home), conpty.ConPtyEnv(env))
	if err != nil {
		return nil, err
	}
	l := &Local{cpty: c}
	return l, nil
}

func (l *Local) Read(p []byte) (int, error)  { return l.cpty.Read(p) }
func (l *Local) Write(p []byte) (int, error) { return l.cpty.Write(p) }
func (l *Local) Resize(cols, rows int) error { return l.cpty.Resize(cols, rows) }
func (l *Local) Close() error                { return l.cpty.Close() }

// Wait blocks until the shell exits.
func (l *Local) Wait() { l.cpty.Wait(context.Background()) }
