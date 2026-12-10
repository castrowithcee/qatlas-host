package vpnhub

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
)

// LatestHandshakes reads when each peer of the interface last made contact, by public key in unix seconds; nil when
// it cannot be read, as without root, since only root reads the interface.
func LatestHandshakes(ctx context.Context) map[string]int64 {
	out, err := exec.CommandContext(ctx, "wg", "show", Interface, "latest-handshakes").Output()
	if err != nil {
		return nil
	}
	seen := map[string]int64{}
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.Fields(line); len(f) == 2 {
			if n, err := strconv.ParseInt(f[1], 10, 64); err == nil {
				seen[f[0]] = n
			}
		}
	}
	return seen
}
