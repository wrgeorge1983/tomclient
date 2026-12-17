package auth

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// tokenServer is an OIDC provider that accepts each refresh token once, and
// ends the login when one is sent again.
type tokenServer struct {
	*httptest.Server

	mu        sync.Mutex
	current   int
	refreshes int
	revoked   bool

	// When set, a refresh signals started and then waits for release.
	started, release chan struct{}
}

func newTokenServer(t *testing.T) *tokenServer {
	s := &tokenServer{}
	mux := http.NewServeMux()
	mux.HandleFunc("/discovery", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(OIDCDiscovery{
			AuthorizationEndpoint: s.URL + "/authorize",
			TokenEndpoint:         s.URL + "/token",
		})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if s.started != nil {
			s.started <- struct{}{}
			<-s.release
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if r.FormValue("refresh_token") != refreshToken(s.current) {
			s.revoked = true
		}
		if s.revoked {
			http.Error(w, `{"error": "invalid_grant"}`, http.StatusBadRequest)
			return
		}
		s.current++
		s.refreshes++
		json.NewEncoder(w).Encode(TokenResponse{
			AccessToken:  "access",
			IDToken:      idToken(5 * time.Minute),
			ExpiresIn:    3600,
			RefreshToken: refreshToken(s.current),
		})
	})
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func refreshToken(n int) string {
	return fmt.Sprintf("refresh-%d", n)
}

func idToken(lifetime time.Duration) string {
	claims := fmt.Sprintf(`{"exp": %d, "jti": %d}`, time.Now().Add(lifetime).Unix(), time.Now().UnixNano())
	return "header." + base64.RawURLEncoding.EncodeToString([]byte(claims)) + ".signature"
}

func storeToken(t *testing.T, dir, idToken, refreshToken string) {
	t.Helper()
	token := &TokenResponse{IDToken: idToken, ExpiresIn: 3600, RefreshToken: refreshToken}
	if err := SaveToken(token, dir, "oidc"); err != nil {
		t.Fatal(err)
	}
}

func refreshConfig(s *tokenServer, dir string) *Config {
	return &Config{
		ConfigDir:         dir,
		AuthMode:          AuthModeJWT,
		OAuthProvider:     "oidc",
		OAuthDiscoveryURL: s.URL + "/discovery",
		OAuthUseRefresh:   true,
	}
}

func TestSimultaneousRequestsShareOneRefresh(t *testing.T) {
	server := newTokenServer(t)
	dir := t.TempDir()
	config := refreshConfig(server, dir)

	for round := 1; round <= 3; round++ {
		storeToken(t, dir, idToken(-time.Minute), refreshToken(server.current))

		headers := make([]string, 20)
		errs := make([]error, len(headers))
		var wg sync.WaitGroup
		for i := range headers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				req, _ := http.NewRequest("GET", "http://tom.invalid", nil)
				errs[i] = NewCLIAuthProvider(config).AddAuth(req)
				headers[i] = req.Header.Get("Authorization")
			}()
		}
		wg.Wait()

		for i := range headers {
			if errs[i] != nil {
				t.Fatalf("round %d: %v", round, errs[i])
			}
			if headers[i] != headers[0] {
				t.Fatalf("round %d: requests were sent with different tokens", round)
			}
		}
		if server.refreshes != round {
			t.Fatalf("round %d: %d refreshes in all", round, server.refreshes)
		}
	}
}

func TestLoginDuringRefreshIsKept(t *testing.T) {
	server := newTokenServer(t)
	server.started, server.release = make(chan struct{}), make(chan struct{})
	dir := t.TempDir()
	storeToken(t, dir, idToken(-time.Minute), refreshToken(0))

	refreshed := make(chan error)
	go func() {
		_, err := NewCLIAuthProvider(refreshConfig(server, dir)).loadJWTToken()
		refreshed <- err
	}()
	<-server.started

	saved := make(chan error)
	go func() {
		saved <- SaveToken(&TokenResponse{IDToken: idToken(time.Hour), RefreshToken: "new-login"}, dir, "oidc")
	}()
	select {
	case <-saved:
		t.Error("login was saved while a refresh was in progress")
		close(server.release)
		<-refreshed
		return
	case <-time.After(100 * time.Millisecond):
	}

	close(server.release)
	if err := <-refreshed; err != nil {
		t.Fatal(err)
	}
	if err := <-saved; err != nil {
		t.Fatal(err)
	}
	token, err := LoadToken(dir)
	if err != nil {
		t.Fatal(err)
	}
	if token.RefreshToken != "new-login" {
		t.Errorf("the refresh replaced the new login with %q", token.RefreshToken)
	}
}

func TestSaveTokenLeavesOnlyPrivateFiles(t *testing.T) {
	dir := t.TempDir()
	storeToken(t, dir, idToken(time.Hour), "refresh")
	storeToken(t, dir, idToken(time.Hour), "refresh")

	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, file := range files {
		names = append(names, file.Name())
		info, err := os.Stat(filepath.Join(dir, file.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if os.PathSeparator == '/' && info.Mode().Perm() != 0600 {
			t.Errorf("%s has mode %v", file.Name(), info.Mode())
		}
	}
	if got := strings.Join(names, " "); got != "token.json token.lock" {
		t.Errorf("config directory holds %s", got)
	}
}

func TestExpiryIsTheIDTokens(t *testing.T) {
	token := StoredToken{IDToken: idToken(5 * time.Minute), ExpiresAt: time.Now().Add(time.Hour)}
	if left := time.Until(token.Expiry()); left > 5*time.Minute || left < 4*time.Minute {
		t.Errorf("token expires in %v", left)
	}

	token.IDToken = "unreadable"
	if token.IsValid() {
		t.Error("a token with no readable expiry counts as valid")
	}
}

func TestNeedsLogin(t *testing.T) {
	expired, valid := idToken(-time.Minute), idToken(time.Hour)
	for name, test := range map[string]struct {
		token      StoredToken
		useRefresh bool
		want       bool
	}{
		"valid":                 {StoredToken{IDToken: valid}, false, false},
		"expired":               {StoredToken{IDToken: expired}, true, true},
		"refreshable":           {StoredToken{IDToken: expired, RefreshToken: "r"}, true, false},
		"refresh turned off":    {StoredToken{IDToken: expired, RefreshToken: "r"}, false, true},
		"refresh token expired": {StoredToken{IDToken: expired, RefreshToken: "r", RefreshExpiresAt: time.Now().Add(-time.Minute)}, true, true},
	} {
		if got := test.token.NeedsLogin(&Config{OAuthUseRefresh: test.useRefresh}); got != test.want {
			t.Errorf("%s: NeedsLogin is %v", name, got)
		}
	}
}
