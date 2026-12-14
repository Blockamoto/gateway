package main

import (
	"bufio"
	"context"
	"crypto/subtle"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
)

// The Android activity owns a child process. Other applications on the same
// device can reach loopback, so require the WebView's per-launch session too.
var tableMobileBuild string

func mobileHandler(next http.Handler, session string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("GatewayMobile")
		if err != nil || len(session) != 64 || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(session)) != 1 {
			http.Error(w, "Private Gateway session required", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *app) attachMobile(server *http.Server) error {
	session := os.Getenv("GATEWAY_MOBILE_SESSION")
	os.Unsetenv("GATEWAY_MOBILE_SESSION")
	if len(session) != 64 {
		return fmt.Errorf("missing mobile session")
	}
	server.Handler = mobileHandler(server.Handler, session)
	// Android can reclaim the activity process without calling onDestroy.
	// The private stdin pipe closes even in that case.
	go func() {
		a.mobileDNS.read(os.Stdin)
		a.quitRuntime()
	}()
	return nil
}

func mobileSource(s *appSettings) {
	s.CoreDisabled, s.CoreMountDisabled, s.PrepareMountedFiles = true, true, false
}

// The host sends a choice only when the owner finishes native onboarding.
// Later launches retain edits from Settings, including an explicit pause.
func (a *app) prepareMobile(choice, session string) error {
	if len(session) != 64 {
		return fmt.Errorf("missing mobile session")
	}
	a.mobileDNS = &mobileResolver{output: os.Stdout}
	switch choice {
	case "":
		if a.settings.CoreDisabled && a.settings.CoreMountDisabled && !a.settings.PrepareMountedFiles {
			return nil
		}
		return a.updateSettings(mobileSource)
	case "offline", "peers", "sync":
		return a.updateSettings(func(s *appSettings) {
			mobileSource(s)
			s.Onboarded = true
			s.NetworkDisabled = choice == "offline"
			s.NetworkDisabledByCore = false
			s.HeadersPaused = choice != "sync"
		})
	default:
		return fmt.Errorf("invalid mobile setup choice")
	}
}

// The pure-Go Android client cannot rely on /etc/resolv.conf. Ask the
// activity's system resolver for the existing Bitcoin bootstrap names only.
// The pipe is private to the child. No DNS listener or public resolver is added.
type mobileResolver struct {
	output  io.Writer
	pending sync.Map
}

func (m *mobileResolver) lookup(ctx context.Context, seed string) ([]net.IPAddr, error) {
	answer := make(chan []net.IPAddr, 1)
	if _, busy := m.pending.LoadOrStore(seed, answer); busy {
		return nil, fmt.Errorf("lookup already in progress")
	}
	defer m.pending.Delete(seed)
	if _, err := fmt.Fprintln(m.output, "GatewayDNS", seed); err != nil {
		return nil, err
	}
	select {
	case ips := <-answer:
		return ips, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (m *mobileResolver) read(input io.Reader) {
	lines := bufio.NewScanner(input)
	for lines.Scan() {
		parts := strings.Fields(lines.Text())
		if len(parts) == 0 {
			continue
		}
		dest, ok := m.pending.Load(parts[0])
		if !ok {
			continue
		}
		var ips []net.IPAddr
		for _, raw := range parts[1:] {
			if ip := net.ParseIP(raw); ip != nil && ip.IsGlobalUnicast() && !ip.IsPrivate() {
				ips = append(ips, net.IPAddr{IP: ip})
			}
		}
		select {
		case dest.(chan []net.IPAddr) <- ips:
		default:
		}
	}
}

// Only static stage names reach the diagnostic screen. Never send raw paths,
// settings, peer addresses or session tokens to the UI.
func mobileStage(stage string) {
	if tableMobileBuild != "" {
		fmt.Println("GatewayStage", stage)
	}
}
