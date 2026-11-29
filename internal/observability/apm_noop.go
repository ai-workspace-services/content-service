//go:build no_apm

package observability

import (
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// DDTraceEnabled always returns false when compiled with -tags no_apm.
func DDTraceEnabled() bool {
	return false
}

// DDTraceServiceName resolves the service name from environment or default.
func DDTraceServiceName(defaultService string) string {
	return firstNonEmpty(os.Getenv("DD_SERVICE"), os.Getenv("OTEL_SERVICE_NAME"), defaultService)
}

// DDTraceAgentAddr builds host:port for DataKit DDTrace ingestion.
func DDTraceAgentAddr() string {
	host := firstNonEmpty(os.Getenv("DD_AGENT_HOST"), "datakit-service.datakit.svc")
	port := firstNonEmpty(os.Getenv("DD_TRACE_AGENT_PORT"), "9529")
	return net.JoinHostPort(host, port)
}

// ConfigureDDTrace is a no-op when compiled with -tags no_apm.
func ConfigureDDTrace(string) (func(), bool) {
	return func() {}, false
}

// WrapHTTPHandler returns handler unchanged when compiled with -tags no_apm.
func WrapHTTPHandler(handler http.Handler, _ string, _ string, _ bool) http.Handler {
	return handler
}

// OpenPostgres opens a plain pgx connection pool when compiled with -tags no_apm.
func OpenPostgres(dsn string) (*sql.DB, error) {
	return sql.Open("pgx", dsn)
}

// IsTracingEnabled always returns false when compiled with -tags no_apm.
func IsTracingEnabled() bool {
	return false
}

// DebugTracingHandler reports compiled-out status when built with -tags no_apm.
func DebugTracingHandler(defaultService, _ string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"service":        DDTraceServiceName(defaultService),
			"provider":       "none",
			"enabled":        false,
			"defaultEnabled": false,
			"compiledOut":    true,
			"timestamp":      time.Now().UTC().Format(time.RFC3339),
		})
	})
}
