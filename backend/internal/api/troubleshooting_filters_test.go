package api

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestTroubleshootingDeviceFiltersDistinguishGlobalFromAll(t *testing.T) {
	// In-process handler only: no listener, store or database.
	app := fiber.New()
	app.Get("/", func(c fiber.Ctx) error {
		_, _, device := troubleshootingFilters(c)
		return c.JSON(device)
	})
	for _, tc := range []struct {
		query string
		want  sql.NullString
	}{
		{"", sql.NullString{}},
		{"?device=_all", sql.NullString{}},
		{"?device=", sql.NullString{String: "", Valid: true}},
		{"?device=_global", sql.NullString{String: "", Valid: true}},
		{"?device=ssh", sql.NullString{String: "SSH", Valid: true}},
	} {
		t.Run(tc.query, func(t *testing.T) {
			response, err := app.Test(httptest.NewRequest("GET", "/"+tc.query, nil))
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			var got sql.NullString
			if err := json.NewDecoder(response.Body).Decode(&got); err != nil || got != tc.want {
				t.Fatalf("device filter = %+v (%v), want %+v", got, err, tc.want)
			}
		})
	}
}
