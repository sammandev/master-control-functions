package store

import (
	"context"
	"database/sql"
	"errors"
)

// GetFunctionSourceByInterfaceAndName resolves the source of a function by
// its (interface, name) pair. Troubleshooting guides reference functions by
// name only, so copies that combine device and function need the catalog to
// recover the source prefix. Multiple sources can carry the same pair; the
// deterministically first (C collation) wins. Unknown pairs yield "".
func (q *Queries) GetFunctionSourceByInterfaceAndName(ctx context.Context, iface, name string) (string, error) {
	var source string
	err := q.db.QueryRowContext(ctx,
		`SELECT source FROM functions WHERE interface = $1 AND name = $2 ORDER BY source COLLATE "C", id LIMIT 1`,
		iface, name,
	).Scan(&source)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return source, nil
}
