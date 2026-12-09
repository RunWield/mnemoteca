package setup

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/RunWield/mnemoteca/internal/config"
)

func TestReady_EmptyDir(t *testing.T) {
	tmpDir := t.TempDir()
	status := Check(tmpDir, testConfig(tmpDir))

	if status.Ready() {
		t.Error("Expected an empty directory to not be ready")
	}
}

func TestModelReady(t *testing.T) {
	tmpDir := t.TempDir()

	// Check false when missing files
	if modelReady(tmpDir, EmbeddingModel) {
		t.Error("Expected model not to be ready when missing files")
	}

	// Create all required files
	modelDir := filepath.Join(tmpDir, "models", EmbeddingModel.LocalDir)
	for file := range EmbeddingModel.Files {
		path := filepath.Join(modelDir, file)
		_ = os.MkdirAll(filepath.Dir(path), 0755)
		_ = os.WriteFile(path, []byte("dummy content"), 0644)
	}

	if !modelReady(tmpDir, EmbeddingModel) {
		t.Error("Expected model to be ready after files are created")
	}
}

func TestCheck(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := testConfig(tmpDir)
	cfg.Reranker.Enabled = true

	status := Check(tmpDir, cfg)
	if status.OnnxRuntimeInstalled || status.EmbeddingModelReady || status.RerankerModelReady {
		t.Error("Expected all components to be missing in empty directory")
	}

	// Create onnxruntime
	libPath := filepath.Join(tmpDir, "lib", onnxRuntimeLibName())
	_ = os.MkdirAll(filepath.Dir(libPath), 0755)
	_ = os.WriteFile(libPath, []byte("fake dylib"), 0644)

	status = Check(tmpDir, cfg)
	if !status.OnnxRuntimeInstalled {
		t.Error("Expected ONNX runtime to be marked as installed")
	}
}

func TestCheck_CustomRerankerDisabled(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := testConfig(tmpDir)
	cfg.Reranker.Enabled = false

	status := Check(tmpDir, cfg)
	if status.RerankerEnabled {
		t.Error("Expected disabled reranker status to report RerankerEnabled=false")
	}
	if !status.RerankerModelReady {
		t.Error("Expected disabled reranker to be marked ready")
	}
}

func testConfig(dataDir string) *config.Config {
	cfg := config.DefaultConfig()
	cfg.Embedding.ModelPath = filepath.Join(dataDir, "models", EmbeddingModel.LocalDir)
	cfg.Reranker.ModelPath = filepath.Join(dataDir, "models", RerankerModel.LocalDir)
	cfg.OnnxRuntimeLib = filepath.Join(dataDir, "lib", onnxRuntimeLibName())
	return cfg
}

func TestCheck_DefaultJinaRequiresExternalWeights(t *testing.T) {
	dataDir := t.TempDir()
	cfg := testConfig(dataDir)
	if filepath.Base(config.DefaultConfig().Embedding.ModelPath) != EmbeddingModel.LocalDir {
		t.Fatal("default model and setup download disagree")
	}
	for _, file := range []string{cfg.Embedding.OnnxFile, "tokenizer.json", "config.json"} {
		path := filepath.Join(cfg.Embedding.ModelPath, file)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("fixture"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	status := Check(dataDir, cfg)
	if status.EmbeddingModelReady || !status.EmbeddingAutoInstall {
		t.Fatalf("missing external weights should trigger auto-install: %+v", status)
	}
	weights := "onnx/model.onnx_data"
	if _, ok := EmbeddingModel.Files[weights]; !ok {
		t.Fatal("external weights missing from download manifest")
	}
	if err := os.WriteFile(filepath.Join(cfg.Embedding.ModelPath, weights), []byte("weights"), 0644); err != nil {
		t.Fatal(err)
	}
	status = Check(dataDir, cfg)
	if !status.EmbeddingModelReady || !status.RerankerModelReady || status.RerankerEnabled {
		t.Fatalf("default Jina should be ready without a reranker: %+v", status)
	}
}

func TestCheck_FTSOnlyNeedsNoModelsOrONNX(t *testing.T) {
	for _, tc := range []struct {
		emb  bool
		rer  bool
		want bool
	}{
		{false, false, false},
		{true, false, true},
		{false, true, true},
		{true, true, true},
	} {
		if got := (Status{EmbeddingEnabled: tc.emb, RerankerEnabled: tc.rer}).NeedsONNX(); got != tc.want {
			t.Fatalf("NeedsONNX(%v, %v) = %v, want %v", tc.emb, tc.rer, got, tc.want)
		}
	}

	dataDir := t.TempDir()
	libPath := filepath.Join(dataDir, "lib", onnxRuntimeLibName())
	if err := os.MkdirAll(filepath.Dir(libPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(libPath, []byte("fake"), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := testConfig(dataDir)
	cfg.Embedding.Enabled = false
	cfg.Reranker.Enabled = false

	status := Check(dataDir, cfg)
	if status.NeedsONNX() {
		t.Fatalf("expected NeedsONNX() to be false in FTS-only mode: %+v", status)
	}
	if !status.Ready() || status.OnnxRuntimeInstalled || !status.EmbeddingModelReady || status.EmbeddingAutoInstall || !status.RerankerModelReady {
		t.Fatalf("expected FTS-only Check() to ignore pre-existing ONNX and report Ready(): %+v", status)
	}

	emptyDir := t.TempDir()
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Run(cancelledCtx, emptyDir, cfg, nil); err != nil {
		t.Fatalf("Run() with cancelled context error = %v", err)
	}
	if err := EnsureReady(cancelledCtx, emptyDir, cfg, nil); err != nil {
		t.Fatalf("EnsureReady() with cancelled context error = %v", err)
	}
	if entries, err := os.ReadDir(emptyDir); err != nil || len(entries) != 0 {
		t.Fatalf("expected empty dataDir after FTS-only Run/EnsureReady, got entries=%v err=%v", entries, err)
	}
}
