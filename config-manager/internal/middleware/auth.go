package middleware

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"
)

type ContextKey string

const (
	ContextKeyRequestID ContextKey = "request_id"
	ContextKeyUserRole  ContextKey = "user_role"
	ContextKeyStartTime ContextKey = "start_time"
)

type AuthMiddleware struct {
	adminKey    string
	publicPaths map[string]bool
	logger      *log.Logger
}

func NewAuthMiddleware(adminKey string) *AuthMiddleware {
	return &AuthMiddleware{
		adminKey: adminKey,
		publicPaths: map[string]bool{
			"/health":         true,
			"/snapshot/info":  true,
		},
		logger: log.New(log.Writer(), "[auth] ", log.LstdFlags),
	}
}

func (m *AuthMiddleware) AddPublicPath(path string) {
	m.publicPaths[path] = true
}

func (m *AuthMiddleware) RemovePublicPath(path string) {
	delete(m.publicPaths, path)
}

func (m *AuthMiddleware) RequireAdminKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m.isPublicPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		if r.Method == http.MethodGet && !isAdminOnlyPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		adminKey := r.Header.Get("X-Admin-Key")
		if adminKey == "" {
			adminKey = r.URL.Query().Get("admin_key")
		}

		if adminKey == "" {
			writeAuthError(w, http.StatusUnauthorized, "unauthorized", "admin key is required")
			return
		}

		if !m.validateKey(adminKey) {
			writeAuthError(w, http.StatusForbidden, "forbidden", "invalid admin key")
			return
		}

		ctx := context.WithValue(r.Context(), ContextKeyUserRole, "admin")
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (m *AuthMiddleware) isPublicPath(path string) bool {
	return m.publicPaths[path]
}

func (m *AuthMiddleware) validateKey(key string) bool {
	return m.adminKey != "" && m.adminKey == key
}

func isAdminOnlyPath(path string) bool {
	adminPaths := []string{
		"/admin/",
		"/snapshot/save",
		"/snapshot/load",
	}
	for _, prefix := range adminPaths {
		if strings.HasPrefix(path, prefix) || path == prefix {
			return true
		}
	}
	return false
}

type RequestLoggerMiddleware struct {
	logger *log.Logger
}

func NewRequestLoggerMiddleware() *RequestLoggerMiddleware {
	return &RequestLoggerMiddleware{
		logger: log.New(log.Writer(), "[request] ", log.LstdFlags),
	}
}

func (m *RequestLoggerMiddleware) LogRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ctx := context.WithValue(r.Context(), ContextKeyStartTime, start)

		wrappedWriter := &responseWriter{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
		}

		next.ServeHTTP(wrappedWriter, r.WithContext(ctx))

		duration := time.Since(start)
		m.logger.Printf("%s %s %d %v %s",
			r.Method,
			r.URL.Path,
			wrappedWriter.statusCode,
			duration,
			r.RemoteAddr,
		)
	})
}

type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

type RateLimitMiddleware struct {
	rateMap map[string]*rateInfo
	rate    int
	window  time.Duration
	logger  *log.Logger
}

type rateInfo struct {
	count    int
	windowStart time.Time
}

func NewRateLimitMiddleware(rate int, window time.Duration) *RateLimitMiddleware {
	return &RateLimitMiddleware{
		rateMap: make(map[string]*rateInfo),
		rate:    rate,
		window:  window,
		logger:  log.New(log.Writer(), "[rate-limit] ", log.LstdFlags),
	}
}

func (m *RateLimitMiddleware) RateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := getClientIP(r)
		now := time.Now()

		info, exists := m.rateMap[ip]
		if !exists || now.Sub(info.windowStart) > m.window {
			m.rateMap[ip] = &rateInfo{
				count:      1,
				windowStart: now,
			}
			next.ServeHTTP(w, r)
			return
		}

		info.count++
		if info.count > m.rate {
			m.logger.Printf("Rate limit exceeded for IP: %s", ip)
			writeAuthError(w, http.StatusTooManyRequests, "rate_limit_exceeded", "too many requests")
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (m *RateLimitMiddleware) Cleanup() {
	now := time.Now()
	for ip, info := range m.rateMap {
		if now.Sub(info.windowStart) > m.window*2 {
			delete(m.rateMap, ip)
		}
	}
}

func getClientIP(r *http.Request) string {
	forwarded := r.Header.Get("X-Forwarded-For")
	if forwarded != "" {
		parts := strings.Split(forwarded, ",")
		return strings.TrimSpace(parts[0])
	}

	realIP := r.Header.Get("X-Real-IP")
	if realIP != "" {
		return realIP
	}

	ip := r.RemoteAddr
	if idx := strings.LastIndex(ip, ":"); idx != -1 {
		ip = ip[:idx]
	}
	return ip
}

type CORSMiddleware struct {
	allowOrigins   []string
	allowMethods   []string
	allowHeaders   []string
	exposeHeaders  []string
	logger         *log.Logger
}

func NewCORSMiddleware(allowOrigins ...string) *CORSMiddleware {
	return &CORSMiddleware{
		allowOrigins:  allowOrigins,
		allowMethods:  []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		allowHeaders:  []string{"Content-Type", "X-Admin-Key", "Authorization"},
		exposeHeaders: []string{},
		logger:        log.New(log.Writer(), "[cors] ", log.LstdFlags),
	}
}

func (m *CORSMiddleware) CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			if m.isAllowedOrigin(origin) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
			} else if len(m.allowOrigins) == 1 && m.allowOrigins[0] == "*" {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			}
		}

		w.Header().Set("Access-Control-Allow-Methods", strings.Join(m.allowMethods, ", "))
		w.Header().Set("Access-Control-Allow-Headers", strings.Join(m.allowHeaders, ", "))
		w.Header().Set("Access-Control-Expose-Headers", strings.Join(m.exposeHeaders, ", "))
		w.Header().Set("Access-Control-Max-Age", "86400")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (m *CORSMiddleware) isAllowedOrigin(origin string) bool {
	for _, allowed := range m.allowOrigins {
		if allowed == "*" || allowed == origin {
			return true
		}
	}
	return false
}

func (m *CORSMiddleware) AddOrigin(origin string) {
	m.allowOrigins = append(m.allowOrigins, origin)
}

func writeAuthError(w http.ResponseWriter, status int, errType, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"error":   errType,
		"message": message,
		"code":    status,
	})
}
