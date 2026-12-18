package sess

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// SSHConfig describes an SSH target.
type SSHConfig struct {
	Host       string
	Port       int
	User       string
	Password   string
	KeyPath    string
	Passphrase string
	KnownHosts string
	Cols, Rows int
}

// SSH is a connected interactive SSH shell.
type SSH struct {
	client  *ssh.Client
	session *ssh.Session
	stdin   io.WriteCloser
	out     *io.PipeReader
	done    chan struct{}
	Notice  string // e.g. new host key accepted
}

// DialSSH connects, authenticates and opens a shell, reporting progress.
func DialSSH(ctx context.Context, cfg SSHConfig, progress func(Stage), pr Prompter) (*SSH, error) {
	if cfg.Port == 0 {
		cfg.Port = 22
	}
	if cfg.User == "" {
		u, ok := pr.Secret("Имя пользователя", "Логин для "+cfg.Host)
		if !ok || u == "" {
			return nil, errors.New("подключение отменено")
		}
		cfg.User = u
	}
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	progress(StageDial)
	d := net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("не удалось соединиться с %s: %w", addr, err)
	}
	progress(StageHandshake)

	res := &SSH{done: make(chan struct{})}
	authStarted := false
	hostKeyCB := func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		defer func() {
			if !authStarted {
				authStarted = true
				progress(StageAuth)
			}
		}()
		return checkHostKey(cfg.KnownHosts, hostname, remote, key, pr, res)
	}

	var methods []ssh.AuthMethod
	if signers := loadSigners(cfg, pr); len(signers) > 0 {
		methods = append(methods, ssh.PublicKeys(signers...))
	}
	usedSaved := false
	password := func() (string, error) {
		if cfg.Password != "" && !usedSaved {
			usedSaved = true
			return cfg.Password, nil
		}
		p, ok := pr.Secret("Пароль", cfg.User+"@"+cfg.Host)
		if !ok {
			return "", errors.New("отменено")
		}
		return p, nil
	}
	methods = append(methods, ssh.RetryableAuthMethod(ssh.PasswordCallback(password), 3))
	methods = append(methods, ssh.RetryableAuthMethod(ssh.KeyboardInteractive(func(name, instr string, qs []string, echos []bool) ([]string, error) {
		ans := make([]string, len(qs))
		for i, q := range qs {
			if strings.Contains(strings.ToLower(q), "password") {
				p, err := password()
				if err != nil {
					return nil, err
				}
				ans[i] = p
				continue
			}
			v, ok := pr.Secret(strings.TrimSpace(name+" "+instr), q)
			if !ok {
				return nil, errors.New("отменено")
			}
			ans[i] = v
		}
		return ans, nil
	}), 3))

	cc := &ssh.ClientConfig{
		User:            cfg.User,
		Auth:            methods,
		HostKeyCallback: hostKeyCB,
		Timeout:         20 * time.Second,
		ClientVersion:   "SSH-2.0-GoTerm_1.0",
	}
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cc)
	if err != nil {
		conn.Close()
		if strings.Contains(err.Error(), "unable to authenticate") {
			return nil, errors.New("аутентификация не удалась: неверный логин, пароль или ключ")
		}
		return nil, err
	}
	conn.SetDeadline(time.Time{})
	client := ssh.NewClient(c, chans, reqs)
	progress(StageShell)

	s, err := client.NewSession()
	if err != nil {
		client.Close()
		return nil, err
	}
	modes := ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 115200, ssh.TTY_OP_OSPEED: 115200, ssh.IUTF8: 1}
	if err := s.RequestPty("xterm-256color", max(cfg.Rows, 1), max(cfg.Cols, 1), modes); err != nil {
		client.Close()
		return nil, err
	}
	s.Setenv("COLORTERM", "truecolor")
	s.Setenv("LANG", "en_US.UTF-8")
	stdin, err := s.StdinPipe()
	if err != nil {
		client.Close()
		return nil, err
	}
	pr2, pw := io.Pipe()
	s.Stdout = pw
	s.Stderr = pw
	if err := s.Shell(); err != nil {
		client.Close()
		return nil, err
	}
	res.client, res.session, res.stdin, res.out = client, s, stdin, pr2
	go func() {
		err := s.Wait()
		if err == nil {
			err = io.EOF
		}
		pw.CloseWithError(err)
		close(res.done)
	}()
	go func() { // keepalive
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-res.done:
				return
			case <-t.C:
				if _, _, err := client.SendRequest("keepalive@openssh.com", true, nil); err != nil {
					return
				}
			}
		}
	}()
	progress(StageReady)
	return res, nil
}

func (s *SSH) Read(p []byte) (int, error)  { return s.out.Read(p) }
func (s *SSH) Write(p []byte) (int, error) { return s.stdin.Write(p) }
func (s *SSH) Resize(cols, rows int) error { return s.session.WindowChange(rows, cols) }
func (s *SSH) Close() error {
	s.session.Close()
	return s.client.Close()
}

func loadSigners(cfg SSHConfig, pr Prompter) []ssh.Signer {
	var paths []string
	if cfg.KeyPath != "" {
		paths = []string{cfg.KeyPath}
	} else if home, err := os.UserHomeDir(); err == nil {
		for _, n := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
			paths = append(paths, filepath.Join(home, ".ssh", n))
		}
	}
	var out []ssh.Signer
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		sg, err := ssh.ParsePrivateKey(b)
		var pm *ssh.PassphraseMissingError
		if errors.As(err, &pm) {
			pass := cfg.Passphrase
			if pass == "" {
				if cfg.KeyPath == "" { // don't nag for default keys
					continue
				}
				v, ok := pr.Secret("Пароль ключа", filepath.Base(p))
				if !ok {
					continue
				}
				pass = v
			}
			sg, err = ssh.ParsePrivateKeyWithPassphrase(b, []byte(pass))
		}
		if err == nil {
			out = append(out, sg)
		}
	}
	return out
}

func checkHostKey(path, hostname string, remote net.Addr, key ssh.PublicKey, pr Prompter, res *SSH) error {
	if path == "" {
		return nil
	}
	os.MkdirAll(filepath.Dir(path), 0o700)
	if _, err := os.Stat(path); err != nil {
		os.WriteFile(path, nil, 0o600)
	}
	cb, err := knownhosts.New(path)
	if err != nil {
		return err
	}
	err = cb(hostname, remote, key)
	var ke *knownhosts.KeyError
	if err == nil {
		return nil
	}
	if !errors.As(err, &ke) {
		return err
	}
	fp := ssh.FingerprintSHA256(key)
	if len(ke.Want) > 0 {
		if !pr.Confirm("Ключ сервера изменился!", "Отпечаток "+key.Type()+": "+fp+"\nЭто может быть атака «человек посередине». Всё равно подключиться и запомнить новый ключ?") {
			return errors.New("ключ сервера не совпадает с сохранённым")
		}
		removeHost(path, hostname)
	} else {
		res.Notice = "Сервер добавлен в известные: " + key.Type() + " " + fp
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return nil
	}
	defer f.Close()
	fmt.Fprintln(f, knownhosts.Line([]string{knownhosts.Normalize(hostname)}, key))
	return nil
}

func removeHost(path, hostname string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	n := knownhosts.Normalize(hostname)
	var keep []string
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 0 && f[0] == n {
			continue
		}
		if strings.TrimSpace(l) != "" {
			keep = append(keep, l)
		}
	}
	os.WriteFile(path, []byte(strings.Join(keep, "\n")+"\n"), 0o600)
}
