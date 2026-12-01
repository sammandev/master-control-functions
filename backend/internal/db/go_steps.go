package db

import (
	"context"
	"database/sql"
	"fmt"

	"webprogfndb/internal/catalog"
)

func init() {
	RegisterGoStep(15, catalog.Backfill)
}

// goSteps holds Go code run inside the migration transaction right after a
// version's SQL and before it is recorded, keyed by migration version.
var goSteps = map[int]func(context.Context, *sql.Tx) error{}

// RegisterGoStep attaches step to migration version. Call it from init; a
// second registration for the same version is a programming error.
func RegisterGoStep(version int, step func(context.Context, *sql.Tx) error) {
	if step == nil {
		panic(fmt.Sprintf("db: nil Go step for migration %d", version))
	}
	if _, exists := goSteps[version]; exists {
		panic(fmt.Sprintf("db: Go step for migration %d already registered", version))
	}
	goSteps[version] = step
}
