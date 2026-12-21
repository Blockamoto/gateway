// Package testlink creates real filesystem fixtures for Gateway ownership
// tests. Callers supply fresh paths beneath their own temporary directories.
package testlink

import (
	"os"
	"testing"
)

// Make prefers a symbolic link. Only Windows' missing symlink privilege may
// select native alternatives. A filesystem unable to represent the fixture
// fails the test instead of silently passing a partial release check.
func Make(t testing.TB, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		platformLink(t, target, link, err)
	}
}
