package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func TestSearchCmd_GlobalFreshDatabaseFTSOnlyLazilyInitializes(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("MNEMOTECA_DB_PATH", filepath.Join(tmpDir, "mnemoteca.db"))
	resetSearchFlagsForTest(t)

	outBuf := new(bytes.Buffer)
	rootCmd.SetOut(outBuf)
	rootCmd.SetErr(outBuf)
	rootCmd.SetArgs([]string{"search", "--global", "--fts-only", "--no-rerank", "--format", "plain", "anything"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("fresh global fts-only search error: %v", err)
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

func TestSearchCmd_Empty(t *testing.T) {
	resetSearchFlagsForTest(t)
	outBuf := new(bytes.Buffer)
	rootCmd.SetOut(outBuf)
	rootCmd.SetErr(outBuf)

	// Error: Empty query
	rootCmd.SetArgs([]string{"search", ""})
	err := rootCmd.Execute()
	if err == nil {
		t.Error("expected error for empty search query")
	}
}

func TestSearchCmd_InvalidFormat(t *testing.T) {
	resetSearchFlagsForTest(t)
	outBuf := new(bytes.Buffer)
	rootCmd.SetOut(outBuf)
	rootCmd.SetErr(outBuf)

	// Error: Invalid format
	rootCmd.SetArgs([]string{"search", "query", "--format", "invalid-fmt"})
	err := rootCmd.Execute()
	if err == nil {
		t.Error("expected error for invalid format")
	}
}

func TestSearchCmd_FTSOnlyMode_EndToEndWithoutModels(t *testing.T) {
	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "xdg-data")
	emptyCfg := filepath.Join(tmpDir, "empty.yaml")
	if err := os.WriteFile(emptyCfg, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_DATA_HOME", dataDir)
	t.Setenv("LOCALAPPDATA", dataDir)
	t.Setenv("MNEMOTECA_CONFIG", emptyCfg)
	t.Setenv("MNEMOTECA_DB_PATH", filepath.Join(tmpDir, "mnemoteca.db"))
	t.Setenv("MNEMOTECA_FTS_ONLY", "1")

	resetCommandFlagsForTest(t, addCmd, map[string]string{"name": "", "global": "false", "file": "", "stdin": "false"}, "tag")
	resetCommandFlagsForTest(t, importCmd, map[string]string{"name": "", "dir": "", "agent": "", "global": "false", "dry-run": "false", "include-user": "false"}, "path")
	resetCommandFlagsForTest(t, initCmd, map[string]string{"name": "", "global": "false"}, "")
	t.Cleanup(func() {
		resetSearchFlagsForTest(t)
		resetExportFlagsForTest(t)
		resetCommandFlagsForTest(t, addCmd, map[string]string{"name": "", "global": "false", "file": "", "stdin": "false"}, "tag")
		resetCommandFlagsForTest(t, importCmd, map[string]string{"name": "", "dir": "", "agent": "", "global": "false", "dry-run": "false", "include-user": "false"}, "path")
		resetCommandFlagsForTest(t, initCmd, map[string]string{"name": "", "global": "false"}, "")
	})

	runCmd := func(args ...string) string {
		t.Helper()
		resetSearchFlagsForTest(t)
		outBuf := new(bytes.Buffer)
		rootCmd.SetOut(outBuf)
		rootCmd.SetErr(outBuf)
		oldStdout := os.Stdout
		r, w, pipeErr := os.Pipe()
		if pipeErr != nil {
			t.Fatal(pipeErr)
		}
		os.Stdout = w
		rootCmd.SetArgs(args)
		execErr := rootCmd.Execute()
		w.Close() //nolint:errcheck
		os.Stdout = oldStdout
		var stdoutBuf bytes.Buffer
		_, _ = io.Copy(&stdoutBuf, r)
		if execErr != nil {
			t.Fatalf("command %v failed: %v\nout:\n%s\nstdout:\n%s", args, execErr, outBuf.String(), stdoutBuf.String())
		}
		return outBuf.String() + stdoutBuf.String()
	}

	runCmd("init", "--name", "docs")
	runCmd("add", "--name", "docs", "--tag", "alpha", "fts mode alpha document")

	searchOut := runCmd("search", "--name", "docs", "--format", "json", "alpha")
	var parsed searchJSONOutput
	if err := json.Unmarshal([]byte(searchOut), &parsed); err != nil {
		t.Fatalf("parse search JSON %q: %v", searchOut, err)
	}
	if parsed.Count != 1 || len(parsed.Results) != 1 {
		t.Fatalf("expected 1 search hit, got %+v", parsed)
	}

	docID := strconvID(t, parsed.Results[0].DocumentID)
	updatedFile := filepath.Join(tmpDir, "updated.txt")
	if err := os.WriteFile(updatedFile, []byte("updated beta document"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := executeUpdateForTest(t, "update", "--name", "docs", docID, "--file", updatedFile, "--replace-tags", "--tag", "beta"); err != nil {
		t.Fatalf("update failed: %v", err)
	}

	updatedOut := runCmd("search", "--name", "docs", "--format", "json", "updated")
	var updatedParsed searchJSONOutput
	if err := json.Unmarshal([]byte(updatedOut), &updatedParsed); err != nil {
		t.Fatalf("parse updated search JSON %q: %v", updatedOut, err)
	}
	if updatedParsed.Count != 1 {
		t.Fatalf("expected updated document in search results, got %+v", updatedParsed)
	}

	exportPath := filepath.Join(tmpDir, "docs.jsonl")
	resetExportFlagsForTest(t)
	runCmd("export", "--name", "docs", "--output", exportPath)
	rawExport, err := os.ReadFile(exportPath)
	if err != nil {
		t.Fatal(err)
	}
	rawStr := string(rawExport)
	if !strings.Contains(rawStr, `"doc_count":1`) || strings.Contains(rawStr, `"embedding"`) {
		t.Fatalf("expected FTS-only export without embeddings, got:\n%s", rawStr)
	}

	resetCommandFlagsForTest(t, importCmd, map[string]string{"name": "", "dir": "", "agent": "", "global": "false", "dry-run": "false", "include-user": "false"}, "path")
	runCmd("import", "--name", "docs_copy", exportPath)
	copyOut := runCmd("search", "--name", "docs_copy", "--format", "json", "updated")
	var copyParsed searchJSONOutput
	if err := json.Unmarshal([]byte(copyOut), &copyParsed); err != nil {
		t.Fatalf("parse imported search JSON %q: %v", copyOut, err)
	}
	if copyParsed.Count != 1 {
		t.Fatalf("expected imported document in search results, got %+v", copyParsed)
	}

	runCmd("delete", docID)
	afterDelete := runCmd("search", "--name", "docs", "--format", "json", "updated")
	var deletedParsed searchJSONOutput
	if err := json.Unmarshal([]byte(afterDelete), &deletedParsed); err != nil {
		t.Fatalf("parse post-delete search JSON %q: %v", afterDelete, err)
	}
	if deletedParsed.Count != 0 {
		t.Fatalf("expected 0 results after delete, got %+v", deletedParsed)
	}
}

func TestSearchCmd_FTSOnlyMode_RejectsVectorModes(t *testing.T) {
	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "xdg-data")
	emptyCfg := filepath.Join(tmpDir, "empty.yaml")
	if err := os.WriteFile(emptyCfg, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_DATA_HOME", dataDir)
	t.Setenv("LOCALAPPDATA", dataDir)
	t.Setenv("MNEMOTECA_CONFIG", emptyCfg)
	t.Setenv("MNEMOTECA_DB_PATH", filepath.Join(tmpDir, "mnemoteca.db"))
	t.Setenv("MNEMOTECA_FTS_ONLY", "1")
	t.Cleanup(func() {
		resetSearchFlagsForTest(t)
		resetCommandFlagsForTest(t, initCmd, map[string]string{"name": "", "global": "false"}, "")
	})

	outBuf := new(bytes.Buffer)
	rootCmd.SetOut(outBuf)
	rootCmd.SetErr(outBuf)
	rootCmd.SetArgs([]string{"init", "--name", "docs"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("init failed: %v", err)
	}

	for _, args := range [][]string{
		{"search", "--name", "docs", "--vector-only", "alpha"},
		{"search", "--name", "docs", "--fusion", "vector-bm25", "alpha"},
	} {
		resetSearchFlagsForTest(t)
		outBuf.Reset()
		rootCmd.SetArgs(args)
		if err := rootCmd.Execute(); err == nil {
			t.Fatalf("expected error for %v in FTS-only mode", args)
		}
	}
}

func resetSearchFlagsForTest(t *testing.T) {
	t.Helper()
	resetCommandFlagsForTest(t, searchCmd, map[string]string{
		"name":              "",
		"global":            "false",
		"limit":             "3",
		"rrf-k":             "0",
		"fusion":            "vector-bm25",
		"rerank-candidates": "0",
		"no-rerank":         "false",
		"fts-only":          "false",
		"vector-only":       "false",
		"no-threshold":      "false",
		"debug":             "false",
		"format":            "color",
	}, "tag")
}

func resetCommandFlagsForTest(t *testing.T, command *cobra.Command, defaults map[string]string, sliceFlag string) {
	t.Helper()
	for name, value := range defaults {
		if err := command.Flags().Set(name, value); err != nil {
			t.Fatalf("reset flag %s: %v", name, err)
		}
	}
	if sliceFlag != "" {
		flag := command.Flags().Lookup(sliceFlag)
		if flag == nil {
			t.Fatalf("%s flag not found", sliceFlag)
		}
		sliceValue, ok := flag.Value.(interface{ Replace([]string) error })
		if !ok {
			t.Fatalf("%s flag does not support slice replacement", sliceFlag)
		}
		if err := sliceValue.Replace(nil); err != nil {
			t.Fatalf("reset %s flag: %v", sliceFlag, err)
		}
	}
	command.Flags().VisitAll(func(f *pflag.Flag) {
		f.Changed = false
	})
}
