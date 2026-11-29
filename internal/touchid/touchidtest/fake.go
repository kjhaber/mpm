// Package touchidtest provides an in-memory touchid.Unlocker for tests.
package touchidtest

import "github.com/kjhaber/mpm/internal/touchid"

// Fake is a map-backed Unlocker.
type Fake struct {
	Avail  bool
	Items  map[string]string // repo -> password
	GetErr error             // returned by Get when non-nil
	Gets   int               // number of Get calls
}

var _ touchid.Unlocker = (*Fake)(nil)

// NewFake returns an available Fake with no stored passwords.
func NewFake() *Fake { return &Fake{Avail: true, Items: map[string]string{}} }

// Available reports f.Avail.
func (f *Fake) Available() bool { return f.Avail }

// Enabled reports whether a password is stored for repo.
func (f *Fake) Enabled(repo string) bool { _, ok := f.Items[repo]; return ok }

// Get returns GetErr if set, else the stored password or touchid.ErrNotFound.
func (f *Fake) Get(repo string) (string, error) {
	f.Gets++
	if f.GetErr != nil {
		return "", f.GetErr
	}
	pw, ok := f.Items[repo]
	if !ok {
		return "", touchid.ErrNotFound
	}
	return pw, nil
}

// Set stores password for repo, or fails with touchid.ErrUnavailable.
func (f *Fake) Set(repo, password string) error {
	if !f.Avail {
		return touchid.ErrUnavailable
	}
	f.Items[repo] = password
	return nil
}

// Remove deletes any stored password for repo.
func (f *Fake) Remove(repo string) error { delete(f.Items, repo); return nil }
