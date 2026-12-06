package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Existing snapshot cursors are public checksums. They can address a tree
// page but cannot establish that this process verified its ancestry.
// Bind only server-issued continuations to that prior check. No registry
// grows with the number of users, tracks or pages. Restart invalidates all.
var bSnapshotPageSecret = sync.OnceValue(func() []byte {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		panic(err)
	}
	return key
})

func bSnapshotPageMAC(s *bTrackStore, height int64, hash, unit, purpose, expiry, cursor string) string {
	mac := hmac.New(sha256.New, bSnapshotPageSecret())
	_ = json.NewEncoder(mac).Encode([]any{"verified-snapshot-v1", s.dir, s.trackID, s.revision, height, hash, unit, purpose, expiry, cursor})
	return hex.EncodeToString(mac.Sum(nil))
}

func signBSnapshotPage(s *bTrackStore, height int64, hash, unit, purpose, cursor string) string {
	if cursor == "" {
		return ""
	}
	expiry := strconv.FormatInt(time.Now().Add(5*time.Minute).Unix(), 10)
	return expiry + "." + bSnapshotPageMAC(s, height, hash, unit, purpose, expiry, cursor) + "." + cursor
}

func openBSnapshotPage(s *bTrackStore, height int64, hash, unit, purpose, token string) (string, error) {
	if token == "" {
		return "", nil
	}
	expiry, body, _ := strings.Cut(token, ".")
	tag, cursor, ok := strings.Cut(body, ".")
	until, err := strconv.ParseInt(expiry, 10, 64)
	if len(token) > 512 || !ok || cursor == "" || err != nil || time.Now().Unix() >= until ||
		!hmac.Equal([]byte(tag), []byte(bSnapshotPageMAC(s, height, hash, unit, purpose, expiry, cursor))) {
		return "", fmt.Errorf("snapshot continuation changed or expired, restart the lookup")
	}
	return cursor, nil
}
