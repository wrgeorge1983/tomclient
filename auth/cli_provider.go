package auth

import (
	"fmt"
	"net/http"
)

// CLIAuthProvider implements AuthProvider for CLI using config and envvars
type CLIAuthProvider struct {
	config *Config
}

func NewCLIAuthProvider(cfg *Config) *CLIAuthProvider {
	return &CLIAuthProvider{config: cfg}
}

func (p *CLIAuthProvider) AddAuth(req *http.Request) error {
	switch p.config.AuthMode {
	case AuthModeNone:
		return nil

	case AuthModeAPIKey:
		key := p.config.APIKey
		if key == "" {
			return fmt.Errorf("auth_mode is 'api_key' but API key is not set")
		}
		header := "X-API-Key"
		if p.config.APIKeyHeader != "" {
			header = p.config.APIKeyHeader
		}
		req.Header.Set(header, key)
		return nil

	case AuthModeJWT:
		token, err := p.loadJWTToken()
		if err != nil {
			return fmt.Errorf("failed to get JWT token: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		return nil

	default:
		return fmt.Errorf("invalid auth_mode '%s'", p.config.AuthMode)
	}
}

func (p *CLIAuthProvider) loadJWTToken() (string, error) {
	t, err := LoadToken(p.config.ConfigDir)
	if err != nil {
		return "", fmt.Errorf("failed to load token: %w", err)
	}

	// Require an ID token for OIDC
	if t.IDToken == "" {
		return "", fmt.Errorf("no id_token present; ensure 'openid' scope and re-authenticate")
	}

	if t.IsValid() {
		return t.IDToken, nil
	}

	if !t.canRefresh(p.config) {
		return "", fmt.Errorf("token expired and no refresh token available; please re-authenticate with 'tomclient auth login'")
	}
	return p.refreshJWTToken()
}

// refreshJWTToken gets a new ID token, or the one that another process got
// while this one waited. Providers accept a refresh token only once, and may
// end the login when one is sent again.
func (p *CLIAuthProvider) refreshJWTToken() (string, error) {
	var idToken string
	err := withTokenLock(p.config.ConfigDir, func() error {
		t, err := LoadToken(p.config.ConfigDir)
		if err != nil {
			return fmt.Errorf("failed to load token: %w", err)
		}
		if t.IsValid() {
			idToken = t.IDToken
			return nil
		}

		refreshResponse, err := RefreshAccessToken(p.config, t.RefreshToken)
		if err != nil {
			return fmt.Errorf("failed to refresh access token: %w", err)
		}
		if err := saveToken(refreshResponse, p.config.ConfigDir, p.config.OAuthProvider); err != nil {
			return fmt.Errorf("failed to save refreshed token: %w", err)
		}
		idToken = refreshResponse.IDToken
		return nil
	})
	return idToken, err
}
