package auth

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type TokenResponse struct {
	AccessToken           string `json:"access_token"`
	IDToken               string `json:"id_token"`
	TokenType             string `json:"token_type"`
	ExpiresIn             int    `json:"expires_in"`
	RefreshToken          string `json:"refresh_token,omitempty"`
	RefreshTokenExpiresIn int    `json:"refresh_token_expires_in,omitempty"`
	RefreshExpiresIn      int    `json:"refresh_expires_in,omitempty"`
}

type StoredToken struct {
	AccessToken      string    `json:"access_token"`
	IDToken          string    `json:"id_token"`
	TokenType        string    `json:"token_type"`
	ExpiresIn        int       `json:"expires_in"`
	ObtainedAt       time.Time `json:"obtained_at"`
	ExpiresAt        time.Time `json:"expires_at"`
	RefreshToken     string    `json:"refresh_token,omitempty"`
	RefreshExpiresIn int       `json:"refresh_expires_in,omitempty"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at,omitempty"`
	Provider         string    `json:"provider,omitempty"`
}

func GetTokenPath(configDir string) string {
	if configDir == "" {
		configDir = GetConfigDir()
	}
	return filepath.Join(configDir, "token.json")
}

// SaveToken stores the token, after any refresh in progress has finished.
func SaveToken(token *TokenResponse, configDir string, provider string) error {
	return withTokenLock(configDir, func() error {
		return saveToken(token, configDir, provider)
	})
}

// saveToken stores the token. The caller holds the token lock.
func saveToken(token *TokenResponse, configDir string, provider string) error {
	if configDir == "" {
		configDir = GetConfigDir()
	}

	// Preserve existing refresh_token if server does not return a new one
	var existingRefresh string
	var existingRefreshExpiresAt time.Time
	if existing, err := LoadToken(configDir); err == nil && existing != nil {
		existingRefresh = existing.RefreshToken
		existingRefreshExpiresAt = existing.RefreshExpiresAt
	}

	refresh := token.RefreshToken
	if refresh == "" {
		refresh = existingRefresh
	}

	// Determine refresh expiry
	refreshExpiresIn := token.RefreshTokenExpiresIn
	if refreshExpiresIn == 0 {
		refreshExpiresIn = token.RefreshExpiresIn
	}
	var refreshExpiresAt time.Time
	if refreshExpiresIn > 0 {
		refreshExpiresAt = time.Now().Add(time.Duration(refreshExpiresIn) * time.Second)
	} else if refresh != "" && refresh == existingRefresh {
		refreshExpiresAt = existingRefreshExpiresAt
	}

	stored := StoredToken{
		AccessToken:      token.AccessToken,
		IDToken:          token.IDToken,
		TokenType:        token.TokenType,
		ExpiresIn:        token.ExpiresIn,
		ObtainedAt:       time.Now(),
		ExpiresAt:        time.Now().Add(time.Duration(token.ExpiresIn) * time.Second),
		Provider:         provider,
		RefreshToken:     refresh,
		RefreshExpiresIn: refreshExpiresIn,
		RefreshExpiresAt: refreshExpiresAt,
	}

	data, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal token: %w", err)
	}

	tokenPath := GetTokenPath(configDir)
	if err := writeFileAtomic(tokenPath, data); err != nil {
		return fmt.Errorf("failed to write token file: %w", err)
	}

	return nil
}

func LoadToken(configDir string) (*StoredToken, error) {
	tokenPath := GetTokenPath(configDir)

	data, err := os.ReadFile(tokenPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("not authenticated - run 'tomclient auth login' first")
		}
		return nil, fmt.Errorf("failed to read token file: %w", err)
	}

	var token StoredToken
	if err := json.Unmarshal(data, &token); err != nil {
		return nil, fmt.Errorf("failed to parse token file: %w", err)
	}

	return &token, nil
}

// Expiry returns when the token sent to Tom expires. That is the ID token,
// which can expire well before the access token that ExpiresAt describes.
func (t *StoredToken) Expiry() time.Time {
	if t.IDToken == "" {
		return t.ExpiresAt
	}
	// The zero time, when there is no exp to read, counts as expired.
	exp, _ := parseJWTExp(t.IDToken)
	return exp
}

// IsValid returns whether the token sent to Tom has over a minute left.
func (t *StoredToken) IsValid() bool {
	return time.Now().Before(t.Expiry().Add(-60 * time.Second))
}

func (t *StoredToken) canRefresh(config *Config) bool {
	return config.OAuthUseRefresh && t.RefreshToken != ""
}

// NeedsLogin returns whether the token has expired with no way to refresh it.
func (t *StoredToken) NeedsLogin(config *Config) bool {
	if t.IsValid() {
		return false
	}
	refreshExpired := !t.RefreshExpiresAt.IsZero() && time.Now().After(t.RefreshExpiresAt)
	return refreshExpired || !t.canRefresh(config)
}

// GetToken returns the ID token; we no longer fall back to access tokens.
func (t *StoredToken) GetToken() string {
	return t.IDToken
}

// parseJWTExp extracts the exp claim from a JWT without verification.
func parseJWTExp(jwt string) (time.Time, bool) {
	parts := strings.Split(jwt, ".")
	if len(parts) < 2 {
		return time.Time{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}, false
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return time.Time{}, false
	}
	if claims.Exp == 0 {
		return time.Time{}, false
	}
	return time.Unix(claims.Exp, 0), true
}

// DeleteToken removes the token, after any refresh in progress has finished.
func DeleteToken(configDir string) error {
	return withTokenLock(configDir, func() error {
		tokenPath := GetTokenPath(configDir)
		if err := os.Remove(tokenPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("failed to delete token file: %w", err)
		}
		return nil
	})
}
