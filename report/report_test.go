package report

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/vovamonasturskuy-dev/lav-analyzer/analyzer"
)

func TestRenderEscapingZeroCategoryNoDuplicatesAndLongName(t *testing.T) {
	captured := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	generated := time.Date(2026, 12, 28, 12, 30, 0, 0, time.UTC)
	longSubject := "<script>alert(1)</script> " + strings.Repeat("ДовгаНазва", 7)

	res, err := analyzer.Analyze(analyzer.Dataset{
		Subject:    longSubject,
		Values:     []int{65000, 95000, 125000, 130000, 140000}, // категорія "Повільне коло" = 0, повторів немає
		Source:     analyzer.SourceGenerator,
		CapturedAt: captured,
	})
	if err != nil {
		t.Fatalf("Analyze error: %v", err)
	}

	view := BuildView(res, "offline", generated)
	var buf bytes.Buffer
	if err := Render(&buf, view); err != nil {
		t.Fatalf("Render error: %v", err)
	}

	html := buf.String()
	if strings.Contains(html, "<script>alert(1)</script>") {
		t.Fatal("XSS vulnerability: raw <script> tag found in HTML output")
	}
	if !strings.Contains(html, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatal("expected escaped script text in HTML output")
	}
	if !strings.Contains(html, `lang="uk"`) {
		t.Fatal("expected lang=\"uk\" attribute")
	}
	if !strings.Contains(html, "Повторів не виявлено.") {
		t.Fatal("expected explicit no-duplicates message")
	}
	if !strings.Contains(html, "Повільне коло") || !strings.Contains(html, "0.0%") {
		t.Fatal("expected zero-count category present")
	}
	if !strings.Contains(html, "2026-12-28T10:00:00Z") || !strings.Contains(html, "2026-12-28T12:30:00Z") {
		t.Fatal("expected both captured_at and generated_at timestamps")
	}
}

func TestRenderBrokenTemplateAndUnknownField(t *testing.T) {
	captured := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	res, err := analyzer.Analyze(analyzer.Dataset{
		Subject:    "Тест",
		Values:     []int{60000, 70000, 80000, 90000, 100000},
		Source:     analyzer.SourceGenerator,
		CapturedAt: captured,
	})
	if err != nil {
		t.Fatal(err)
	}
	view := BuildView(res, "online", captured)

	var buf bytes.Buffer
	if err := RenderWithTemplate(&buf, view, `{{if .Title}}unclosed`); err == nil {
		t.Fatal("expected error for broken template syntax")
	}
	buf.Reset()
	if err := RenderWithTemplate(&buf, view, `{{.NonExistentField}}`); err == nil {
		t.Fatal("expected error for unknown template field")
	}
}
