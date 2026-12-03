package api

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"

	"webprogfndb/internal/store"
)

// Device browser + registry (ADR-0010). A "device" is a registered name or
// a Function interface (blank = Global, listed only while Global Functions
// exist). A Function belongs to the Device its interface names, and its
// Parameters, Criteria and Examples belong to the Function. The path
// segment "_global" addresses the blank device: real device values are
// upper-case device strings, so the lower-case segment cannot collide.

const globalDeviceSegment = "_global"

func registerDevices(app *fiber.App, q *store.Queries, db *sql.DB) {
	app.Get("/api/devices", listDevices(q))
	app.Post("/api/devices", createDevice(q))
	app.Get("/api/devices/:device", getDevice(q))
	app.Get("/api/devices/:device/functions", deviceFunctions(q))
	// Collection-level PUT/DELETE carry the device_name in the JSON body so
	// names that cannot survive a URL path segment ("." and ".." collapse
	// during dot-segment normalization on both client and server) remain
	// reachable. The frontend uses them only for those names.
	app.Put("/api/devices", renameDeviceByName(db))
	app.Delete("/api/devices", deleteDeviceByName(db))
	app.Put("/api/devices/:device", renameDevice(db))
	app.Delete("/api/devices/:device", deleteDevice(db))
}

func renameDevice(db *sql.DB) fiber.Handler {
	return func(c fiber.Ctx) error {
		oldName := deviceFromSegment(c)
		var body deviceBody
		if err := c.Bind().Body(&body); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
		}
		return renameDeviceTo(c, db, oldName, body.DeviceName, body.Description, body.Source)
	}
}

func renameDeviceByName(db *sql.DB) fiber.Handler {
	return func(c fiber.Ctx) error {
		var body struct {
			DeviceName  string  `json:"device_name"`
			NewName     string  `json:"new_name"`
			Description *string `json:"description"`
			Source      *string `json:"source"`
		}
		if err := c.Bind().Body(&body); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
		}
		return renameDeviceTo(c, db, body.DeviceName, body.NewName, body.Description, body.Source)
	}
}

func renameDeviceTo(c fiber.Ctx, db *sql.DB, oldName, rawNewName string, description, source *string) error {
	if oldName == "" {
		return validationError(c, map[string]string{"device_name": "Global cannot be renamed"})
	}
	name := normalizeDeviceName(rawNewName)
	if name == "" {
		return validationError(c, map[string]string{"device_name": "is required"})
	}
	if problem := validateRegistryDeviceName(name); problem != "" {
		return validationError(c, map[string]string{"device_name": problem})
	}
	device, err := store.RenameDevice(c.Context(), db, oldName, name, time.Now().UTC().Format(time.RFC3339))
	if errors.Is(err, store.ErrDeviceNotFound) {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	}
	if errors.Is(err, store.ErrDeviceExists) || store.IsUniqueViolation(err) {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "a device named '" + name + "' already exists"})
	}
	if err != nil {
		return serverError(c, "rename device", err)
	}
	// Description is a separate write phase because rename returns early for
	// same-name updates: nil leaves the stored text untouched, any string
	// (including blank) replaces it. The upsert registers an unregistered
	// device, mirroring import auto-registration (ADR-0013).
	if description != nil {
		now := time.Now().UTC().Format(time.RFC3339)
		device, err = store.New(db).UpsertDeviceDescription(c.Context(), store.UpsertDeviceDescriptionParams{
			Name:        name,
			CreatedAt:   now,
			Description: sql.NullString{String: *description, Valid: true},
		})
		if err != nil {
			return serverError(c, "update device description", err)
		}
	}
	// Source follows the same write phase as description: nil leaves the
	// stored type untouched, a valid type replaces it.
	if source != nil {
		sourceValue, problem := (deviceBody{Source: source}).deviceSource()
		if problem != "" {
			return validationError(c, map[string]string{"source": problem})
		}
		now := time.Now().UTC().Format(time.RFC3339)
		device, err = store.New(db).UpsertDeviceSource(c.Context(), store.UpsertDeviceSourceParams{
			Name:      name,
			CreatedAt: now,
			Source:    sourceValue,
		})
		if err != nil {
			return serverError(c, "update device source", err)
		}
	}
	return c.JSON(registeredDeviceResponse(device))
}

// deviceFromSegment resolves the path segment to a device_name value;
// "_global" maps to the blank device. Fiber delivers route params raw, so
// percent-encoded names ("TEST%20PROGRAM") are decoded here; a segment
// carrying a literal '%' that is not a valid escape passes through as-is.
func deviceFromSegment(c fiber.Ctx) string {
	segment := c.Params("device")
	if segment == globalDeviceSegment {
		return ""
	}
	if decoded, err := url.PathUnescape(segment); err == nil {
		return decoded
	}
	return segment
}

// deviceBody keeps source optional for older clients and imported registrations.
type deviceBody struct {
	DeviceName  string  `json:"device_name"`
	Source      *string `json:"source"`
	Description *string `json:"description"`
}

func (body deviceBody) deviceSource() (sql.NullString, string) {
	if body.Source == nil {
		return sql.NullString{}, ""
	}
	source := strings.TrimSpace(*body.Source)
	if !validSources[source] {
		return sql.NullString{}, "must be BUILT-IN or DLL"
	}
	return sql.NullString{String: source, Valid: true}, ""
}

func registeredDeviceResponse(device store.Device) fiber.Map {
	var source *string
	if device.Source.Valid {
		source = &device.Source.String
	}
	var description *string
	if device.Description.Valid {
		description = &device.Description.String
	}
	return fiber.Map{"device_name": device.Name, "source": source, "description": description, "created_at": device.CreatedAt, "updated_at": device.UpdatedAt}
}

// getDevice reads one registered device for the overview header. Derived
// (unregistered) devices carry no registry metadata, so they answer 404 and
// the frontend renders them without a description.
func getDevice(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		name := deviceFromSegment(c)
		device, err := q.GetRegisteredDevice(c.Context(), name)
		if errors.Is(err, sql.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "device not registered"})
		}
		if err != nil {
			return serverError(c, "get device", err)
		}
		return c.JSON(registeredDeviceResponse(device))
	}
}

// maxDeviceNameRunes bounds a registered Device's name so list rows,
// URLs, and error messages stay sane (ticket 06).
const maxDeviceNameRunes = 256

// normalizeDeviceName applies ADR-0002's canonical device-value rule —
// trimmed and uppercased — everywhere a device name enters the system
// (registry create/rename, Function interfaces, dictionary, links, examples).
func normalizeDeviceName(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

// validateDeviceName checks the already-normalized name against the
// shared input rules and returns a field error, or "" when valid.
// The reserved names collide with the Global device's reserved "_global"
// segment / "(Global)" label in user-visible ways, so they are rejected.
func validateDeviceName(name string) string {
	if name == "_GLOBAL" || name == "GLOBAL" {
		return "is reserved for the Global device"
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "must not contain control characters"
		}
	}
	if utf8.RuneCountInString(name) > maxDeviceNameRunes {
		return fmt.Sprintf("is too long (max %d characters)", maxDeviceNameRunes)
	}
	return ""
}

func validateRegistryDeviceName(name string) string {
	if name == "." || name == ".." {
		return `cannot be "." or ".."`
	}
	return validateDeviceName(name)
}

// createDevice reserves a name in the devices registry (ADR-0010) before
// any content references it. The stored name follows ADR-0002's
// normalization rule: trimmed and uppercased. A name already present as a
// derived device (a Function interface or Troubleshooting guide device) or
// in the registry is rejected with a conflict.
func createDevice(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		var b deviceBody
		if err := c.Bind().Body(&b); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
		}
		name := normalizeDeviceName(b.DeviceName)
		if name == "" {
			return validationError(c, map[string]string{"device_name": "is required"})
		}
		if problem := validateRegistryDeviceName(name); problem != "" {
			return validationError(c, map[string]string{"device_name": problem})
		}
		source, problem := b.deviceSource()
		if problem != "" {
			return validationError(c, map[string]string{"source": problem})
		}

		// Derived devices are reserved by content: a name carried by any
		// Function interface or Troubleshooting guide already exists.
		uses, err := q.CountDeviceNameUsages(c.Context(), name)
		if err != nil {
			return serverError(c, "count device usages", err)
		}
		if uses > 0 {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{
				"error": "a device named '" + name + "' already exists",
			})
		}

		now := time.Now().UTC().Format(time.RFC3339)
		description := sql.NullString{}
		if b.Description != nil {
			description = sql.NullString{String: *b.Description, Valid: true}
		}
		dev, err := q.InsertDevice(c.Context(), store.InsertDeviceParams{
			Name:        name,
			CreatedAt:   now,
			UpdatedAt:   now,
			Source:      source,
			Description: description,
		})
		if err != nil {
			if store.IsUniqueViolation(err) {
				return c.Status(fiber.StatusConflict).JSON(fiber.Map{
					"error": "a device named '" + name + "' already exists",
				})
			}
			return serverError(c, "create device", err)
		}
		return c.Status(fiber.StatusCreated).JSON(registeredDeviceResponse(dev))
	}
}

func deleteDevice(db *sql.DB) fiber.Handler {
	return func(c fiber.Ctx) error {
		name := deviceFromSegment(c)
		var body struct {
			Confirmation string `json:"confirmation"`
		}
		if err := c.Bind().Body(&body); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
		}
		return deleteDeviceNamed(c, db, name, body.Confirmation)
	}
}

func deleteDeviceByName(db *sql.DB) fiber.Handler {
	return func(c fiber.Ctx) error {
		var body struct {
			DeviceName   string `json:"device_name"`
			Confirmation string `json:"confirmation"`
		}
		if err := c.Bind().Body(&body); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
		}
		return deleteDeviceNamed(c, db, body.DeviceName, body.Confirmation)
	}
}

func deleteDeviceNamed(c fiber.Ctx, db *sql.DB, name, confirmation string) error {
	if name == "" {
		return validationError(c, map[string]string{"device_name": "Global cannot be deleted"})
	}
	if confirmation != "DELETE "+name {
		return validationError(c, map[string]string{"confirmation": "must exactly match DELETE " + name})
	}
	err := store.DeleteDevice(c.Context(), db, name)
	if errors.Is(err, store.ErrDeviceNotFound) {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "device not found"})
	}
	var inUse *store.DeviceInUseError
	if errors.As(err, &inUse) {
		refusal := fiber.Map{"error": inUse.Error()}
		if len(inUse.Sequences) > 0 {
			refusal["sequences"] = inUse.Sequences
		}
		if len(inUse.Guides) > 0 {
			refusal["guides"] = inUse.Guides
		}
		return c.Status(fiber.StatusConflict).JSON(refusal)
	}
	if err != nil {
		return serverError(c, "delete device", err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
func listDevices(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		rows, err := q.ListDeviceScopes(c.Context())
		if err != nil {
			return serverError(c, "list devices", err)
		}
		sourceRows, err := q.ListDeviceSources(c.Context())
		if err != nil {
			return serverError(c, "list device types", err)
		}
		sourcesByName := map[string][]string{}
		for _, row := range sourceRows {
			if row.Source.Valid {
				sourcesByName[row.Name] = append(sourcesByName[row.Name], row.Source.String)
			}
		}
		items := make([]fiber.Map, 0, len(rows))
		for _, r := range rows {
			sources := sourcesByName[r.DeviceName]
			if sources == nil {
				sources = []string{}
			}
			var source *string
			if len(sources) == 1 {
				source = &sources[0]
			}
			items = append(items, fiber.Map{
				"device_name": r.DeviceName,
				"source":      source,
				"sources":     sources,
				"functions":   r.FunctionCount,
				"parameters":  r.ParameterCount,
				"criteria":    r.CriteriaCount,
				"examples":    r.ExampleCount,
			})
		}
		return c.JSON(fiber.Map{"items": items, "total": len(items)})
	}
}

// deviceFunctionSortColumns whitelists the sortable fields of the
// device-scoped Function lists. Named sorts keep the natural order the
// client used to compute, so the full match set is sorted in Go (the
// sequences.go pattern); any other value keeps the SQL default
// (name, source, interface) order and pages in the database.
var deviceFunctionSortColumns = map[string]func(a, b store.Function) int{
	"name":       func(a, b store.Function) int { return naturalCompare(a.Name, b.Name) },
	"source":     func(a, b store.Function) int { return naturalCompare(a.Source, b.Source) },
	"interface":  func(a, b store.Function) int { return naturalCompare(a.Interface, b.Interface) },
	"category":   func(a, b store.Function) int { return naturalCompare(a.Category, b.Category) },
	"updated_at": func(a, b store.Function) int { return strings.Compare(a.UpdatedAt, b.UpdatedAt) },
}

func deviceFunctions(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		device := deviceFromSegment(c)
		lq := parseListQuery(c)
		searchAll := strings.TrimSpace(c.Query("search_all"))
		// Filter values stay verbatim: the former client-side filter
		// compared the raw query value, so padded stored values keep
		// their padding. The unscoped catalog keeps its trimmed parsing.
		rawFilter := func(name string) sql.NullString {
			if v := c.Query(name); v != "" {
				return sql.NullString{String: v, Valid: true}
			}
			return sql.NullString{}
		}
		match := store.DeviceFunctionInScopeParams{
			Device:          device,
			Search:          nullStrPtr(&lq.search),
			SearchAll:       nullStrPtr(&searchAll),
			Source:          rawFilter("source"),
			InterfaceFilter: rawFilter("interface"),
			Category:        rawFilter("category"),
			ExecutionRole:   rawFilter("execution_role"),
			ExecutionPhase:  rawFilter("execution_phase"),
		}
		total, err := q.CountFunctionsByDeviceScope(c.Context(), store.CountFunctionsByDeviceScopeParams{
			Device:          match.Device,
			Search:          match.Search,
			SearchAll:       match.SearchAll,
			Source:          match.Source,
			InterfaceFilter: match.InterfaceFilter,
			Category:        match.Category,
			ExecutionRole:   match.ExecutionRole,
			ExecutionPhase:  match.ExecutionPhase,
		})
		if err != nil {
			return serverError(c, "count device functions", err)
		}
		compare := deviceFunctionSortColumns[lq.sortCol]
		locate, locateErr := strconv.ParseInt(c.Query("function_id"), 10, 64)
		// Custom sorts and the function_id lookup need the whole match set;
		// the default order pages in the database.
		fetchAll := compare != nil || (locateErr == nil && locate > 0)
		params := store.ListFunctionsByDeviceScopeParams{
			Device:          match.Device,
			Search:          match.Search,
			SearchAll:       match.SearchAll,
			Source:          match.Source,
			InterfaceFilter: match.InterfaceFilter,
			Category:        match.Category,
			ExecutionRole:   match.ExecutionRole,
			ExecutionPhase:  match.ExecutionPhase,
			PageSize:        lq.pageSize,
			PageOffset:      lq.offset(),
		}
		if fetchAll {
			params.PageSize = math.MaxInt64
			params.PageOffset = 0
		}
		rows, err := q.ListFunctionsByDeviceScope(c.Context(), params)
		if err != nil {
			return serverError(c, "list device functions", err)
		}
		if compare != nil {
			slices.SortStableFunc(rows, func(a, b store.Function) int {
				if lq.sortDesc {
					return compare(b, a)
				}
				return compare(a, b)
			})
		}
		// function_id moves to the page holding the row, as on the catalog
		// endpoint; an absent or out-of-scope id keeps the requested page.
		if locateErr == nil && locate > 0 {
			if i := slices.IndexFunc(rows, func(f store.Function) bool { return f.ID == locate }); i >= 0 {
				lq.page = int64(i)/lq.pageSize + 1
			}
		}
		if fetchAll {
			start := min(lq.offset(), int64(len(rows)))
			rows = rows[start:min(start+lq.pageSize, int64(len(rows)))]
		}
		var selected *fiber.Map
		if id, err := strconv.ParseInt(c.Query("selected_id"), 10, 64); err == nil && id > 0 {
			match.FunctionID = id
			row, err := q.DeviceFunctionInScope(c.Context(), match)
			if err == nil {
				m := functionResponse(row)
				selected = &m
			} else if !errors.Is(err, sql.ErrNoRows) {
				return serverError(c, "load selected device function", err)
			}
		}
		items := make([]fiber.Map, 0, len(rows))
		for _, f := range rows {
			items = append(items, functionResponse(f))
		}
		out := fiber.Map{
			"items":     items,
			"total":     total,
			"page":      lq.page,
			"page_size": lq.pageSize,
		}
		if selected != nil {
			out["selected"] = *selected
		}
		return c.JSON(out)
	}
}
