package middlewares

import (
	"net/http"
	"strings"
)

// DefaultAllowedOrigins are the browser origins allowed when CORS_ALLOWED_ORIGINS
// is not explicitly configured.
var DefaultAllowedOrigins = []string{
	"https://kalorie.fit",
	"https://www.kalorie.fit",
}

// ParseAllowedOrigins parses a comma-separated list of origins (trimming spaces
// and trailing slashes). Returns DefaultAllowedOrigins if raw contains no
// non-empty origins.
func ParseAllowedOrigins(raw string) []string {
	parts := strings.Split(raw, ",")
	origins := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimRight(strings.TrimSpace(p), "/")
		if trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	if len(origins) == 0 {
		out := make([]string, len(DefaultAllowedOrigins))
		copy(out, DefaultAllowedOrigins)
		return out
	}
	return origins
}

// CORS sets cross-origin response headers for browser requests whose Origin
// header matches allowedOrigins. Requests without an Origin header (such as
// native mobile app calls, webhooks, or curl) pass straight through untouched.
func CORS(allowedOrigins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		normalized := strings.TrimRight(strings.TrimSpace(o), "/")
		if normalized != "" {
			allowed[normalized] = struct{}{}
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Add("Vary", "Origin")

			origin := r.Header.Get("Origin")
			if origin == "" {
				next.ServeHTTP(w, r)
				return
			}

			_, ok := allowed[origin]
			if ok {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
				w.Header().Set("Access-Control-Max-Age", "86400")
			}

			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				w.Header().Add("Vary", "Access-Control-Request-Method")
				w.Header().Add("Vary", "Access-Control-Request-Headers")
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
