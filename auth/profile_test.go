package auth

import (
	"testing"
	"time"
)

func TestNamedProfileIsUsedWithoutChangingTheActiveOne(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TOM_API_URL", "")
	for _, name := range []string{"one", "two"} {
		if err := SaveProfile(&Config{APIURL: "http://" + name, AuthMode: AuthModeNone}, dir, name); err != nil {
			t.Fatal(err)
		}
	}
	if err := SetCurrentProfile(dir, "one"); err != nil {
		t.Fatal(err)
	}

	for profile, want := range map[string]string{"": "http://one", "two": "http://two"} {
		cfg, err := LoadConfigForProfile(dir, profile)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.APIURL != want {
			t.Errorf("profile %q: got %s, want %s", profile, cfg.APIURL, want)
		}
	}

	if _, err := LoadConfigForProfile(dir, "three"); err == nil {
		t.Error("expected an error for a profile that does not exist")
	}
}

func TestInventoryCacheBelongsToOneServer(t *testing.T) {
	dir := t.TempDir()
	if err := SaveInventoryCache(dir, "http://one", []string{"r1"}, time.Hour); err != nil {
		t.Fatal(err)
	}

	if cache, err := LoadInventoryCache(dir, "http://one"); err != nil || cache == nil {
		t.Errorf("got %v, %v", cache, err)
	}
	if cache, err := LoadInventoryCache(dir, "http://two"); err != nil || cache != nil {
		t.Errorf("got %v, %v", cache, err)
	}
}

func TestResolveDNSIsOffUnlessTheProfileOrEnvironmentTurnsItOn(t *testing.T) {
	dir := t.TempDir()
	for name, resolve := range map[string]bool{"off": false, "on": true} {
		if err := SaveProfile(&Config{AuthMode: AuthModeNone, ResolveDNS: resolve}, dir, name); err != nil {
			t.Fatal(err)
		}
	}

	cases := []struct {
		profile, environment string
		want                 bool
	}{
		{"off", "", false},
		{"on", "", true},
		{"off", "true", true},
		{"on", "false", false},
	}
	for _, c := range cases {
		t.Setenv("TOM_RESOLVE_DNS", c.environment)
		cfg, err := LoadConfigForProfile(dir, c.profile)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.ResolveDNS != c.want {
			t.Errorf("profile %s, environment %q: got %v", c.profile, c.environment, cfg.ResolveDNS)
		}
	}
}
