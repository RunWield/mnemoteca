package config

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg == nil {
		t.Fatal("DefaultConfig() returned nil")
	}

	if cfg.Embedding.Dimensions != 768 {
		t.Errorf("expected dimensions 768, got %d", cfg.Embedding.Dimensions)
	}
	if cfg.Search.TopK != 10 {
		t.Errorf("expected TopK 10, got %d", cfg.Search.TopK)
	}
	if cfg.Search.Fusion != "vector-bm25" {
		t.Errorf("expected Fusion vector-bm25, got %q", cfg.Search.Fusion)
	}
	if cfg.Search.BM25Weight != 0.10 {
		t.Errorf("expected BM25Weight 0.10, got %f", cfg.Search.BM25Weight)
	}
	if cfg.DBPath == "" {
		t.Error("expected DBPath to be set")
	}
}

func TestGetEnvOrDefault(t *testing.T) {
	key := "TEST_ENV_KEY"
	fallback := "fallback_value"

	// 1. Not set
	os.Unsetenv(key) //nolint:errcheck
	val := getEnvOrDefault(key, fallback)
	if val != fallback {
		t.Errorf("expected fallback %q, got %q", fallback, val)
	}

	// 2. Set
	expected := "env_value"
	os.Setenv(key, expected) //nolint:errcheck
	defer os.Unsetenv(key)   //nolint:errcheck

	val = getEnvOrDefault(key, fallback)
	if val != expected {
		t.Errorf("expected %q, got %q", expected, val)
	}
}

func TestLoad(t *testing.T) {
	t.Setenv(envConfigPath, "")
	t.Setenv(envConfigPathAlt, "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if cfg == nil {
		t.Fatal("Load() returned nil")
	}
}

func TestLoad_ConfigFile(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	modelPath := filepath.Join(tmpDir, "models", "custom-embed")
	rerankerPath := filepath.Join(tmpDir, "models", "custom-reranker")
	dbPath := filepath.Join(tmpDir, "custom.db")

	yaml := `
db_path: "$TEST_DB_DIR/custom.db"
embedding:
  model_path: "$TEST_MODEL_DIR/models/custom-embed"
  dimensions: 768
  max_seq_length: 8192
  pooling: mean
  query_prefix: "query: "
  document_prefix: "passage: "
  onnx_input_names: ["input_ids", "attention_mask"]
  onnx_output_names: ["last_hidden_state"]
reranker:
  model_path: "$TEST_MODEL_DIR/models/custom-reranker"
  enabled: false
search:
  rerank_candidates: 25
`
	if err := os.WriteFile(configPath, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv(envConfigPath, configPath)
	t.Setenv(envConfigPathAlt, "")
	t.Setenv("TEST_DB_DIR", tmpDir)
	t.Setenv("TEST_MODEL_DIR", tmpDir)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	if filepath.Clean(cfg.DBPath) != dbPath {
		t.Errorf("expected DBPath %q, got %q", dbPath, cfg.DBPath)
	}
	if filepath.Clean(cfg.Embedding.ModelPath) != modelPath {
		t.Errorf("expected embedding model path %q, got %q", modelPath, cfg.Embedding.ModelPath)
	}
	if cfg.Embedding.Dimensions != 768 {
		t.Errorf("expected dimensions 768, got %d", cfg.Embedding.Dimensions)
	}
	if cfg.Embedding.MaxSeqLength != 8192 {
		t.Errorf("expected max_seq_length 8192, got %d", cfg.Embedding.MaxSeqLength)
	}
	if cfg.Embedding.Pooling != PoolingMean {
		t.Errorf("expected pooling mean, got %q", cfg.Embedding.Pooling)
	}
	if cfg.Embedding.QueryPrefix != "query: " {
		t.Errorf("expected query prefix override, got %q", cfg.Embedding.QueryPrefix)
	}
	if cfg.Embedding.DocumentPrefix != "passage: " {
		t.Errorf("expected document prefix override, got %q", cfg.Embedding.DocumentPrefix)
	}
	if filepath.Clean(cfg.Reranker.ModelPath) != rerankerPath {
		t.Errorf("expected reranker model path %q, got %q", rerankerPath, cfg.Reranker.ModelPath)
	}
	if cfg.Reranker.Enabled {
		t.Error("expected reranker to be disabled")
	}
	if cfg.Search.ReRankCandidates != 25 {
		t.Errorf("expected rerank candidates 25, got %d", cfg.Search.ReRankCandidates)
	}
	if cfg.Search.TopK != 10 {
		t.Errorf("expected omitted top_k to keep default 10, got %d", cfg.Search.TopK)
	}
	if cfg.Search.Fusion != "vector-bm25" {
		t.Errorf("expected omitted fusion to keep default vector-bm25, got %q", cfg.Search.Fusion)
	}
	if cfg.Search.BM25Weight != 0.10 {
		t.Errorf("expected omitted bm25_weight to keep default 0.10, got %f", cfg.Search.BM25Weight)
	}
}

func TestLoad_ExplicitMissingConfigReturnsError(t *testing.T) {
	t.Setenv(envConfigPath, filepath.Join(t.TempDir(), "missing.yaml"))
	t.Setenv(envConfigPathAlt, "")

	if _, err := Load(); err == nil {
		t.Fatal("expected explicit missing config to return an error")
	}
}

func TestLoad_DBEnvOverridesConfigFile(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	configDBPath := filepath.Join(tmpDir, "config.db")
	envDBPath := filepath.Join(tmpDir, "env.db")

	if err := os.WriteFile(configPath, []byte("db_path: "+configDBPath+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv(envConfigPath, configPath)
	t.Setenv(envConfigPathAlt, "")
	t.Setenv("MNEMOTECA_DB_PATH", envDBPath)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if cfg.DBPath != envDBPath {
		t.Errorf("expected MNEMOTECA_DB_PATH to override config file, got %q", cfg.DBPath)
	}
}

func TestDataDir(t *testing.T) {
	dir := DataDir()
	if dir == "" {
		t.Error("DataDir() returned empty string")
	}
}

func TestIsDir(t *testing.T) {
	// Create a temp dir
	tmpDir := t.TempDir()

	if !isDir(tmpDir) {
		t.Errorf("isDir(%q) returned false, expected true", tmpDir)
	}

	// Test non-existent dir
	if isDir(filepath.Join(tmpDir, "does-not-exist")) {
		t.Error("isDir() returned true for non-existent directory")
	}

	// Test file (not dir)
	tmpFile := filepath.Join(tmpDir, "file.txt")
	if err := os.WriteFile(tmpFile, []byte("test"), 0644); err != nil {
		t.Fatal(err)
	}
	if isDir(tmpFile) {
		t.Errorf("isDir(%q) returned true for a file", tmpFile)
	}
}

func TestFindONNXRuntimeLib(t *testing.T) {
	tmpDir := t.TempDir()

	// Test with explicit env var
	envKey := "ONNXRUNTIME_SHARED_LIBRARY_PATH"
	expectedEnvPath := filepath.Join(tmpDir, "env-libonnxruntime.so")
	os.Setenv(envKey, expectedEnvPath) //nolint:errcheck
	defer os.Unsetenv(envKey)          //nolint:errcheck

	path := findONNXRuntimeLib(tmpDir)
	if path != expectedEnvPath {
		t.Errorf("expected path from env var %q, got %q", expectedEnvPath, path)
	}
	os.Unsetenv(envKey) //nolint:errcheck

	// Test finding in dataDir/lib
	libDir := filepath.Join(tmpDir, "lib")
	_ = os.MkdirAll(libDir, 0755)

	var libName string
	switch runtime.GOOS {
	case "darwin":
		libName = "libonnxruntime.dylib"
	case "windows":
		libName = "onnxruntime.dll"
	default:
		libName = "libonnxruntime.so"
	}

	expectedLibPath := filepath.Join(libDir, libName)
	_ = os.WriteFile(expectedLibPath, []byte("dummy lib"), 0755)

	path = findONNXRuntimeLib(tmpDir)
	if path != expectedLibPath {
		t.Errorf("expected path %q, got %q", expectedLibPath, path)
	}

	// Test fallback (empty string)
	emptyDir := t.TempDir()
	path = findONNXRuntimeLib(emptyDir)
	if path != "" {
		t.Errorf("expected empty string when not found, got %q", path)
	}
}

func TestFindONNXRuntimeLib_Windows(t *testing.T) {
	tmpDir := t.TempDir()
	libDir := filepath.Join(tmpDir, "lib")
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatal(err)
	}

	expectedLibPath := filepath.Join(libDir, "onnxruntime.dll")
	if err := os.WriteFile(expectedLibPath, []byte("dummy dll"), 0o755); err != nil {
		t.Fatal(err)
	}

	path := findONNXRuntimeLibForOS(tmpDir, "windows")
	if path != expectedLibPath {
		t.Errorf("expected path %q, got %q", expectedLibPath, path)
	}
}

func TestFindModelsDir(t *testing.T) {
	tmpDir := t.TempDir()
	modelsDir := filepath.Join(tmpDir, "models")

	// 1. Not exists yet -> should return dataDir/models anyway as fallback
	path := findModelsDir(tmpDir)
	if path != modelsDir {
		t.Errorf("expected fallback path %q, got %q", modelsDir, path)
	}

	// 2. Create the dir -> should return it
	_ = os.MkdirAll(modelsDir, 0755)
	path = findModelsDir(tmpDir)
	if path != modelsDir {
		t.Errorf("expected path %q, got %q", modelsDir, path)
	}
}

func TestDefaultDataDir(t *testing.T) {
	// Test XDG_DATA_HOME
	expectedXDG := "/tmp/test-xdg"
	os.Setenv("XDG_DATA_HOME", expectedXDG) //nolint:errcheck
	defer os.Unsetenv("XDG_DATA_HOME")      //nolint:errcheck

	path := defaultDataDirForOS("linux")
	expectedPath := filepath.Join(expectedXDG, "mnemoteca")
	if path != expectedPath {
		t.Errorf("expected path %q, got %q", expectedPath, path)
	}

	// Test home dir fallback
	os.Unsetenv("XDG_DATA_HOME") //nolint:errcheck

	// Assuming HOME is set in test environment
	path = defaultDataDirForOS("linux")
	if path == "" {
		t.Error("expected non-empty path from defaultDataDir")
	}
}

func TestDefaultDataDir_Windows(t *testing.T) {
	localAppData := filepath.Join(t.TempDir(), "LocalAppData")
	appData := filepath.Join(t.TempDir(), "AppData")

	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "xdg"))
	t.Setenv("LOCALAPPDATA", localAppData)
	t.Setenv("APPDATA", appData)

	path := defaultDataDirForOS("windows")
	expectedPath := filepath.Join(localAppData, "mnemoteca")
	if path != expectedPath {
		t.Errorf("expected LOCALAPPDATA path %q, got %q", expectedPath, path)
	}

	t.Setenv("LOCALAPPDATA", "")
	path = defaultDataDirForOS("windows")
	expectedPath = filepath.Join(appData, "mnemoteca")
	if path != expectedPath {
		t.Errorf("expected APPDATA fallback path %q, got %q", expectedPath, path)
	}
}

func TestConfigPathUsesMnemotecaEnvironmentPrecedence(t *testing.T) {
	primary := filepath.Join(t.TempDir(), "primary.yaml")
	secondary := filepath.Join(t.TempDir(), "secondary.yaml")

	t.Setenv(envConfigPath, primary)
	t.Setenv(envConfigPathAlt, secondary)

	got, explicit := ConfigPath()
	if !explicit {
		t.Fatal("expected explicit config path")
	}
	if got != primary {
		t.Fatalf("ConfigPath() = %q, want %q", got, primary)
	}
}

func TestConfigPathIgnoresLegacyMnemosyneEnvironment(t *testing.T) {
	home := t.TempDir()
	legacyConfig := filepath.Join(t.TempDir(), "legacy.yaml")

	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv(envConfigPath, "")
	t.Setenv(envConfigPathAlt, "")
	t.Setenv("MNEMOSYNE_CONFIG", legacyConfig)
	t.Setenv("MNEMOSYNE_CONFIG_PATH", legacyConfig)

	got, explicit := ConfigPath()
	if explicit {
		t.Fatalf("legacy config variables must not make ConfigPath explicit; got %q", got)
	}
	want := filepath.Join(home, ".config", "mnemoteca", "config.yaml")
	if got != want {
		t.Fatalf("ConfigPath() = %q, want %q", got, want)
	}
}

func TestLoadIgnoresLegacyMnemosyneEnvironment(t *testing.T) {
	home := t.TempDir()
	dataHome := t.TempDir()
	legacyConfig := filepath.Join(t.TempDir(), "legacy.yaml")
	legacyDB := filepath.Join(t.TempDir(), "legacy.db")
	legacyConfigDB := filepath.Join(t.TempDir(), "legacy-config.db")
	if err := os.WriteFile(legacyConfig, []byte("db_path: "+legacyConfigDB+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("LOCALAPPDATA", dataHome)
	t.Setenv(envConfigPath, "")
	t.Setenv(envConfigPathAlt, "")
	t.Setenv("MNEMOSYNE_CONFIG", legacyConfig)
	t.Setenv("MNEMOSYNE_CONFIG_PATH", legacyConfig)
	t.Setenv("MNEMOSYNE_DB_PATH", legacyDB)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	want := filepath.Join(dataHome, "mnemoteca", "mnemoteca.db")
	if cfg.DBPath != want {
		t.Fatalf("DBPath = %q, want %q", cfg.DBPath, want)
	}
}

func TestLoadUsesMnemotecaDBPathAfterConfigFile(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	configDBPath := filepath.Join(tmpDir, "config.db")
	envDBPath := filepath.Join(tmpDir, "env.db")
	if err := os.WriteFile(configPath, []byte("db_path: "+configDBPath+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv(envConfigPath, "")
	t.Setenv(envConfigPathAlt, configPath)
	t.Setenv("MNEMOTECA_DB_PATH", envDBPath)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if cfg.DBPath != envDBPath {
		t.Fatalf("DBPath = %q, want %q", cfg.DBPath, envDBPath)
	}
}

func TestDefaultPathsUseMnemotecaNames(t *testing.T) {
	home := t.TempDir()
	xdg := filepath.Join(t.TempDir(), "xdg")
	localAppData := filepath.Join(t.TempDir(), "LocalAppData")
	appData := filepath.Join(t.TempDir(), "AppData")

	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_DATA_HOME", xdg)
	t.Setenv("LOCALAPPDATA", localAppData)
	t.Setenv("APPDATA", appData)

	if got, want := defaultDataDirForOS("linux"), filepath.Join(xdg, "mnemoteca"); got != want {
		t.Fatalf("linux data dir = %q, want %q", got, want)
	}
	if got, want := defaultDataDirForOS("darwin"), filepath.Join(xdg, "mnemoteca"); got != want {
		t.Fatalf("darwin data dir = %q, want %q", got, want)
	}
	if got, want := defaultDataDirForOS("windows"), filepath.Join(localAppData, "mnemoteca"); got != want {
		t.Fatalf("windows LOCALAPPDATA dir = %q, want %q", got, want)
	}

	t.Setenv("LOCALAPPDATA", "")
	if got, want := defaultDataDirForOS("windows"), filepath.Join(appData, "mnemoteca"); got != want {
		t.Fatalf("windows APPDATA dir = %q, want %q", got, want)
	}

	t.Setenv("APPDATA", "")
	if got, want := defaultDataDirForOS("windows"), filepath.Join(home, "AppData", "Local", "mnemoteca"); got != want {
		t.Fatalf("windows home fallback dir = %q, want %q", got, want)
	}

	gotConfig, explicit := ConfigPath()
	if explicit {
		t.Fatal("default config path must not be explicit")
	}
	wantConfig := filepath.Join(home, ".config", "mnemoteca", "config.yaml")
	if gotConfig != wantConfig {
		t.Fatalf("ConfigPath() = %q, want %q", gotConfig, wantConfig)
	}
}

func TestDefaultConfigMatchesJinaProfile(t *testing.T) {
	defaults := DefaultConfig()
	t.Setenv(envConfigPath, filepath.Join("..", "..", "configs", "jina-v5-text-nano-retrieval.yaml"))
	profile, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	// Only the model's installation directory differs from the benchmark profile.
	profile.Embedding.ModelPath = filepath.Join(filepath.Dir(defaults.Embedding.ModelPath), filepath.Base(profile.Embedding.ModelPath))
	if !reflect.DeepEqual(defaults.Embedding, profile.Embedding) {
		t.Fatalf("default embedding differs from Jina benchmark: got %+v, want %+v", defaults.Embedding, profile.Embedding)
	}
	if defaults.Reranker.Enabled || defaults.Search != profile.Search || defaults.Search.ReRankCandidates != 300 {
		t.Fatalf("defaults do not match the no-rerank benchmark: %+v", defaults)
	}
	t.Setenv(envConfigPath, filepath.Join("..", "..", "config.example.yaml"))
	example, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	example.Embedding.ModelPath = filepath.Join(filepath.Dir(defaults.Embedding.ModelPath), filepath.Base(example.Embedding.ModelPath))
	if !reflect.DeepEqual(defaults.Embedding, example.Embedding) || example.Search != defaults.Search || example.Reranker.Enabled {
		t.Fatal("example config differs from built-in model/search defaults")
	}
}

func TestFTSOnlyModeConfig(t *testing.T) {
	emptyCfgPath := filepath.Join(t.TempDir(), "empty.yaml")
	if err := os.WriteFile(emptyCfgPath, []byte(""), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envConfigPath, emptyCfgPath)
	t.Setenv("MNEMOTECA_FTS_ONLY", "")

	defaults := DefaultConfig()
	if !defaults.Embedding.Enabled {
		t.Fatal("expected Embedding.Enabled to default to true")
	}

	// Non-truthy env values must keep YAML embedding and reranker settings intact.
	enabledCfgPath := filepath.Join(t.TempDir(), "enabled.yaml")
	if err := os.WriteFile(enabledCfgPath, []byte("embedding:\n  enabled: true\nreranker:\n  enabled: true\n"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envConfigPath, enabledCfgPath)
	for _, envVal := range []string{"", "0", "false"} {
		t.Setenv("MNEMOTECA_FTS_ONLY", envVal)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() with MNEMOTECA_FTS_ONLY=%q error = %v", envVal, err)
		}
		if !cfg.Embedding.Enabled || !cfg.Reranker.Enabled {
			t.Fatalf("expected MNEMOTECA_FTS_ONLY=%q to preserve embedding & reranker, got %+v %+v", envVal, cfg.Embedding, cfg.Reranker)
		}
	}

	// MNEMOTECA_FTS_ONLY=1 overrides YAML values (even when both are enabled in YAML).
	t.Setenv("MNEMOTECA_FTS_ONLY", "1")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() with MNEMOTECA_FTS_ONLY=1 error = %v", err)
	}
	if cfg.Embedding.Enabled || cfg.Reranker.Enabled {
		t.Fatalf("expected MNEMOTECA_FTS_ONLY=1 to override YAML embedding and reranker, got %+v %+v", cfg.Embedding, cfg.Reranker)
	}

	// Disabling embedding in YAML must also disable reranker even when reranker.enabled: true.
	t.Setenv("MNEMOTECA_FTS_ONLY", "")
	ftsYamlPath := filepath.Join(t.TempDir(), "fts.yaml")
	if err := os.WriteFile(ftsYamlPath, []byte("embedding:\n  enabled: false\nreranker:\n  enabled: true\n"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envConfigPath, ftsYamlPath)
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load() with embedding.enabled=false error = %v", err)
	}
	if cfg.Embedding.Enabled || cfg.Reranker.Enabled {
		t.Fatalf("expected embedding.enabled=false in YAML to disable both embedding and reranker, got %+v %+v", cfg.Embedding, cfg.Reranker)
	}
}
