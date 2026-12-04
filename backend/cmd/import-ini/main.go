package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"

	"webprogfndb/internal/db"
	"webprogfndb/internal/iniimport"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "import-ini:", err)
		os.Exit(1)
	}
}

func run() error {
	dir := flag.String("dir", "", "directory containing INI test-script files")
	dryRun := flag.Bool("dry-run", false, "print planned inserts and NULL-source backfills without writing")
	parseOnly := flag.Bool("parse-only", false, "scan and summarize INI rows without connecting to PostgreSQL")
	flag.Parse()
	if *dir == "" || flag.NArg() != 0 {
		return fmt.Errorf("usage: import-ini -dir <path> [-dry-run] [-parse-only]")
	}

	log.Printf("Scanning INI directory: %s", *dir)
	parsed, err := iniimport.ParseDir(*dir)
	if err != nil {
		return err
	}
	log.Printf("Scanned %d INI files: %d executable rows, %d macro definitions, %d malformed pipe rows",
		parsed.Files, len(parsed.Rows), len(parsed.MacroDefinitions), len(parsed.Skipped))

	if *parseOnly {
		printParseSummary(parsed)
		return nil
	}

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return fmt.Errorf("DATABASE_URL environment variable is required")
	}
	d, err := db.OpenPostgres(dsn)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer d.Close()

	if *dryRun {
		// A dry run must be write-free. Migrations are therefore not applied;
		// the catalog read below fails loudly if the database is too old.
		version, err := db.CurrentVersion(d)
		if err != nil {
			return fmt.Errorf("read schema version (dry-run does not migrate): %w", err)
		}
		log.Printf("PostgreSQL schema version %d (dry-run: migrations not applied)", version)
	} else {
		if err := db.MigratePostgres(d); err != nil {
			return fmt.Errorf("migrate database: %w", err)
		}
		version, err := db.CurrentVersion(d)
		if err != nil {
			return fmt.Errorf("read schema version: %w", err)
		}
		log.Printf("PostgreSQL database migrated to schema version %d", version)
	}

	log.Printf("Planning additive INI catalog import...")
	res, err := iniimport.Import(context.Background(), d, parsed, *dryRun)
	if err != nil {
		return err
	}
	for _, backfill := range res.Plan.SourceBackfills {
		if *dryRun {
			log.Printf("dry-run: would backfill device source %s: NULL -> %s", backfill.Name, backfill.Source)
		} else {
			log.Printf("backfilled device source %s: NULL -> %s", backfill.Name, backfill.Source)
		}
	}
	printImportSummary(parsed, res)
	return nil
}

func printImportSummary(parsed iniimport.ParseResult, res *iniimport.ImportResult) {
	if res.DryRun {
		fmt.Printf("\n=== INI Import Dry Run (no changes written) ===\n")
	} else {
		fmt.Printf("\n=== INI Import Successful ===\n")
	}
	fmt.Printf("Files scanned: %d\n", parsed.Files)
	fmt.Printf("Executable rows: %d\n", res.Plan.ExecutableRows)
	fmt.Printf("Catalog references: %d\n", res.Plan.CatalogRows)
	fmt.Printf("Macro definitions: %d\n", res.Plan.MacroDefinitions)
	fmt.Printf("  devices created: %d\n", res.Summary.DevicesCreated)
	fmt.Printf("  functions created: %d\n", res.Summary.FunctionsCreated)
	fmt.Printf("  sources backfilled: %d\n", res.Summary.SourcesBackfilled)
	fmt.Printf("  rows skipped: %d\n", res.Summary.RowsSkipped)

	if len(res.Plan.Devices) > 0 {
		fmt.Printf("Devices:\n")
		for _, device := range res.Plan.Devices {
			fmt.Printf("  + %s (source %s; first seen %s:%d as %q)\n",
				device.Name, device.Source, device.File, device.Line, device.Token)
		}
	}
	if len(res.Plan.SourceBackfills) > 0 {
		fmt.Printf("Source backfills:\n")
		for _, backfill := range res.Plan.SourceBackfills {
			fmt.Printf("  ~ %s: NULL -> %s (first seen %s:%d as %q)\n",
				backfill.Name, backfill.Source, backfill.File, backfill.Line, backfill.Token)
		}
	}
	var executableFunctions, macroFunctions []iniimport.FunctionInsert
	for _, fn := range res.Plan.Functions {
		if fn.MacroDefinition {
			macroFunctions = append(macroFunctions, fn)
		} else {
			executableFunctions = append(executableFunctions, fn)
		}
	}
	if len(executableFunctions) > 0 {
		fmt.Printf("Functions:\n")
		for _, fn := range executableFunctions {
			fmt.Printf("  + %s/%s/%s (first seen %s:%d as %q)\n",
				fn.Source, fn.Interface, fn.Name, fn.File, fn.Line, fn.Token)
		}
	}
	if len(macroFunctions) > 0 {
		fmt.Printf("Macro functions:\n")
		for _, fn := range macroFunctions {
			fmt.Printf("  + %s/%s/%s (defined %s:%d)\n",
				fn.Source, fn.Interface, fn.Name, fn.File, fn.Line)
		}
	}
	printSkipped(res.Plan.Skipped)
}

func printParseSummary(parsed iniimport.ParseResult) {
	type pair struct {
		device   string
		function string
		rows     int
	}
	byPair := map[string]*pair{}
	macroRows := 0
	invalidRows := 0
	for _, row := range parsed.Rows {
		device := strings.TrimSpace(row.DeviceToken)
		function := strings.TrimSpace(row.FunctionName)
		if strings.EqualFold(device, "macro") {
			macroRows++
			continue
		}
		if device == "" || function == "" {
			invalidRows++
			continue
		}
		key := strings.ToUpper(device) + "\x00" + strings.ToUpper(function)
		entry := byPair[key]
		if entry == nil {
			entry = &pair{device: device, function: function}
			byPair[key] = entry
		}
		entry.rows++
	}
	pairs := make([]pair, 0, len(byPair))
	for _, entry := range byPair {
		pairs = append(pairs, *entry)
	}
	sort.Slice(pairs, func(i, j int) bool {
		left := strings.ToUpper(pairs[i].device) + "\x00" + strings.ToUpper(pairs[i].function)
		right := strings.ToUpper(pairs[j].device) + "\x00" + strings.ToUpper(pairs[j].function)
		return left < right
	})

	fmt.Printf("\n=== INI Parse Summary ===\n")
	fmt.Printf("Files scanned: %d\n", parsed.Files)
	fmt.Printf("Executable rows: %d\n", len(parsed.Rows))
	fmt.Printf("Catalog reference rows: %d\n", len(parsed.Rows)-macroRows-invalidRows)
	fmt.Printf("Macro rows: %d\n", macroRows)
	fmt.Printf("Macro definitions: %d\n", len(parsed.MacroDefinitions))
	for _, macro := range parsed.MacroDefinitions {
		fmt.Printf("  %s (%s:%d)\n", macro.Name, macro.File, macro.Line)
	}
	if invalidRows > 0 {
		fmt.Printf("Rows with empty device/function: %d\n", invalidRows)
	}
	fmt.Printf("Referenced device/function pairs: %d\n", len(pairs))
	for _, entry := range pairs {
		fmt.Printf("  %s | %s | rows: %d\n", entry.device, entry.function, entry.rows)
	}
	fmt.Printf("  malformed pipe rows: %d\n", len(parsed.Skipped))
	printSkipped(parsed.Skipped)
}

func printSkipped(skipped []iniimport.SkippedRow) {
	if len(skipped) == 0 {
		return
	}
	fmt.Printf("Skipped rows: %d (first 10):\n", len(skipped))
	for i, row := range skipped {
		if i >= 10 {
			break
		}
		fmt.Printf("  %s:%d %s: %s\n", row.File, row.Line, row.Key, row.Reason)
	}
}
