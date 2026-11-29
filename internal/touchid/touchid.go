// Package touchid stores repository passwords in the macOS login Keychain and
// releases them after a Touch ID (or Apple Watch) check. Only the vault
// password is stored; mpm uses it exactly as if it had been typed.
package touchid

import (
	"errors"
	"path/filepath"
)

var (
	// ErrUnavailable means Touch ID cannot be used: no hardware, no GUI
	// session, or a build without cgo/macOS support.
	ErrUnavailable = errors.New("touch ID unavailable")
	// ErrCancelled means the user cancelled or chose to type the password.
	ErrCancelled = errors.New("touch ID cancelled")
	// ErrNotFound means no password is stored for the repository.
	ErrNotFound = errors.New("no stored password")
)

// Unlocker is what mpm's password lookup needs; *Keyring implements it.
type Unlocker interface {
	Available() bool
	Enabled(repo string) bool
	Get(repo string) (string, error)
	Set(repo, password string) error
	Remove(repo string) error
}

// Keyring stores vault passwords for the repositories under one root.
type Keyring struct{ root string }

var _ Unlocker = (*Keyring)(nil)

// New returns a Keyring for the repository root. Items are keyed by the
// absolute root so different roots never collide.
func New(root string) *Keyring {
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	return &Keyring{root: root}
}

func (k *Keyring) account(repo string) string { return filepath.Join(k.root, repo) }
