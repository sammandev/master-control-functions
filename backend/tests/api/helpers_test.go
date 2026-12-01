package api_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"sync/atomic"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"webprogfndb/internal/api"
	"webprogfndb/internal/db"
	"webprogfndb/tests/support/testdb"
)

// newLinksTestApp boots the app exactly as production wiring does.
func newLinksTestApp(t *testing.T) (*fiber.App, *sql.DB) {
	t.Helper()
	d, err := testdb.Open(t)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { d.Close() })
	if err := db.MigratePostgres(d); err != nil {
		t.Fatalf("db.Migrate: %v", err)
	}
	return api.New(d), d
}

// newDictionaryTestApp is an alias of newLinksTestApp kept for existing callers.
func newDictionaryTestApp(t *testing.T) (*fiber.App, *sql.DB) {
	t.Helper()
	return newLinksTestApp(t)
}

// extractItems pulls the "items" array out of a list response so the
// caller can JSON-decode a typed slice.
func extractItems(t *testing.T, body string) []byte {
	t.Helper()
	var wrapped struct {
		Items json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal([]byte(body), &wrapped); err != nil {
		t.Fatalf("extract items: %v", err)
	}
	return []byte(wrapped.Items)
}

type queryCounter struct {
	calls atomic.Int64
	rows  atomic.Int64
}

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.calls.Add(1)
	return ctx
}

func (c *queryCounter) TraceQueryEnd(_ context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	c.rows.Add(data.CommandTag.RowsAffected())
}

// newTracedApp serves the API over a connection pool whose queries are
// counted, and returns the untraced handle for seeding.
func newTracedApp(t *testing.T) (*fiber.App, *sql.DB, *queryCounter) {
	t.Helper()
	d, err := testdb.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.MigratePostgres(d); err != nil {
		t.Fatal(err)
	}

	conn, err := d.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var config *pgx.ConnConfig
	err = conn.Raw(func(driverConn any) error {
		config = driverConn.(*stdlib.Conn).Conn().Config()
		return nil
	})
	conn.Close()
	if err != nil {
		t.Fatal(err)
	}
	counter := &queryCounter{}
	config.Tracer = counter
	traced := stdlib.OpenDB(*config)
	t.Cleanup(func() { traced.Close() })
	return api.New(traced), d, counter
}
