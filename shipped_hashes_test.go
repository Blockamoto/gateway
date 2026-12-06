package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestShippedHashSnapshotPinsRecordsAndValidatesSource(t *testing.T) {
	dir := t.TempDir()
	bootstrap := filepath.Join(dir, "bootstrap")
	if err := os.Mkdir(bootstrap, 0700); err != nil {
		t.Fatal(err)
	}
	src, _ := baselineFixture065(t)
	genesis, one := hash256(src[:80]), hash256(src[80:])
	data := append(genesis[:], one[:]...)
	origPin := releaseHashSnapshotSHA256
	t.Cleanup(func() { releaseHashSnapshotSHA256 = origPin })
	digest := sha256.Sum256(data)
	releaseHashSnapshotSHA256 = hex.EncodeToString(digest[:])
	m := hashSnapshotMetadata{Schema: 1, Network: "mainnet", Format: hashSnapshotFormat, Count: 2, SHA256: releaseHashSnapshotSHA256, TipHash: reverseHex(one[:])}
	write := func(name string, raw []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bootstrap, name), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	meta, _ := json.Marshal(m)
	write("hashes-mainnet.bin", data)
	write("hashes-mainnet.json", meta)
	got, _, err := readShippedHashes(dir)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("read: %v", err)
	}
	source := filepath.Join(bootstrap, "source.bin")
	write("source.bin", src)
	if err = verifyHashSnapshotSource(source, got); err != nil {
		t.Fatal(err)
	}
	src[159] ^= 1
	write("source.bin", src)
	badHash := hash256(src[80:])
	altered := append(genesis[:], badHash[:]...)
	if err = verifyHashSnapshotSource(source, altered); err == nil {
		t.Fatal("non-consensus source accepted")
	}
	digest = sha256.Sum256(altered)
	m.SHA256, m.TipHash = hex.EncodeToString(digest[:]), reverseHex(badHash[:])
	meta, _ = json.Marshal(m)
	write("hashes-mainnet.bin", altered)
	write("hashes-mainnet.json", meta)
	if _, _, err = readShippedHashes(dir); err == nil {
		t.Fatal("replacing sidecar and metadata bypassed executable pin")
	}
}

func TestShippedHashProfileCanOptIntoHeaderVerification(t *testing.T) {
	block := mainnetBlockOne(t)
	genesis, _ := hex.DecodeString(genesisHeaderHex)
	zero, one := hash256(genesis), hash256(block[:80])
	a := independentTestApp(t)
	// The fixture normally creates genesis. Model a freshly launched hash-only package.
	if err := os.Remove(a.headersPath); err != nil {
		t.Fatal(err)
	}
	a.shippedHashes = append(zero[:], one[:]...)
	a.primeHeaderStatus()
	if !mustLoadSettings(t, a).HeadersPaused {
		t.Fatal("fresh hash profile automatically syncs full headers")
	}
	st := a.getStatus()
	if !st.Ready || st.HeaderCount != 0 || st.HeaderHeight != -1 {
		t.Fatalf("fresh status %+v", st)
	}
	target, err := a.resolveBlockTarget("1")
	if err != nil || target.HashDisplay != reverseHex(one[:]) || target.LocalHeader || target.ChainAuthority != shippedHashAuthority {
		t.Fatalf("shipped target %+v %v", target, err)
	}
	addr := ordinaryFixture051(t, block, "")
	a.network.add(addr, "manual_bitcoin", 0)
	a.network.start()
	eventually051(t, func() bool { return len(a.network.listSessions()) == 1 })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.syncIndependentHeaders(ctx); err != nil {
		t.Fatal(err)
	}
	target, err = a.resolveBlockTarget("1")
	if err != nil || !target.LocalHeader || target.ChainAuthority != "bod_headers" || target.HashDisplay != reverseHex(one[:]) {
		t.Fatalf("verified target %+v %v", target, err)
	}
	retained, err := os.ReadFile(a.headersPath)
	if err != nil || !bytes.Equal(retained, append(genesis, block[:80]...)) {
		t.Fatal("optional sync did not retain the exact headers", err)
	}
	b := &app{headersPath: a.headersPath, dataDir: a.dataDir, shippedHashes: a.shippedHashes}
	b.primeHeaderStatus()
	if b.getStatus().HeaderCount != 2 {
		t.Fatal("existing headers were lost on restart")
	}
}

func TestDamagedShippedHashesKeepVerificationOptional(t *testing.T) {
	dir := t.TempDir()
	a := &app{dataDir: dir, headersPath: filepath.Join(dir, "headers.bin"), status: appStatus{HashSnapshotError: "snapshot digest mismatch"}}
	if !mustLoadSettings(t, a).HeadersPaused {
		t.Fatal("damaged hash delivery automatically enabled historical sync")
	}
	a.primeHeaderStatus()
	st := a.getStatus()
	if st.Ready || st.HeaderCount != 0 || st.HeaderHeight != -1 || st.Message != st.HashSnapshotError {
		t.Fatalf("damaged delivery status: %+v", st)
	}
	if _, err := os.Stat(a.headersPath); !os.IsNotExist(err) {
		t.Fatalf("header file created: %v", err)
	}
}
