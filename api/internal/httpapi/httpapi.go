// Package httpapi defines the HTTP API of trackingfob-server.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
)

// BasePath is the prefix of every API path. Caddy forwards only /api/*.
const BasePath = "/api/v1"

// Pinger checks that the database is reachable.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps are the dependencies of the handlers.
type Deps struct {
	DB     Pinger
	Logger *slog.Logger
}

// NewHandler builds the HTTP handler with every API operation registered.
func NewHandler(version string, deps Deps) http.Handler {
	mux := http.NewServeMux()
	cfg := huma.DefaultConfig("trackingfob API", version)
	cfg.OpenAPIPath = BasePath + "/openapi"
	cfg.SchemasPath = BasePath + "/schemas"
	cfg.DocsPath = ""
	// Drop the default hook that adds "$schema" to every response body: the
	// response format is fixed by docs/design.md 4.4 and clients do not use it.
	cfg.CreateHooks = nil
	api := humago.New(mux, cfg)

	registerHealth(api, deps)
	return mux
}

// HealthOutput is the response of GET /api/v1/healthz.
type HealthOutput struct {
	Body struct {
		Status string `json:"status" example:"ok" doc:"Always \"ok\" when the response is 200"`
	}
}

const healthDBTimeout = 2 * time.Second

func registerHealth(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{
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
		if err := deps.DB.Ping(ctx); err != nil {
			deps.Logger.WarnContext(ctx, "healthz: database ping failed", "err", err)
			return nil, huma.Error503ServiceUnavailable("database unavailable")
		}
		out := &HealthOutput{}
		out.Body.Status = "ok"
		return out, nil
	})
}
