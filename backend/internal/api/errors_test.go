package api

import (
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestInternalErrorsDoNotReachTheClient(t *testing.T) {
	const secret = `pq: relation "troubleshooting_guides" does not exist`
	app := fiber.New(fiber.Config{ErrorHandler: errorHandler})
	app.Get("/returned", func(c fiber.Ctx) error { return errors.New(secret) })
	app.Get("/helper", func(c fiber.Ctx) error { return serverError(c, "list guides", errors.New(secret)) })
	app.Get("/fiber", func(c fiber.Ctx) error { return fiber.NewError(fiber.StatusTeapot, "short and stout") })

	for path, want := range map[string]struct {
		status int
		body   string
	}{
		"/returned": {fiber.StatusInternalServerError, `{"error":"internal server error"}`},
		"/helper":   {fiber.StatusInternalServerError, `{"error":"list guides: internal server error"}`},
		"/fiber":    {fiber.StatusTeapot, `{"error":"short and stout"}`},
		"/missing":  {fiber.StatusNotFound, `{"error":"Not Found"}`},
	} {
		resp, err := app.Test(httptest.NewRequest("GET", path, nil))
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != want.status || strings.TrimSpace(string(body)) != want.body {
			t.Errorf("%s: got %d %s, want %d %s", path, resp.StatusCode, body, want.status, want.body)
		}
	}
}
