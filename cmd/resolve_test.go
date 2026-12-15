package cmd

import "testing"

func TestDeviceTarget(t *testing.T) {
	defer func() { resolve = false }()

	cases := []struct {
		resolve    bool
		name, want string
	}{
		{false, "localhost", "localhost"},
		{true, "localhost", "127.0.0.1"},
		{true, "192.0.2.1", "192.0.2.1"},
	}
	for _, c := range cases {
		resolve = c.resolve
		got, err := deviceTarget(c.name)
		if err != nil || got != c.want {
			t.Errorf("resolve %v, %s: got %q, %v", c.resolve, c.name, got, err)
		}
	}

	resolve = true
	if got, err := deviceTarget("no-such-device.invalid"); err == nil {
		t.Errorf("got %q for a name that does not resolve", got)
	}
}
