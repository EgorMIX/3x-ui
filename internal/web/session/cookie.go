package session

import (
	"net/http"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/util/clientip"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
)

const forwardedHTTPSKey = "session_forwarded_https"

// CookieMiddleware keeps the signing key and lifetime identical on both paths.
// Switching a shared store's options per request would mix concurrent users' flags.
func CookieMiddleware(secret []byte, options sessions.Options, trustedProxyCIDRs string) gin.HandlerFunc {
	handler := func(opts sessions.Options) gin.HandlerFunc {
		store := cookie.NewStore(secret)
		store.Options(opts)
		return sessions.Sessions(sessionCookieName, store)
	}
	normal := handler(options)
	if options.Secure {
		return normal
	}
	options.Secure = true
	secure := handler(options)
	return func(c *gin.Context) {
		if forwardedHTTPS(c.Request, trustedProxyCIDRs) {
			c.Set(forwardedHTTPSKey, true)
		}
		if IsHTTPS(c) {
			secure(c)
			return
		}
		normal(c)
	}
}

// IsHTTPS keeps the OAuth callback and session cookies on the same external scheme.
func IsHTTPS(c *gin.Context) bool {
	return c.Request.TLS != nil || c.GetBool(forwardedHTTPSKey)
}

func forwardedHTTPS(r *http.Request, trustedProxyCIDRs string) bool {
	values := r.Header.Values("X-Forwarded-Proto")
	if len(values) != 1 || !strings.EqualFold(strings.TrimSpace(values[0]), "https") {
		return false
	}
	ip, ok := clientip.Parse(r.RemoteAddr)
	return ok && clientip.Trusted(ip, trustedProxyCIDRs)
}
