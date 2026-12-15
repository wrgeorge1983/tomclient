package cmd

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"
)

// deviceTarget is what to call a device the user named when asking Tom for it:
// the name itself or, when names are to be resolved, its address.
func deviceTarget(name string) (string, error) {
	if !resolve {
		return name, nil
	}
	return resolveAddress(name)
}

// resolveAddress looks a name up in DNS on this machine. It takes the IPv4
// address if there is one, and refuses to choose between several.
func resolveAddress(name string) (string, error) {
	if address, err := netip.ParseAddr(name); err == nil {
		return address.String(), nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	found, err := net.DefaultResolver.LookupNetIP(ctx, "ip", name)
	if err != nil {
		return "", fmt.Errorf("cannot resolve %s: %w; for a name from Tom's inventory, use --resolve=false", name, err)
	}

	var v4, v6 []string
	for _, address := range found {
		if address = address.Unmap(); address.Is4() {
			v4 = append(v4, address.String())
		} else {
			v6 = append(v6, address.String())
		}
	}
	addresses := v4
	if len(addresses) == 0 {
		addresses = v6
	}
	if len(addresses) != 1 {
		return "", fmt.Errorf("%s has more than one address, use one of them: %s", name, strings.Join(addresses, ", "))
	}
	return addresses[0], nil
}
