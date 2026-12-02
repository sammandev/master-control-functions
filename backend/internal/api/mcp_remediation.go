package api

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"webprogfndb/internal/store"
)

var errBulkRequestHandled = errors.New("bulk request already handled")

type reviewedBulkKey struct {
	FunctionID int64  `json:"function_id"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
}

type bulkKeysRequest struct {
	FunctionIDs  []int64           `json:"function_ids"`
	ReviewedKeys []reviewedBulkKey `json:"reviewed_keys"`
	Scope        string            `json:"scope"`
	AuditedBy    string            `json:"audited_by"`
	Note         string            `json:"note"`
}

type bulkKeyRef struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type bulkKeyResult struct {
	FunctionID      int64        `json:"function_id"`
	Function        string       `json:"function"`
	Status          string       `json:"status"`
	Reason          string       `json:"reason"`
	GrammarEncoding string       `json:"grammar_encoding"`
	GrammarScope    string       `json:"grammar_scope"`
	KeyCount        int          `json:"key_count"`
	Keys            []bulkKeyRef `json:"keys"`
}

type bulkKeyCandidate struct {
	Function store.Function
	Result   bulkKeyResult
}

func validateBulkKeyRequest(body *bulkKeysRequest, requireAuditor bool) map[string]string {
	fields := map[string]string{}
	if len(body.FunctionIDs) == 0 {
		fields["function_ids"] = "is required"
	} else if len(body.FunctionIDs) > 500 {
		fields["function_ids"] = "must contain at most 500 unique functions"
	} else {
		seen := map[int64]bool{}
		for _, id := range body.FunctionIDs {
			if id <= 0 || seen[id] {
				fields["function_ids"] = "must contain positive unique ids"
				break
			}
			seen[id] = true
		}
	}
	if !grammarScopes[body.Scope] {
		fields["scope"] = "must be line or bundle"
	}
	if requireAuditor && body.AuditedBy == "" {
		fields["audited_by"] = "is required"
	}
	if requireAuditor && len(body.ReviewedKeys) == 0 {
		fields["reviewed_keys"] = "is required"
	}
	return fields
}

func collectBulkKeyCandidates(ctx context.Context, q *store.Queries, ids []int64, scope string) ([]bulkKeyCandidate, error) {
	catalog, err := loadMCPCatalog(ctx, q)
	if err != nil {
		return nil, err
	}
	byID := map[int64]store.Function{}
	for _, f := range catalog.functions {
		byID[f.ID] = f
	}
	out := make([]bulkKeyCandidate, 0, len(ids))
	for _, id := range ids {
		f, ok := byID[id]
		if !ok {
			out = append(out, bulkKeyCandidate{Result: bulkKeyResult{
				FunctionID: id, Status: "skipped", Reason: "function_not_found", Keys: []bulkKeyRef{},
			}})
			continue
		}
		report := catalog.readiness(f)
		row := bulkKeyResult{
			FunctionID: id, Function: scriptDevice(f.Source, f.Interface) + " / " + f.Name,
			Status: "skipped", Keys: []bulkKeyRef{},
		}
		if report.Grammar != nil {
			row.GrammarEncoding, row.GrammarScope = report.Grammar.Encoding, report.Grammar.Scope
		}
		if report.Grammar == nil || report.Grammar.Encoding != "named" {
			row.Reason = "named_grammar_required"
			out = append(out, bulkKeyCandidate{Function: f, Result: row})
			continue
		}
		appendKeys := func(kind string, fields []readinessField) {
			for _, field := range fields {
				covered := field.ScriptKey == "line" || (scope == "bundle" && field.ScriptKey == "bundle")
				if !covered {
					row.Keys = append(row.Keys, bulkKeyRef{Kind: kind, Name: field.Name})
				}
			}
		}
		appendKeys("parameter", report.Parameters)
		appendKeys("criterion", report.Criteria)
		if len(row.Keys) == 0 {
			row.Reason = "no_unaudited_keys"
		} else {
			row.Status = "eligible"
			row.KeyCount = len(row.Keys)
		}
		out = append(out, bulkKeyCandidate{Function: f, Result: row})
	}
	return out, nil
}

func bulkResults(candidates []bulkKeyCandidate) []bulkKeyResult {
	results := make([]bulkKeyResult, 0, len(candidates))
	for _, candidate := range candidates {
		results = append(results, candidate.Result)
	}
	return results
}

func parseBulkKeysRequest(c fiber.Ctx, requireAuditor bool) (bulkKeysRequest, error) {
	var body bulkKeysRequest
	if err := c.Bind().Body(&body); err != nil {
		_ = c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid JSON body"})
		return body, errBulkRequestHandled
	}
	body.Scope = strings.TrimSpace(body.Scope)
	body.AuditedBy = strings.TrimSpace(body.AuditedBy)
	body.Note = strings.TrimSpace(body.Note)
	if fields := validateBulkKeyRequest(&body, requireAuditor); len(fields) > 0 {
		_ = validationError(c, fields)
		return body, errBulkRequestHandled
	}
	return body, nil
}

func previewBulkScriptKeys(q *store.Queries) fiber.Handler {
	return func(c fiber.Ctx) error {
		body, err := parseBulkKeysRequest(c, false)
		if err != nil {
			if errors.Is(err, errBulkRequestHandled) {
				return nil
			}
			return err
		}
		candidates, dbErr := collectBulkKeyCandidates(c.Context(), q, body.FunctionIDs, body.Scope)
		if dbErr != nil {
			return serverError(c, "preview bulk key audits", dbErr)
		}
		eligible, skipped, keys := 0, 0, 0
		for _, candidate := range candidates {
			if candidate.Result.Status == "eligible" {
				eligible++
				keys += candidate.Result.KeyCount
			} else {
				skipped++
			}
		}
		return c.JSON(fiber.Map{
			"eligible_function_count": eligible,
			"skipped_function_count":  skipped,
			"candidate_key_count":     keys,
			"results":                 bulkResults(candidates),
		})
	}
}

func bulkAuditScriptKeys(q *store.Queries, d *sql.DB) fiber.Handler {
	return func(c fiber.Ctx) error {
		body, err := parseBulkKeysRequest(c, true)
		if err != nil {
			if errors.Is(err, errBulkRequestHandled) {
				return nil
			}
			return err
		}
		tx, err := d.BeginTx(c.Context(), &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			return serverError(c, "begin bulk key audit", err)
		}
		fail := func(action string, err error) error {
			_ = tx.Rollback()
			return serverError(c, action, err)
		}
		tq := q.WithTx(tx)
		candidates, err := collectBulkKeyCandidates(c.Context(), tq, body.FunctionIDs, body.Scope)
		if err != nil {
			return fail("recompute bulk key candidates", err)
		}
		reviewed := map[int64]map[string]bool{}
		for _, key := range body.ReviewedKeys {
			if reviewed[key.FunctionID] == nil {
				reviewed[key.FunctionID] = map[string]bool{}
			}
			reviewed[key.FunctionID][key.Kind+"\x00"+key.Name] = true
		}
		now := time.Now().UTC().Format(time.RFC3339)
		applied, audited, skipped := 0, 0, 0
		for i := range candidates {
			row := &candidates[i].Result
			if row.Status == "eligible" {
				kept := row.Keys[:0]
				for _, key := range row.Keys {
					if reviewed[row.FunctionID][key.Kind+"\x00"+key.Name] {
						kept = append(kept, key)
					}
				}
				row.Keys = kept
				row.KeyCount = len(kept)
				if len(kept) == 0 {
					row.Status = "skipped"
					row.Reason = "no_reviewed_keys"
				}
			}
			if row.Status != "eligible" {
				skipped++
				continue
			}
			f := candidates[i].Function
			for _, key := range row.Keys {
				_, err = tq.UpsertScriptKeyAudit(c.Context(), store.UpsertScriptKeyAuditParams{
					FunctionSource: f.Source, FunctionInterface: f.Interface, FunctionName: f.Name,
					Kind: key.Kind, Name: key.Name, Scope: body.Scope,
					AuditedBy: body.AuditedBy, AuditedAt: now, Note: body.Note, Now: now,
				})
				if err != nil {
					return fail("write bulk key audit", err)
				}
				applied++
			}
			row.Status = "audited"
			audited++
		}
		if err := tx.Commit(); err != nil {
			return serverError(c, "commit bulk key audit", err)
		}
		return c.JSON(fiber.Map{
			"audited_function_count": audited,
			"skipped_function_count": skipped,
			"applied_key_count":      applied,
			"results":                bulkResults(candidates),
		})
	}
}
