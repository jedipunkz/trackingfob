// Package httpapi defines the HTTP API of trackingfob-server (docs/api.md).
package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jedipunkz/trackingfob/api/internal/auth"
	"github.com/jedipunkz/trackingfob/api/internal/db"
	"github.com/jedipunkz/trackingfob/api/internal/feed"
)

// BasePath is the prefix of every API path. Caddy forwards only /api/*.
const BasePath = "/api/v1"

// Pinger checks that the database is reachable.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps are the dependencies of the handlers. Only DB and Logger are needed to
// build the OpenAPI document.
type Deps struct {
	// DB is pinged by /healthz. It defaults to Pool.
	DB     Pinger
	Pool   *pgxpool.Pool
	Keys   *auth.KeySet
	Feeds  *feed.Service
	Logger *slog.Logger
	// TrustedProxies are the peers whose X-Forwarded-For is used.
	TrustedProxies []netip.Prefix
	// CORSAllowedOrigins are allowed cross-origin callers (chrome-extension://<id>).
	CORSAllowedOrigins []string
	// AuthRateLimit overrides the /auth/* limit (requests per minute per IP).
	AuthRateLimit int
	Now           func() time.Time
}

// Server holds the handler state.
type Server struct {
	api     huma.API
	pool    *pgxpool.Pool
	q       *db.Queries
	keys    *auth.KeySet
	feeds   *feed.Service
	limiter *auth.IPLimiter
	trusted []netip.Prefix
	log     *slog.Logger
	now     func() time.Time
	ping    Pinger
}

// NewHandler builds the HTTP handler with every API operation registered.
func NewHandler(version string, deps Deps) http.Handler {
	h, _ := New(version, deps)
	return h
}

// New builds the handler and returns the huma API (for the OpenAPI document).
func New(version string, deps Deps) (http.Handler, huma.API) {
	mux := http.NewServeMux()
	cfg := huma.DefaultConfig("trackingfob API", version)
	cfg.Info.Description = "API of trackingfob, a multi-user RSS reader. See docs/api.md."
	cfg.OpenAPIPath = BasePath + "/openapi"
	cfg.SchemasPath = BasePath + "/schemas"
	cfg.DocsPath = ""
	// Drop the default hook that adds "$schema" to every response body: the
	// response format is fixed by docs/api.md and clients do not use it.
	cfg.CreateHooks = nil
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"bearer": {Type: "http", Scheme: "bearer", BearerFormat: "JWT"},
	}
	api := humago.New(mux, cfg)

	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.DB == nil && deps.Pool != nil {
		deps.DB = deps.Pool
	}
	limit := deps.AuthRateLimit
	if limit <= 0 {
		limit = 10
	}
	s := &Server{
		api:     api,
		pool:    deps.Pool,
		keys:    deps.Keys,
		feeds:   deps.Feeds,
		limiter: auth.NewIPLimiter(limit, time.Minute),
		trusted: deps.TrustedProxies,
		log:     deps.Logger,
		now:     deps.Now,
		ping:    deps.DB,
	}
	if deps.Pool != nil {
		s.q = db.New(deps.Pool)
	}

	s.registerHealth()
	s.registerAuth()
	s.registerFolders()
	s.registerSubscriptions()
	s.registerEntries()
	s.registerSync()
	s.registerOPML()
	s.registerRecommendations()
	s.registerAdmin()

	// Unknown paths get the JSON error format instead of net/http's text.
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":"not_found","message":"no such endpoint"}}`))
	})

	var h http.Handler = mux
	h = corsMiddleware(deps.CORSAllowedOrigins, h)
	h = logMiddleware(deps.Logger, h)
	return h, api
}

// HealthOutput is the response of GET /api/v1/healthz.
type HealthOutput struct {
	Body struct {
		Status string `json:"status" example:"ok" doc:"Always \"ok\" when the response is 200"`
	}
}

const healthDBTimeout = 2 * time.Second

func (s *Server) registerHealth() {
	huma.Register(s.api, huma.Operation{
		OperationID: "healthz",
		Method:      http.MethodGet,
		Path:        BasePath + "/healthz",
		Summary:     "Health check",
		Description: "Returns 200 when the server is running and the database is reachable, 503 otherwise.",
		Tags:        []string{"system"},
		Errors:      []int{http.StatusServiceUnavailable},
	}, func(ctx context.Context, _ *struct{}) (*HealthOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, healthDBTimeout)
		defer cancel()
		if err := s.ping.Ping(ctx); err != nil {
			s.log.WarnContext(ctx, "healthz: database ping failed", "err", err)
			return nil, huma.Error503ServiceUnavailable("database unavailable")
		}
		out := &HealthOutput{}
		out.Body.Status = "ok"
		return out, nil
	})
}

type ctxKey int

const (
	userIDKey ctxKey = iota
)

// userID returns the authenticated user's ID.
func userID(ctx context.Context) uuid.UUID {
	id, _ := ctx.Value(userIDKey).(uuid.UUID)
	return id
}

// op describes an operation for register.
type op struct {
	id, method, path, summary string
	tags                      []string
	status                    int
	errors                    []int
	auth                      bool
	rateLimited               bool
	maxBody                   int64
	description               string
}

func register[I, O any](s *Server, o op, h func(context.Context, *I) (*O, error)) {
	operation := huma.Operation{
		OperationID:   o.id,
		Method:        o.method,
		Path:          BasePath + o.path,
		Summary:       o.summary,
		Description:   o.description,
		Tags:          o.tags,
		DefaultStatus: o.status,
		Errors:        o.errors,
		MaxBodyBytes:  o.maxBody,
	}
	if o.rateLimited {
		operation.Middlewares = append(operation.Middlewares, s.rateLimitMiddleware)
		operation.Errors = append(operation.Errors, http.StatusTooManyRequests)
	}
	if o.auth {
		operation.Security = []map[string][]string{{"bearer": {}}}
		operation.Middlewares = append(operation.Middlewares, s.authMiddleware)
		operation.Errors = append(operation.Errors, http.StatusUnauthorized)
	}
	slices.Sort(operation.Errors)
	operation.Errors = slices.Compact(operation.Errors)
	huma.Register(s.api, operation, h)
}

func (s *Server) authMiddleware(ctx huma.Context, next func(huma.Context)) {
	h := ctx.Header("Authorization")
	scheme, token, ok := strings.Cut(h, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" || s.keys == nil {
		ctx.SetHeader("WWW-Authenticate", `Bearer`)
		_ = huma.WriteErr(s.api, ctx, http.StatusUnauthorized, "missing bearer token")
		return
	}
	uid, err := s.keys.Verify(strings.TrimSpace(token))
	if err != nil {
		ctx.SetHeader("WWW-Authenticate", `Bearer error="invalid_token"`)
		_ = huma.WriteErr(s.api, ctx, http.StatusUnauthorized, "invalid or expired token")
		return
	}
	next(huma.WithValue(ctx, userIDKey, uid))
}

func (s *Server) clientIP(ctx huma.Context) string {
	return auth.ClientIP(ctx.RemoteAddr(), ctx.Header("X-Forwarded-For"), s.trusted)
}

func (s *Server) rateLimitMiddleware(ctx huma.Context, next func(huma.Context)) {
	if !s.limiter.Allow(s.clientIP(ctx)) {
		ctx.SetHeader("Retry-After", "6")
		_ = huma.WriteErr(s.api, ctx, http.StatusTooManyRequests, "too many requests")
		return
	}
	next(ctx)
}

// internalError maps unexpected errors to 503 (database unreachable) or 500.
func (s *Server) internalError(ctx context.Context, err error) error {
	if isUnavailable(err) {
		s.log.ErrorContext(ctx, "database unavailable", "err", err)
		return huma.Error503ServiceUnavailable("database unavailable")
	}
	s.log.ErrorContext(ctx, "internal error", "err", err)
	return huma.Error500InternalServerError("internal server error")
}

func isUnavailable(err error) bool {
	var ce *pgconn.ConnectError
	if errors.As(err, &ce) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return true
	}
	return pgconn.Timeout(err)
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func isUniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func notFound(what string) error { return huma.Error404NotFound(what + " not found") }

// parseUUID parses an ID from a path or body; malformed IDs are "not found"
// for paths and validation errors for bodies.
func parseUUID(s string) (uuid.UUID, bool) {
	id, err := uuid.Parse(s)
	return id, err == nil
}

// tx runs fn in a transaction.
func (s *Server) tx(ctx context.Context, fn func(q *db.Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return fn(s.q.WithTx(tx)) })
}

// statusRecorder captures the status for access logs.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// logMiddleware writes one access log line per request. Query strings and
// headers are not logged (they may contain tokens or invite codes).
func logMiddleware(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		level := slog.LevelInfo
		if r.URL.Path == BasePath+"/healthz" {
			level = slog.LevelDebug
		}
		log.Log(r.Context(), level, "request",
			"method", r.Method, "path", r.URL.Path, "status", rec.status,
			"duration_ms", time.Since(start).Milliseconds())
	})
}

// corsMiddleware allows the configured origins (the Chrome extension).
func corsMiddleware(origins []string, next http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, o := range origins {
		if o = strings.TrimSpace(o); o != "" {
			allowed[o] = true
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" || !allowed[origin] {
			next.ServeHTTP(w, r)
			return
		}
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", origin)
		h.Add("Vary", "Origin")
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			h.Set("Access-Control-Max-Age", "600")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
