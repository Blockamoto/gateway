package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
)

// A port alone is not an identity. The browser namespace separates definitions
// if a later profile is allocated the same port. Never store user code here.
type browserOrigin struct {
	Port      int    `json:"port"`
	Namespace string `json:"namespace"`
}

func listenProfileHTTP(dir, address string, explicit bool) (net.Listener, string, error) {
	path := filepath.Join(dir, "browser-origin.json")
	var saved browserOrigin
	info, err := os.Lstat(path)
	fresh := errors.Is(err, os.ErrNotExist)
	if !fresh {
		if err == nil && info.Mode().IsRegular() && info.Size() <= 256 {
			var data []byte
			data, err = os.ReadFile(path)
			if err == nil {
				err = json.Unmarshal(data, &saved)
			}
		} else {
			err = fmt.Errorf("invalid profile origin file")
		}
		_, decode := hex.DecodeString(saved.Namespace)
		if err != nil || saved.Port < 1024 || saved.Port > 65535 || len(saved.Namespace) != 32 || decode != nil {
			if !explicit {
				return nil, "", fmt.Errorf("cannot verify browser-origin.json. Restore the original profile file or use an explicit -http address")
			}
			saved = browserOrigin{}
		}
	}
	pinned := net.JoinHostPort("127.0.0.1", strconv.Itoa(saved.Port))
	if !explicit {
		address = pinned
	}
	ln, err := net.Listen("tcp", address)
	if err != nil {
		if !explicit && !fresh {
			return nil, "", fmt.Errorf("Gateway cannot open the saved browser address %s. Close the other listener and retry. Your Table definitions remain at that address. %w", address, err)
		}
		return nil, "", err
	}
	if explicit {
		if ln.Addr().String() == pinned {
			return ln, saved.Namespace, nil
		}
		return ln, "", nil
	}
	if fresh {
		var token [16]byte
		if _, err = rand.Read(token[:]); err == nil {
			saved = browserOrigin{ln.Addr().(*net.TCPAddr).Port, hex.EncodeToString(token[:])}
			data, _ := json.Marshal(saved)
			err = atomicWriteBytes(path, data)
		}
		if err != nil {
			ln.Close()
			return nil, "", fmt.Errorf("cannot save the browser address for this profile: %w", err)
		}
	}
	return ln, saved.Namespace, nil
}
