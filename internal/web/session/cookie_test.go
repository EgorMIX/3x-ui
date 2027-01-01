package session

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

func TestSessionCookieFollowsTrustedHTTPS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	const path = "/panel/"
	opts := sessions.Options{Path: path, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 1800}
	r.Use(CookieMiddleware([]byte("01234567890123456789012345678901"), opts, "127.0.0.1/32,::1/128"))
	r.Use(func(c *gin.Context) { c.Set("base_path", path) })
	r.GET(path+"start", func(c *gin.Context) {
		if err := SetOAuthFlow(c, "state", "nonce", "code", "/clients"); err != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
		}
	})
	r.GET(path+"logout", func(c *gin.Context) {
		if state, _, _, _ := GetOAuthFlow(c); state != "state" {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		if err := ClearSession(c); err != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
		}
	})
	for _, tt := range []struct {
		name, scheme, peer string
		proto              []string
		secure             bool
	}{
		{"trusted edge", "http", "127.0.0.1:8080", []string{"https"}, true},
		{"plain after HTTPS", "http", "127.0.0.1:8080", nil, false},
		{"IPv6 edge", "http", "[::1]:8080", []string{"HTTPS"}, true},
		{"outside trusted ranges", "http", "192.0.2.1:8080", []string{"https"}, false},
		{"ambiguous list", "http", "127.0.0.1:8080", []string{"https, http"}, false},
		{"repeated headers", "http", "127.0.0.1:8080", []string{"https", "http"}, false},
		{"direct TLS", "https", "192.0.2.1:8080", []string{"http"}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var current *http.Cookie
			for _, route := range []string{"start", "logout"} {
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodGet, tt.scheme+"://panel.example"+path+route, nil)
				if current != nil {
					req.AddCookie(current)
				}
				req.RemoteAddr = tt.peer
				for _, v := range tt.proto {
					req.Header.Add("X-Forwarded-Proto", v)
				}
				r.ServeHTTP(rec, req)
				if rec.Code != http.StatusOK {
					t.Fatalf("%s: status = %d, want 200", route, rec.Code)
				}
				got := rec.Result().Cookies()
				n := 1
				if route == "logout" {
					n = 2
				}
				if len(got) != n {
					t.Fatalf("%s wrote %d cookies, want %d", route, len(got), n)
				}
				current = got[0]
				for i, cookie := range got {
					wantPath, age := path, opts.MaxAge
					if route == "logout" {
						age = -1
					}
					if i == 1 {
						wantPath = "/"
					}
					if cookie.Secure != tt.secure {
						t.Errorf("%s cookie %d: Secure = %t, want %t", route, i, cookie.Secure, tt.secure)
					}
					if cookie.Name != sessionCookieName || !cookie.HttpOnly || cookie.SameSite != opts.SameSite ||
						cookie.Path != wantPath || cookie.MaxAge != age {
						t.Errorf("%s cookie %d: name=%q, HttpOnly=%t, SameSite=%d, path=%q, age=%d",
							route, i, cookie.Name, cookie.HttpOnly, cookie.SameSite, cookie.Path, cookie.MaxAge)
					}
				}
			}
		})
	}
}
