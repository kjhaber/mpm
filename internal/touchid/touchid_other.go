//go:build !darwin || !cgo

package touchid

// Available reports false: Touch ID needs a macOS build with cgo.
func (k *Keyring) Available() bool { return false }

// Enabled reports false: nothing can be stored without Touch ID support.
func (k *Keyring) Enabled(string) bool { return false }

// Get always fails with ErrUnavailable.
func (k *Keyring) Get(string) (string, error) { return "", ErrUnavailable }

// Set always fails with ErrUnavailable.
func (k *Keyring) Set(string, string) error { return ErrUnavailable }

// Remove is a no-op: nothing is ever stored.
func (k *Keyring) Remove(string) error { return nil }
