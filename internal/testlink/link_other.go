//go:build !windows

package testlink

import "testing"

func platformLink(t testing.TB, target, link string, err error) {
	t.Helper()
	t.Fatal(err)
}
