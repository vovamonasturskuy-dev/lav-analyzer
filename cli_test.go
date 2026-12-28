package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testDeps(stdout, stderr *bytes.Buffer) deps {
	fixed := time.Date(2026, 12, 28, 17, 0, 0, 0, time.FixedZone("EET", 2*3600))
	return deps{
		stdout: stdout,
		stderr: stderr,
		now:    func() time.Time { return fixed },
	}
}

func TestCLIOnlineSaveAndOfflineDefault(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	var out1, err1 bytes.Buffer
	code := run([]string{"analyze", "--count", "10", "--subject", "Вінниця F1", "--seed", "42"}, testDeps(&out1, &err1))
	if code != exitOK {
		t.Fatalf("legacy online failed: code=%d stderr=%s", code, err1.String())
	}

	var out2, err2 bytes.Buffer
	code = run([]string{
		"analyze", "--mode", "online",
		"--count", "10",
		"--subject", "Вінниця F1",
		"--seed", "42",
		"--save", "dataset.json",
		"--report", "online.html",
	}, testDeps(&out2, &err2))
	if code != exitOK {
		t.Fatalf("online save+report failed: code=%d stderr=%s", code, err2.String())
	}

	// Offline без --input читає dataset.json із поточного каталогу
	var out3, err3 bytes.Buffer
	code = run([]string{"analyze", "--mode", "offline", "--report", "offline.html"}, testDeps(&out3, &err3))
	if code != exitOK {
		t.Fatalf("offline default failed: code=%d stderr=%s", code, err3.String())
	}

	if !strings.Contains(out3.String(), "Режим запуску: offline | Походження набору: generator") {
		t.Fatalf("expected offline run mode with generator origin, got:\n%s", out3.String())
	}
	if !strings.Contains(out3.String(), "Seed: 42") {
		t.Fatalf("expected preserved seed 42, got:\n%s", out3.String())
	}
}

func TestCLIRejectsIncompatibleFlagsEmptyPathsAndSamePaths(t *testing.T) {
	cases := [][]string{
		{"analyze", "--mode", "unknown", "--count", "5", "--subject", "A"},
		{"analyze", "--mode", "online", "--count", "5", "--subject", "A", "--input", "x.json"},
		{"analyze", "--mode", "offline", "--count", "5"},
		{"analyze", "--mode", "offline", "--subject", "A"},
		{"analyze", "--mode", "offline", "--seed", "0"},
		{"analyze", "--mode", "offline", "--save", "out.json"},
		{"analyze", "--mode", "online", "--count", "5", "--subject", "A", "--save", "  "},
		{"analyze", "--mode", "online", "--count", "5", "--subject", "A", "--save", "a.out", "--report", "a.out"},
		{"analyze", "--mode", "online", "--count", "4", "--subject", "A"},
		{"analyze", "--mode", "online", "--count", "5", "--subject", "A", "extra"},
	}

	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := run(args, testDeps(&out, &errBuf))
		if code != exitCLIErr {
			t.Fatalf("args=%v: expected exit 2, got %d (stderr=%s)", args, code, errBuf.String())
		}
	}
}

func TestCLIPartialSuccessJSONSavedHTMLFailed(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "saved.json")
	badHTMLPath := filepath.Join(dir, "missing-dir", "report.html")

	var out, errBuf bytes.Buffer
	code := run([]string{
		"analyze", "--mode", "online",
		"--count", "5", "--subject", "Частковий успіх",
		"--save", jsonPath,
		"--report", badHTMLPath,
	}, testDeps(&out, &errBuf))

	if code != exitRuntimeErr {
		t.Fatalf("expected exit 1, got %d (stderr=%s)", code, errBuf.String())
	}
	if _, err := os.Stat(jsonPath); err != nil {
		t.Fatalf("expected JSON file to be saved at %s: %v", jsonPath, err)
	}
	if !strings.Contains(errBuf.String(), jsonPath) {
		t.Fatalf("expected stderr to report already-created JSON path, got: %s", errBuf.String())
	}
}

func TestCLIOfflineMissingFileReturns1(t *testing.T) {
	dir := t.TempDir()
	var out, errBuf bytes.Buffer
	code := run([]string{"analyze", "--mode", "offline", "--input", filepath.Join(dir, "nope.json")}, testDeps(&out, &errBuf))
	if code != exitRuntimeErr {
		t.Fatalf("expected exit 1 for missing file, got %d", code)
	}
}

func TestCLIHelpAndVersion(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := run([]string{"analyze", "-h"}, testDeps(&out, &errBuf)); code != exitOK {
		t.Fatalf("analyze -h failed: %d %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "dataset.json") || !strings.Contains(out.String(), "не перезаписуються") {
		t.Fatalf("help text missing required details: %s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := run([]string{"version"}, testDeps(&out, &errBuf)); code != exitOK {
		t.Fatalf("version failed: %d %s", code, errBuf.String())
	}
}
