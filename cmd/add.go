package cmd

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/RunWield/mnemoteca/internal/chunker"
	"github.com/RunWield/mnemoteca/internal/config"
	"github.com/spf13/cobra"
)

// addCmd stores a document in the specified collection.
var addCmd = &cobra.Command{
	Use:   "add [text]",
	Short: "Add a document to a collection",
	Long: `Store a document in the specified collection.

Text can be provided as a positional argument, read from a file with --file,
or piped via stdin with --stdin.

The document is embedded using the configured ONNX model and stored alongside
its vector representation for semantic search.

Named collections must already exist (use 'mnemoteca init' first).
The global collection is created automatically on first --global use.
If --name is not provided, the current directory name is used.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		nameFlag, _ := cmd.Flags().GetString("name")
		globalFlag, _ := cmd.Flags().GetBool("global")
		fileFlag, _ := cmd.Flags().GetString("file")
		stdinFlag, _ := cmd.Flags().GetBool("stdin")
		tagsFlag, _ := cmd.Flags().GetStringSlice("tag")

		// Prepare metadata from tags
		var metadataJSON *string
		if len(tagsFlag) > 0 {
			metadataMap := map[string]interface{}{"tags": tagsFlag}
			b, err := json.Marshal(metadataMap)
			if err != nil {
				return fmt.Errorf("encoding tags: %w", err)
			}
			s := string(b)
			metadataJSON = &s
		}

		// Determine the content to store.
		var rawContent string

		switch {
		case fileFlag != "":
			data, err := os.ReadFile(fileFlag)
			if err != nil {
				return fmt.Errorf("reading file %s: %w", fileFlag, err)
			}
			rawContent = strings.TrimSpace(string(data))

		case stdinFlag:
			var lines []string
			scanner := bufio.NewScanner(os.Stdin)
			for scanner.Scan() {
				lines = append(lines, scanner.Text())
			}
			if err := scanner.Err(); err != nil {
				return fmt.Errorf("reading stdin: %w", err)
			}
			rawContent = strings.TrimSpace(strings.Join(lines, "\n"))

		case len(args) > 0:
			rawContent = strings.TrimSpace(strings.Join(args, " "))

		default:
			return fmt.Errorf("no content provided; pass text as argument, use --file, or use --stdin")
		}

		if rawContent == "" {
			return fmt.Errorf("content is empty")
		}

		// Split content into chunks if it came from file or stdin.
		var chunks []string
		if fileFlag != "" || stdinFlag {
			isMarkdown := false
			if fileFlag != "" && strings.HasSuffix(strings.ToLower(fileFlag), ".md") {
				isMarkdown = true
			} else if strings.HasPrefix(strings.TrimSpace(rawContent), "#") {
				isMarkdown = true
			}

			if isMarkdown {
				semanticChunks := chunker.ChunkDocument([]byte(rawContent), 2000)
				for _, sc := range semanticChunks {
					chunks = append(chunks, sc.Content)
				}
			} else {
				// Basic chunking: split by double newlines (paragraphs)
				parts := strings.Split(rawContent, "\n\n")
				for _, p := range parts {
					p = strings.TrimSpace(p)
					if p != "" {
						// If a chunk is still very large, further split by single newlines.
						if len(p) > 2000 {
							lines := strings.Split(p, "\n")
							var currentChunk strings.Builder
							for _, line := range lines {
								line = strings.TrimSpace(line)
								if line == "" {
									continue
								}
								if currentChunk.Len()+len(line) > 2000 && currentChunk.Len() > 0 {
									chunks = append(chunks, currentChunk.String())
									currentChunk.Reset()
								}
								if currentChunk.Len() > 0 {
									currentChunk.WriteString(" ")
								}
								currentChunk.WriteString(line)
							}
							if currentChunk.Len() > 0 {
								chunks = append(chunks, currentChunk.String())
							}
						} else {
							chunks = append(chunks, p)
						}
					}
				}
			}
		} else {
			chunks = []string{rawContent}
		}

		if len(chunks) == 0 {
			return fmt.Errorf("no valid content after chunking")
		}

		// Resolve collection.
		collectionName, err := resolveCollectionName(nameFlag, globalFlag)
		if err != nil {
			return err
		}

		// Load config (needed for embedder and vector table dimensions).
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}

		database, err := openDB()
		if err != nil {
			return err
		}
		defer database.Close() //nolint:errcheck

		collection, err := getSelectedCollection(database, collectionName, globalFlag)
		if err != nil {
			return err
		}

		if !cfg.Embedding.Enabled {
			for i, chunk := range chunks {
				doc, err := database.InsertDocument(collection.ID, chunk, metadataJSON)
				if err != nil {
					return fmt.Errorf("adding document chunk %d: %w", i+1, err)
				}
				preview := chunk
				if len(preview) > 80 {
					preview = strings.ReplaceAll(preview[:80], "\n", " ") + "..."
				}
				cmd.Printf("Added document %d to collection %q (FTS-only)\n", doc.ID, collectionName)
				cmd.Printf("  %s\n", preview)
			}
			return nil
		}

		// Ensure the vector table exists with the configured embedding dimensions.
		if err := database.EnsureVectorTable(cfg.Embedding.Dimensions); err != nil {
			return fmt.Errorf("ensuring vector table: %w", err)
		}

		// Initialize the embedder to generate a vector for this document.
		embedder, _, err := openEmbedder(cmd.Context())
		if err != nil {
			return fmt.Errorf("loading embedding model: %w", err)
		}
		defer embedder.Close() //nolint:errcheck

		for i, chunk := range chunks {
			// Generate the document embedding using the document prefix.
			vec, err := embedder.EmbedDocument(chunk)
			if err != nil {
				return fmt.Errorf("embedding document chunk %d: %w", i+1, err)
			}

			// Insert the document and its vector atomically.
			doc, err := database.InsertDocumentWithVector(collection.ID, chunk, metadataJSON, vec)
			if err != nil {
				return fmt.Errorf("adding document chunk %d: %w", i+1, err)
			}

			// Show a preview: first 80 characters.
			preview := chunk
			if len(preview) > 80 {
				preview = strings.ReplaceAll(preview[:80], "\n", " ") + "..."
			}

			cmd.Printf("Added document %d to collection %q (embedded %d dims)\n",
				doc.ID, collectionName, len(vec))
			cmd.Printf("  %s\n", preview)
		}

		return nil
	},
}

func init() {
	addCmd.Flags().StringP("name", "n", "", "collection name (defaults to current directory name)")
	addCmd.Flags().BoolP("global", "g", false, "use the global collection")
	addCmd.Flags().String("file", "", "read content from a file")
	addCmd.Flags().Bool("stdin", false, "read content from stdin")
	addCmd.Flags().StringSliceP("tag", "t", nil, "add one or more tags to the document (e.g. -t core -t ux)")
	rootCmd.AddCommand(addCmd)
}
