// Package sess provides terminal sessions: SSH and local ConPTY shells.
package sess

import "io"

// Session is a running interactive terminal session.
type Session interface {
	io.ReadWriter
	Resize(cols, rows int) error
	Close() error
}

// Stage of an SSH connection, used for the connection animation.
type Stage int

const (
	StageDial Stage = iota
	StageHandshake
	StageAuth
	StageShell
	StageReady
)

// Prompter asks the user for input during connection. Calls block.
type Prompter interface {
	// Secret asks for a password/passphrase. ok=false means cancelled.
	Secret(title, message string) (value string, ok bool)
	// Confirm asks a yes/no question.
	Confirm(title, message string) bool
}
