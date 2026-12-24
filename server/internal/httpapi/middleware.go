package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/kesry-mobile/snow-english/server/internal/auth"
	"github.com/kesry-mobile/snow-english/server/internal/model"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

// maxBodyBytes is the request body limit enforced by limitBody.
const maxBodyBytes = 1 << 20 // 1 MiB

// maxImportBodyBytes is the larger request body limit for the knowledge
// import upload endpoint (POST /api/v1/admin/imports), which accepts files of
// up to 10 MiB plus the multipart overhead.
const maxImportBodyBytes = 12 << 20 // 12 MiB

// importUploadPath is the only path allowed to exceed maxBodyBytes. The
// middleware wraps the root mux, so this is the full request path.
const importUploadPath = "/api/v1/admin/imports"

// bodyLimitFor returns the request body limit for a request path.
func bodyLimitFor(path string) int64 {
	if path == importUploadPath {
		return maxImportBodyBytes
	}
	return maxBodyBytes
}

type ctxKey int

const (
	userIDKey ctxKey = iota
	requestIDKey
	userKey
)

// userIDFrom returns the authenticated user id stored in the request context.
func userIDFrom(r *http.Request) (int64, bool) {
	id, ok := r.Context().Value(userIDKey).(int64)
	return id, ok && id > 0
}

// userFromContext returns the authenticated user loaded by requireAuth.
func userFromContext(ctx context.Context) (model.User, bool) {
	u, ok := ctx.Value(userKey).(model.User)
	return u, ok && u.ID > 0
}

func requestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

// statusRecorder captures the response status for logging.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.wroteHeader {
		return
	}
	r.status = code
	r.wroteHeader = true
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(b)
}

// middleware wraps the router with recover, request ID, logging, CORS and the
// request body limit, in that order (outermost first).
func (s *Server) middleware(next http.Handler) http.Handler {
	return s.recoverer(s.requestID(s.logRequests(s.cors(s.limitBody(next)))))
}

// recoverer converts panics into a 500 JSON response and logs the stack.
func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.log.Error("panic recovered",
					"panic", fmt.Sprint(rec),
					"method", r.Method,
					"path", r.URL.Path,
					"request_id", requestIDFrom(r.Context()),
					"stack", string(debug.Stack()),
				)
				writeError(w, http.StatusInternalServerError, codeInternal, "服务器内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// requestID propagates a caller-supplied X-Request-ID or generates one.
func (s *Server) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if !validRequestID(id) {
			id = newRequestID()
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

// logRequests logs method, path, status, duration and request id. It never
// logs Authorization headers, request bodies or tokens.
func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.log.Info("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", requestIDFrom(r.Context()),
			"remote", clientIP(r),
		)
	})
}

// cors applies the SNOW_CORS_ORIGINS policy and answers preflight requests.
func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if s.cfg.AllowsAnyOrigin() {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Timezone-Offset")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Max-Age", "600")
		} else if origin != "" && s.cfg.OriginAllowed(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Timezone-Offset")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// limitBody caps the request body at 1 MiB, except for the knowledge import
// upload endpoint which is capped at 12 MiB.
func (s *Server) limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, bodyLimitFor(r.URL.Path))
		}
		next.ServeHTTP(w, r)
	})
}

// requireAuth validates the Bearer JWT, loads the user and rejects accounts
// that are pending approval or disabled. Tokens issued before the user's last
// password change (their "ver" claim differs from users.token_version) are
// rejected as well. Both the user id and the user are stored in the request
// context.
func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		const prefix = "Bearer "
		if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
			writeError(w, http.StatusUnauthorized, codeUnauthorized, "缺少或无效的访问令牌")
			return
		}
		token := strings.TrimSpace(header[len(prefix):])
		userID, tokenVersion, err := auth.ParseToken([]byte(s.cfg.JWTSecret), token)
		if err != nil {
			writeError(w, http.StatusUnauthorized, codeUnauthorized, "缺少或无效的访问令牌")
			return
		}
		user, err := s.store.GetUserByID(r.Context(), userID)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, codeUnauthorized, "缺少或无效的访问令牌")
			return
		}
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		if !auth.ValidTokenVersion(tokenVersion, user.TokenVersion) {
			writeError(w, http.StatusUnauthorized, codeUnauthorized, "缺少或无效的访问令牌")
			return
		}
		switch user.Status {
		case model.StatusPending:
			writeError(w, http.StatusForbidden, codeAccountPending, "账号待管理员审核")
			return
		case model.StatusDisabled:
			writeError(w, http.StatusForbidden, codeAccountDisabled, "账号已被禁用")
			return
		}
		ctx := context.WithValue(r.Context(), userIDKey, user.ID)
		ctx = context.WithValue(ctx, userKey, user)
		next(w, r.WithContext(ctx))
	}
}

// requireAdmin requires an authenticated, active admin user.
func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		user, ok := userFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, codeUnauthorized, "缺少或无效的访问令牌")
			return
		}
		if user.Role != model.RoleAdmin {
			writeError(w, http.StatusForbidden, codeForbidden, "需要管理员权限")
			return
		}
		next(w, r)
	})
}

// rateLimit applies the per-IP register/login budget.
func (s *Server) rateLimit(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.limiter.allow(rateLimitKey(r)) {
			writeError(w, http.StatusTooManyRequests, codeRateLimited, "请求过于频繁，请稍后再试")
			return
		}
		next(w, r)
	}
}

// rateLimiter is a per-key token bucket refilling at `limit` tokens per minute.
type rateLimiter struct {
	mu      sync.Mutex
	limit   int
	buckets map[string]*bucket
	now     func() time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

func newRateLimiter(limit int) *rateLimiter {
	return &rateLimiter{
		limit:   limit,
		buckets: make(map[string]*bucket),
		now:     time.Now,
	}
}

func (l *rateLimiter) allow(key string) bool {
	if l == nil || l.limit <= 0 {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: float64(l.limit), last: now}
		l.buckets[key] = b
	}
	elapsedMin := now.Sub(b.last).Minutes()
	if elapsedMin > 0 {
		b.tokens += elapsedMin * float64(l.limit)
		if b.tokens > float64(l.limit) {
			b.tokens = float64(l.limit)
		}
		b.last = now
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	if len(l.buckets) > 10000 {
		l.cleanup(now)
	}
	return true
}

// cleanup drops buckets that have been idle for more than ten minutes.
func (l *rateLimiter) cleanup(now time.Time) {
	for k, b := range l.buckets {
		if now.Sub(b.last) > 10*time.Minute {
			delete(l.buckets, k)
		}
	}
}

// clientIP extracts the peer IP from RemoteAddr, which is used for logging.
// Forwarded headers are deliberately ignored so clients cannot spoof it.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// rateLimitKey is the peer address used as a rate-limit bucket key.
//
// IPv4 addresses are used as they are. IPv6 addresses that are not link-local
// are reduced to their /64 prefix ("2001:db8:1:2::/64"): a customer is
// typically allocated a whole /64 and can rotate the interface identifier at
// will, so keying on the full address would let them dodge the login rate
// limit with a fresh address for every request. Link-local addresses
// (fe80::/10) are kept whole because hosts on one link share the prefix but
// are different machines.
// The access log keeps the full peer address (clientIP) so that clients
// sharing a prefix remain distinguishable.
func rateLimitKey(r *http.Request) string {
	host := clientIP(r)
	ip := net.ParseIP(host)
	if ip == nil {
		return host
	}
	if v4 := ip.To4(); v4 != nil {
		return v4.String()
	}
	if ip.IsLinkLocalUnicast() {
		return host
	}
	return ip.Mask(net.CIDRMask(64, 128)).String() + "/64"
}

func validRequestID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.':
		default:
			return false
		}
	}
	return true
}

func newRequestID() string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("req-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

// errUnauthorized is used internally when the authenticated user vanished.
var errUnauthorized = errors.New("unauthorized")
