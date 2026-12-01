package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"goulash/internal/storage"
)

// cookieName holds a visitor's random value. The service keeps only its SHA-256, so the database
// cannot be used to act as a visitor, and a value that was never issued is just a new visitor.
const (
	cookieName   = "goulash_visitor"
	cookieMaxAge = 365 * 24 * time.Hour
	valueBytes   = 32
)

type visitorKey struct{}

// withVisitor gives every request a visitor: the one of its cookie, or a new one whose cookie is
// set on the answer.
func withVisitor(secure bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, ok := readValue(r)
		if !ok {
			raw = make([]byte, valueBytes)
			_, _ = rand.Read(raw)
			http.SetCookie(w, &http.Cookie{
				Name:     cookieName,
				Value:    base64.RawURLEncoding.EncodeToString(raw),
				Path:     "/",
				MaxAge:   int(cookieMaxAge.Seconds()),
				HttpOnly: true,
				Secure:   secure,
				SameSite: http.SameSiteLaxMode,
			})
		}
		v := storage.Visitor(sha256.Sum256(raw))
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), visitorKey{}, v)))
	})
}

func readValue(r *http.Request) ([]byte, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return nil, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil || len(raw) != valueBytes {
		return nil, false
	}
	return raw, true
}

func visitorOf(r *http.Request) storage.Visitor {
	v, _ := r.Context().Value(visitorKey{}).(storage.Visitor)
	return v
}

// clientIP is the address of the client: the direct peer, unless the peer is a trusted proxy;
// then the nearest address in X-Forwarded-For that is not a trusted proxy. Addresses a client
// wrote into the header itself are never reached, because every proxy appends to its right end.
func clientIP(r *http.Request, trusted []netip.Prefix) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	peer = peer.Unmap()
	if !isTrusted(peer, trusted) {
		return peer
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			return peer
		}
		if a = a.Unmap(); !isTrusted(a, trusted) {
			return a
		}
	}
	return peer
}

func isTrusted(a netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ipKey is the key of an address in the rate limits: an IPv6 client controls a whole /64, so the
// network counts, not the address.
func ipKey(a netip.Addr) string {
	if a.Is6() {
		p, _ := a.Prefix(64)
		return p.String()
	}
	return a.String()
}
