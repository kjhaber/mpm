//go:build !darwin || !cgo

package touchid

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestStubIsUnavailable(t *testing.T) {
	k := New(t.TempDir())
	if k.Available() {
		t.Fatal("stub reports available")
	}
	if k.Enabled("r") {
		t.Fatal("stub reports enabled")
	}
	if _, err := k.Get("r"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Get: %v", err)
	}
	if err := k.Set("r", "pw"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Set: %v", err)
	}
	if err := k.Remove("r"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
}

func TestAccountIsAbsolute(t *testing.T) {
	a := New("rel").account("r")
	if !filepath.IsAbs(a) || !strings.HasSuffix(a, filepath.Join("rel", "r")) {
		t.Fatalf("account %q", a)
	}
}
