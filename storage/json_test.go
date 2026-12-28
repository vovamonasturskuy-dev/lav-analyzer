package storage

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vovamonasturskuy-dev/lav-analyzer/analyzer"
)

func TestEncodeDecodeRoundTripAndSeedDistinction(t *testing.T) {
	ts := time.Date(2026, 12, 28, 17, 15, 30, 0, time.FixedZone("EET", 2*3600))
	zero := int64(0)

	cases := []struct {
		name string
		seed *int64
	}{
		{name: "seed absent", seed: nil},
		{name: "seed zero", seed: &zero},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			orig := analyzer.Dataset{
				Subject:    "Тест Монца",
				Values:     []int{100000, 95000, 100000, 120000, 155000},
				Source:     analyzer.SourceGenerator,
				CapturedAt: ts,
				Seed:       tc.seed,
			}

			raw, err := EncodeDataset(orig)
			if err != nil {
				t.Fatalf("EncodeDataset error: %v", err)
			}

			if tc.seed == nil && bytes.Contains(raw, []byte(`"seed"`)) {
				t.Fatalf("expected seed field omitted when nil, got:\n%s", raw)
			}
			if tc.seed != nil && !bytes.Contains(raw, []byte(`"seed": 0`)) {
				t.Fatalf("expected seed: 0 in JSON, got:\n%s", raw)
			}

			got, err := ReadDataset(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("ReadDataset error: %v", err)
			}

			if got.Subject != orig.Subject || !got.CapturedAt.Equal(orig.CapturedAt) {
				t.Fatalf("metadata mismatch: got=%+v orig=%+v", got, orig)
			}
			if (got.Seed == nil) != (orig.Seed == nil) {
				t.Fatalf("seed nilness mismatch: got=%v orig=%v", got.Seed, orig.Seed)
			}
			if got.Seed != nil && *got.Seed != *orig.Seed {
				t.Fatalf("seed value mismatch: got=%d orig=%d", *got.Seed, *orig.Seed)
			}
		})
	}
}

func TestDecodeRejectsInvalidInputs(t *testing.T) {
	validBase := `{"schema_version":1,"variant":17,"subject":"Тест","unit":"ms","source":"generator","captured_at":"2026-12-28T17:00:00+02:00","count":5,"values":[60000,70000,80000,90000,100000]}`

	tests := []struct {
		name string
		body string
	}{
		{"empty", ""},
		{"broken json", "{"},
		{"unknown field", `{"schema_version":1,"variant":17,"subject":"Тест","unit":"ms","source":"generator","captured_at":"2026-12-28T17:00:00+02:00","count":5,"values":[60000,70000,80000,90000,100000],"extra":1}`},
		{"second document", validBase + ` {}`},
		{"trailing text", validBase + ` junk`},
		{"wrong schema", strings.Replace(validBase, `"schema_version":1`, `"schema_version":2`, 1)},
		{"wrong variant", strings.Replace(validBase, `"variant":17`, `"variant":18`, 1)},
		{"missing timezone", strings.Replace(validBase, `2026-12-28T17:00:00+02:00`, `2026-12-28T17:00:00`, 1)},
		{"float value", strings.Replace(validBase, `60000`, `60000.5`, 1)},
		{"null value", strings.Replace(validBase, `60000`, `null`, 1)},
		{"count mismatch", strings.Replace(validBase, `"count":5`, `"count":6`, 1)},
		{"out of range", strings.Replace(validBase, `60000`, `59999`, 1)},
		{"seed null", strings.Replace(validBase, `"count":5`, `"seed":null,"count":5`, 1)},
		{"seed float", strings.Replace(validBase, `"count":5`, `"seed":1.5,"count":5`, 1)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := DecodeDataset([]byte(tc.body)); err == nil {
				t.Fatalf("expected error for case %q", tc.name)
			}
		})
	}
}

func TestReadDatasetRejectsOverLimit(t *testing.T) {
	oversized := bytes.Repeat([]byte(" "), MaxJSONBytes+1)
	if _, err := ReadDataset(bytes.NewReader(oversized)); err == nil {
		t.Fatal("expected error for input exceeding 1 MiB")
	}
}

func TestFileSafetyRules(t *testing.T) {
	dir := t.TempDir()

	// Каталог замість файла
	if _, err := LoadDatasetFile(dir); err == nil {
		t.Fatal("expected error when loading directory")
	}

	// Заборона перезапису
	existing := filepath.Join(dir, "existing.json")
	if err := os.WriteFile(existing, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteNewFile(existing, []byte("updated")); err == nil {
		t.Fatal("expected overwrite error")
	}
	got, err := os.ReadFile(existing)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "original" {
		t.Fatalf("existing file was modified: %q", string(got))
	}

	// Відсутній батьківський каталог
	missingParent := filepath.Join(dir, "no-such-dir", "out.json")
	if err := WriteNewFile(missingParent, []byte("data")); err == nil {
		t.Fatal("expected error for missing parent directory")
	}
}
