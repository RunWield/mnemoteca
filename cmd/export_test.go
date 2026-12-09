package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RunWield/mnemoteca/internal/backup"
	"github.com/RunWield/mnemoteca/internal/db"
	"github.com/spf13/pflag"
)

func TestExportCmd_NoFlags(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("MNEMOTECA_DB_PATH", filepath.Join(tmpDir, "mnemoteca.db"))
	resetExportFlagsForTest(t)

	outBuf := new(bytes.Buffer)
	rootCmd.SetOut(outBuf)
	rootCmd.SetErr(outBuf)

	rootCmd.SetArgs([]string{"export"})
	err := rootCmd.Execute()
	if err == nil {
		t.Error("expected error when no flags provided")
	}
}

func TestExportCmd_CollectionNotFound(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("MNEMOTECA_DB_PATH", filepath.Join(tmpDir, "mnemoteca.db"))
	resetExportFlagsForTest(t)

	outBuf := new(bytes.Buffer)
	rootCmd.SetOut(outBuf)
	rootCmd.SetErr(outBuf)

	rootCmd.SetArgs([]string{"export", "--name", "nonexistent"})
	err := rootCmd.Execute()
	if err == nil {
		t.Error("expected error for nonexistent collection")
	}
}

func TestExportCmd_GlobalFreshDatabaseLazilyInitializesEmptyExport(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("MNEMOTECA_DB_PATH", filepath.Join(tmpDir, "mnemoteca.db"))
	resetExportFlagsForTest(t)

	outBuf := new(bytes.Buffer)
	rootCmd.SetOut(outBuf)
	rootCmd.SetErr(outBuf)

	outputPath := filepath.Join(tmpDir, "global.jsonl")
	rootCmd.SetArgs([]string{"export", "--global", "--output", outputPath, "--no-embeddings"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("fresh global export error: %v", err)
	}
	if !strings.Contains(outBuf.String(), `Exported 0 documents from "global"`) {
		t.Fatalf("expected empty global export output, got: %s", outBuf.String())
	}

	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("reading output file: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected header-only export, got %d lines: %q", len(lines), string(data))
	}
	var header backup.Header
	if err := json.Unmarshal([]byte(lines[0]), &header); err != nil {
		t.Fatalf("parsing header: %v", err)
	}
	if header.Collection != "global" || header.DocCount != 0 {
		t.Fatalf("header = %#v, want global doc_count 0", header)
	}

	database, err := openDB()
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer database.Close() //nolint:errcheck
	if got := countCollectionsNamedForTest(t, database, "global"); got != 1 {
		t.Fatalf("global collection count = %d, want 1", got)
	}
}

func TestExportCmd_SingleCollection(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("MNEMOTECA_DB_PATH", filepath.Join(tmpDir, "mnemoteca.db"))
	resetExportFlagsForTest(t)

	// Create collection with a document.
	database, err := db.Open(filepath.Join(tmpDir, "mnemoteca.db"))
	if err != nil {
		t.Fatalf("opening DB: %v", err)
	}
	if err := database.EnsureVectorTable(3); err != nil {
		t.Fatalf("ensuring vector table: %v", err)
	}
	col, err := database.CreateCollection("myproject")
	if err != nil {
		t.Fatalf("creating collection: %v", err)
	}
	_, err = database.InsertDocumentWithVector(col.ID, "test content", nil, []float32{1, 2, 3})
	if err != nil {
		t.Fatalf("inserting: %v", err)
	}
	database.Close() //nolint:errcheck

	outBuf := new(bytes.Buffer)
	rootCmd.SetOut(outBuf)
	rootCmd.SetErr(outBuf)

	outputPath := filepath.Join(tmpDir, "out.jsonl")
	rootCmd.SetArgs([]string{"export", "--name", "myproject", "-o", outputPath})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("export failed: %v", err)
	}

	output := outBuf.String()
	if !strings.Contains(output, "Exported 1 documents") {
		t.Errorf("unexpected output: %s", output)
	}

	// Verify file exists and has valid JSONL.
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("reading output file: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines (header + 1 doc), got %d", len(lines))
	}

	var header backup.Header
	if err := json.Unmarshal([]byte(lines[0]), &header); err != nil {
		t.Fatalf("parsing header: %v", err)
	}
	if header.Collection != "myproject" {
		t.Errorf("header collection = %q", header.Collection)
	}

	// Verify document includes original_document_id.
	var doc backup.DocRecord
	if err := json.Unmarshal([]byte(lines[1]), &doc); err != nil {
		t.Fatalf("parsing doc: %v", err)
	}
	if doc.OriginalDocumentID == 0 {
		t.Error("doc should have non-zero original_document_id")
	}
	if len(doc.Vector) != 3 {
		t.Errorf("doc vector length = %d, want 3", len(doc.Vector))
	}
}

// Tests using --all come last because Cobra bool flags persist across test
// runs in the same process (rootCmd is a package-level variable).

func TestExportCmd_AllEmpty(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("MNEMOTECA_DB_PATH", filepath.Join(tmpDir, "mnemoteca.db"))
	resetExportFlagsForTest(t)

	outBuf := new(bytes.Buffer)
	rootCmd.SetOut(outBuf)
	rootCmd.SetErr(outBuf)

	rootCmd.SetArgs([]string{"export", "--all", "--yes", "--name", ""})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("export --all failed: %v", err)
	}

	if !strings.Contains(outBuf.String(), "No collections to export") {
		t.Errorf("unexpected output: %s", outBuf.String())
	}
}

func TestExportCmd_ConflictingFlags(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("MNEMOTECA_DB_PATH", filepath.Join(tmpDir, "mnemoteca.db"))
	resetExportFlagsForTest(t)

	outBuf := new(bytes.Buffer)
	rootCmd.SetOut(outBuf)
	rootCmd.SetErr(outBuf)

	rootCmd.SetArgs([]string{"export", "--all", "--name", "foo"})
	err := rootCmd.Execute()
	if err == nil {
		t.Error("expected error when --all and --name both provided")
	}
}

func resetExportFlagsForTest(t *testing.T) {
	t.Helper()
	for name, value := range map[string]string{
		"name":          "",
		"global":        "false",
		"all":           "false",
		"output":        "",
		"yes":           "false",
		"no-embeddings": "false",
	} {
		if err := exportCmd.Flags().Set(name, value); err != nil {
			t.Fatalf("reset flag %s: %v", name, err)
		}
	}
	exportCmd.Flags().VisitAll(func(f *pflag.Flag) {
		f.Changed = false
	})
}
