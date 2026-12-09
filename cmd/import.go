package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/RunWield/mnemoteca/internal/backup"
	"github.com/RunWield/mnemoteca/internal/config"
	"github.com/RunWield/mnemoteca/internal/db"
	"github.com/RunWield/mnemoteca/internal/embedding"
	"github.com/spf13/cobra"
)

// importCmd imports collections from JSONL files.
var importCmd = &cobra.Command{
	Use:   "import <file.jsonl>",
	Short: "Import collections from JSONL files or agent memory",
	Long: `Import one or more collections from JSONL files exported by 'mnemoteca export'.

When the file includes vector embeddings, the import is fast and model-independent
(no re-embedding required).

When importing a file exported with --no-embeddings, the import command will
automatically generate embeddings using the configured embedder. This requires
the embedding model to be available (it is auto-downloaded on first use).

If the collection already exists, documents are appended to it.
Use --global/-g to import into the global collection instead of the name in the
file header. With --dir, all files are appended to the global collection.

Use --agent to import memories from another agent's memory system. Agent imports
append new Mnemoteca documents and do not modify source agent memory files.

Examples:
  mnemoteca import my-project.jsonl                # import into original collection name
  mnemoteca import memories.jsonl --global         # import into the global collection
  mnemoteca import my-project.jsonl --name other    # override collection name
  mnemoteca import --dir ./backups/                 # import all .jsonl files from directory
  mnemoteca import --agent claude --dry-run         # preview Claude Code memories
  mnemoteca import --agent claude                   # import Claude Code memories`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		nameFlag, _ := cmd.Flags().GetString("name")
		dirFlag, _ := cmd.Flags().GetString("dir")
		agentFlag, _ := cmd.Flags().GetString("agent")
		globalFlag, _ := cmd.Flags().GetBool("global")
		dryRunFlag, _ := cmd.Flags().GetBool("dry-run")
		includeUserFlag, _ := cmd.Flags().GetBool("include-user")
		pathFlags, _ := cmd.Flags().GetStringSlice("path")

		if agentFlag != "" {
			if len(args) > 0 {
				return fmt.Errorf("cannot use --agent with a file argument; use --path for agent-specific source paths")
			}
			if dirFlag != "" {
				return fmt.Errorf("cannot use --agent with --dir")
			}
			return importAgent(cmd, agentFlag, importAgentOptions{
				Name:        nameFlag,
				Global:      globalFlag,
				DryRun:      dryRunFlag,
				IncludeUser: includeUserFlag,
				Paths:       pathFlags,
			})
		}

		if dryRunFlag || includeUserFlag || hasNonEmptyPath(pathFlags) {
			return fmt.Errorf("--dry-run, --include-user, and --path require --agent")
		}

		if dirFlag != "" && len(args) > 0 {
			return fmt.Errorf("cannot use --dir with a file argument")
		}
		if dirFlag != "" && nameFlag != "" {
			return fmt.Errorf("cannot use --dir with --name (each file uses its own collection name)")
		}
		if dirFlag == "" && len(args) == 0 {
			return fmt.Errorf("specify a file to import or use --dir")
		}

		if globalFlag {
			var err error
			nameFlag, err = resolveCollectionName(nameFlag, true)
			if err != nil {
				return err
			}
		}

		// Ensure vector table exists.
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}

		database, err := openDB()
		if err != nil {
			return err
		}
		defer database.Close() //nolint:errcheck

		vectorDimension := cfg.Embedding.Dimensions
		if dirFlag != "" {
			if inferredDimension, err := inferImportDirVectorDimension(dirFlag); err != nil {
				return err
			} else if inferredDimension > 0 {
				vectorDimension = inferredDimension
			}
		} else {
			if inferredDimension, err := inferImportFileVectorDimension(args[0]); err != nil {
				return err
			} else if inferredDimension > 0 {
				vectorDimension = inferredDimension
			}
		}

		if cfg.Embedding.Enabled {
			if err := database.EnsureVectorTable(vectorDimension); err != nil {
				return fmt.Errorf("ensuring vector table: %w", err)
			}
		}

		// Create a lazy embedder that initializes ONNX Runtime and loads the
		// model only when a document without a vector is encountered.
		var (
			embedOnce   sync.Once
			embedder    embedding.Embedder
			embedderErr error
		)
		var lazyEmbedFn backup.EmbedFunc
		if cfg.Embedding.Enabled {
			lazyEmbedFn = func(content string) ([]float32, error) {
				embedOnce.Do(func() {
					embedder, _, embedderErr = openEmbedder(context.Background())
				})
				if embedderErr != nil {
					return nil, embedderErr
				}
				return embedder.EmbedDocument(content)
			}
		}
		// Schedule cleanup of embedder if it was initialized.
		defer func() {
			if embedder != nil {
				embedder.Close() //nolint:errcheck
			}
		}()

		allowMissingVectors := !cfg.Embedding.Enabled
		if dirFlag != "" {
			return importDir(cmd, database, dirFlag, nameFlag, lazyEmbedFn, allowMissingVectors)
		}

		return importFile(cmd, database, args[0], nameFlag, lazyEmbedFn, allowMissingVectors)
	},
}

func inferImportFileVectorDimension(filePath string) (int, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return 0, fmt.Errorf("opening file %s: %w", filePath, err)
	}
	defer f.Close() //nolint:errcheck

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 1024*1024), 10*1024*1024)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return 0, fmt.Errorf("reading header from %s: %w", filePath, err)
		}
		return 0, fmt.Errorf("empty import file %s", filePath)
	}

	lineNumber := 1
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var doc backup.DocRecord
		if err := json.Unmarshal([]byte(line), &doc); err != nil {
			return 0, fmt.Errorf("parsing document at %s:%d: %w", filePath, lineNumber, err)
		}
		if len(doc.Vector) > 0 {
			return len(doc.Vector), nil
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, fmt.Errorf("reading %s: %w", filePath, err)
	}
	return 0, nil
}

func inferImportDirVectorDimension(dirPath string) (int, error) {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return 0, fmt.Errorf("reading directory %s: %w", dirPath, err)
	}

	dimension := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".jsonl") {
			continue
		}
		filePath := filepath.Join(dirPath, e.Name())
		fileDimension, err := inferImportFileVectorDimension(filePath)
		if err != nil {
			return 0, err
		}
		if fileDimension == 0 {
			continue
		}
		if dimension == 0 {
			dimension = fileDimension
			continue
		}
		if fileDimension != dimension {
			return 0, fmt.Errorf("import directory contains mixed vector dimensions: %s has %d, expected %d", filePath, fileDimension, dimension)
		}
	}

	return dimension, nil
}

// importFile imports a single JSONL file into the database.
func importFile(cmd *cobra.Command, database *db.DB, filePath, overrideName string, embedFn backup.EmbedFunc, allowMissingVectors bool) error {
	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("opening file %s: %w", filePath, err)
	}
	defer f.Close() //nolint:errcheck

	header, count, err := backup.ImportCollectionWithOptions(f, database, backup.ImportCollectionOptions{
		OverrideName:        overrideName,
		EmbedFn:             embedFn,
		AllowMissingVectors: allowMissingVectors,
	})
	if err != nil {
		return err
	}

	collectionName := overrideName
	if collectionName == "" && header != nil {
		collectionName = header.Collection
	}

	cmd.Printf("Imported %d documents into %q from %s\n", count, collectionName, filePath)
	return nil
}

// importDir imports all .jsonl files from a directory.
func importDir(cmd *cobra.Command, database *db.DB, dirPath, overrideName string, embedFn backup.EmbedFunc, allowMissingVectors bool) error {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return fmt.Errorf("reading directory %s: %w", dirPath, err)
	}

	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".jsonl") {
			files = append(files, filepath.Join(dirPath, e.Name()))
		}
	}

	if len(files) == 0 {
		cmd.Println("No .jsonl files found in directory.")
		return nil
	}

	var totalImported int64
	for _, filePath := range files {
		f, err := os.Open(filePath)
		if err != nil {
			return fmt.Errorf("opening file %s: %w", filePath, err)
		}

		header, count, err := backup.ImportCollectionWithOptions(f, database, backup.ImportCollectionOptions{
			OverrideName:        overrideName,
			EmbedFn:             embedFn,
			AllowMissingVectors: allowMissingVectors,
		})
		f.Close() //nolint:errcheck

		if err != nil {
			return fmt.Errorf("importing %s: %w", filePath, err)
		}

		collectionName := overrideName
		if collectionName == "" && header != nil {
			collectionName = header.Collection
		}
		cmd.Printf("Imported %d documents into %q from %s\n", count, collectionName, filePath)
		totalImported += count
	}

	cmd.Printf("\nDone. Imported %d files (%d documents total).\n", len(files), totalImported)
	return nil
}

func init() {
	importCmd.Flags().StringP("name", "n", "", "override collection name")
	importCmd.Flags().StringP("dir", "d", "", "import all .jsonl files from directory")
	importCmd.Flags().String("agent", "", "import memories from an agent memory system (supported: claude)")
	importCmd.Flags().BoolP("global", "g", false, "import into the global collection")
	importCmd.Flags().Bool("dry-run", false, "preview an agent import without writing to Mnemoteca")
	importCmd.Flags().Bool("include-user", false, "include user-level memories for agent imports")
	importCmd.Flags().StringSlice("path", nil, "specific agent memory file or directory to import (repeatable)")
	rootCmd.AddCommand(importCmd)
}

type importAgentOptions struct {
	Name        string
	Global      bool
	DryRun      bool
	IncludeUser bool
	Paths       []string
}

func importAgent(cmd *cobra.Command, agent string, opts importAgentOptions) error {
	switch strings.ToLower(agent) {
	case "claude", "claude-code":
		return importClaudeAgent(cmd, opts)
	default:
		return fmt.Errorf("unsupported import agent %q (supported: claude)", agent)
	}
}

func hasNonEmptyPath(paths []string) bool {
	for _, path := range paths {
		if strings.TrimSpace(path) != "" {
			return true
		}
	}
	return false
}
