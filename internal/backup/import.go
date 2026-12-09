package backup

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"

	"github.com/RunWield/mnemoteca/internal/db"
)

// EmbedFunc generates an embedding vector for the given content.
// If nil, auto-embedding is disabled and documents without vectors will cause an error.
type EmbedFunc func(content string) ([]float32, error)

// batchSize is the number of documents to insert per transaction.
const batchSize = 500

// ImportCollectionOptions configures JSONL collection import behavior.
type ImportCollectionOptions struct {
	OverrideName        string
	EmbedFn             EmbedFunc
	AllowMissingVectors bool
	SkipVectors         bool
}

// ImportCollection reads a JSONL file and inserts documents into the database.
// If overrideName is non-empty, it is used instead of the collection name from
// the file header. Creates the collection if it doesn't exist.
// If embedFn is provided, documents without vectors will be auto-embedded;
// otherwise documents without vectors cause an error.
// Returns the header and the number of imported documents.
func ImportCollection(r io.Reader, database *db.DB, overrideName string, embedFn EmbedFunc) (*Header, int64, error) {
	return ImportCollectionWithOptions(r, database, ImportCollectionOptions{
		OverrideName: overrideName,
		EmbedFn:      embedFn,
	})
}

// ImportCollectionWithOptions reads a JSONL file and inserts documents into the database.
func ImportCollectionWithOptions(r io.Reader, database *db.DB, opts ImportCollectionOptions) (*Header, int64, error) {
	scanner := bufio.NewScanner(r)

	// Increase scanner buffer for potentially large lines (vectors can be big).
	scanner.Buffer(make([]byte, 0, 1024*1024), 10*1024*1024)

	// Read header line.
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return nil, 0, fmt.Errorf("reading header: %w", err)
		}
		return nil, 0, fmt.Errorf("empty file: no header line")
	}

	var header Header
	if err := json.Unmarshal(scanner.Bytes(), &header); err != nil {
		return nil, 0, fmt.Errorf("parsing header: %w", err)
	}
	if header.Version != FormatVersion {
		return nil, 0, fmt.Errorf("unsupported format version %d (expected %d)", header.Version, FormatVersion)
	}

	// Determine collection name.
	collectionName := header.Collection
	if opts.OverrideName != "" {
		collectionName = opts.OverrideName
	}
	if collectionName == "" {
		return nil, 0, fmt.Errorf("no collection name in header and no override provided")
	}

	collection, _, err := database.GetOrCreateCollection(collectionName)
	if err != nil {
		return nil, 0, fmt.Errorf("getting or creating collection %q: %w", collectionName, err)
	}

	// Stream and insert documents in batches.
	var imported int64
	var batch []DocRecord

	for scanner.Scan() {
		var doc DocRecord
		if err := json.Unmarshal(scanner.Bytes(), &doc); err != nil {
			return &header, imported, fmt.Errorf("parsing document at line %d: %w", imported+2, err)
		}

		if opts.SkipVectors {
			doc.Vector = nil
		} else if len(doc.Vector) == 0 && opts.EmbedFn != nil {
			// Auto-embed if vector is missing and embedder is available.
			vec, err := opts.EmbedFn(doc.Content)
			if err != nil {
				return &header, imported, fmt.Errorf("embedding document at line %d: %w", imported+2, err)
			}
			doc.Vector = vec
		}

		batch = append(batch, doc)

		if len(batch) >= batchSize {
			n, err := insertBatch(database, collection.ID, batch, opts.AllowMissingVectors)
			imported += n
			if err != nil {
				return &header, imported, err
			}
			batch = batch[:0]
		}
	}
	if err := scanner.Err(); err != nil {
		return &header, imported, fmt.Errorf("reading file: %w", err)
	}

	// Flush remaining batch.
	if len(batch) > 0 {
		n, err := insertBatch(database, collection.ID, batch, opts.AllowMissingVectors)
		imported += n
		if err != nil {
			return &header, imported, err
		}
	}

	return &header, imported, nil
}

// insertBatch inserts a batch of documents into the database.
func insertBatch(database *db.DB, collectionID int64, docs []DocRecord, allowMissingVectors bool) (int64, error) {
	var inserted int64
	for i, doc := range docs {
		if len(doc.Vector) == 0 {
			if !allowMissingVectors {
				return inserted, fmt.Errorf("document %d in batch has no embedding and no embedder was provided", i+1)
			}
			if _, err := database.InsertDocument(collectionID, doc.Content, doc.Metadata); err != nil {
				return inserted, fmt.Errorf("inserting document %d in batch: %w", i+1, err)
			}
			inserted++
			continue
		}
		_, err := database.InsertDocumentWithVector(collectionID, doc.Content, doc.Metadata, doc.Vector)
		if err != nil {
			return inserted, fmt.Errorf("inserting document %d in batch: %w", i+1, err)
		}
		inserted++
	}
	return inserted, nil
}
