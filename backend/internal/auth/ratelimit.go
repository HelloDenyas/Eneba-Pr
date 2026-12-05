package auth

import (
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const limitWindow = 15 * time.Minute

type attemptWindow struct {
	count     int
	expiresAt time.Time
}

type rateLimiter struct {
	mu       sync.Mutex
	entries  map[string]attemptWindow
	sweepAt  time.Time
	limit    int
	maxPeers int
}

func newRateLimiter(limit, maxPeers int) *rateLimiter {
	return &rateLimiter{entries: make(map[string]attemptWindow), limit: limit, maxPeers: maxPeers}
}

// take returns zero when allowed or the delay before the client should retry.
func (l *rateLimiter) take(peer string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	if !now.Before(l.sweepAt) {
		for key, entry := range l.entries {
			if !now.Before(entry.expiresAt) {
				delete(l.entries, key)
			}
		}
		l.sweepAt = now.Add(time.Minute)
	}

	window, exists := l.entries[peer]
	if !exists && len(l.entries) >= l.maxPeers {
		return l.sweepAt.Sub(now)
	}
	if !now.Before(window.expiresAt) {
		window = attemptWindow{expiresAt: now.Add(limitWindow)}
	}
	if window.count >= l.limit {
		return window.expiresAt.Sub(now)
	}
	window.count++
	l.entries[peer] = window
	return 0
}

func peerAddress(remoteAddr string) string {
	peer, err := netip.ParseAddrPort(remoteAddr)
	if err != nil {
		return "unknown"
	}
	return rateAddress(peer.Addr().Unmap().WithZone(""))
}

func rateAddress(ip netip.Addr) string {
	if ip.Is6() {
		return netip.PrefixFrom(ip, 64).Masked().String()
	}
	return ip.String()
}

// Render's public Free service port only receives external requests via its edge.
// Use matching Cloudflare visitor headers only on that explicitly enabled service,
// and never choose a position from the caller-influenced X-Forwarded-For chain.
func (a *Auth) clientAddress(r *http.Request) string {
	if !a.renderIngress {
		return peerAddress(r.RemoteAddr)
	}
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !peer.Addr().Unmap().IsPrivate() || r.Host != strings.TrimPrefix(a.origin, "https://") {
		return "render-unverified"
	}
	visitor := r.Header.Values("True-Client-IP")
	connecting := r.Header.Values("CF-Connecting-IP")
	if len(visitor) != 1 || len(connecting) != 1 {
		return "render-unverified"
	}
	ip, err := netip.ParseAddr(visitor[0])
	confirmed, verifyErr := netip.ParseAddr(connecting[0])
	if err != nil || verifyErr != nil || ip.Zone() != "" || confirmed.Zone() != "" ||
		!ip.Unmap().IsGlobalUnicast() || ip.Unmap().IsPrivate() || ip.Unmap() != confirmed.Unmap() {
		return "render-unverified"
	}
	return rateAddress(ip.Unmap())
}
