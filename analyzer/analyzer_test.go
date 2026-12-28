package analyzer

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestAnalyzeBoundaryCounts(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		count   int
		wantErr bool
	}{
		{name: "4 values rejected", count: 4, wantErr: true},
		{name: "5 values accepted", count: 5, wantErr: false},
		{name: "100 values accepted", count: 100, wantErr: false},
		{name: "101 values rejected", count: 101, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			vals := make([]int, tc.count)
			for i := range vals {
				vals[i] = MinLapMs + i
			}
			_, err := Analyze(Dataset{
				Subject:    "Тестова сесія",
				Values:     vals,
				Source:     SourceGenerator,
				CapturedAt: now,
			})
			if (err != nil) != tc.wantErr {
				t.Fatalf("count=%d: wantErr=%v, got err=%v", tc.count, tc.wantErr, err)
			}
		})
	}
}

func TestAnalyzeStatsDuplicatesAndMinLaps(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	seed := int64(0)

	ds := Dataset{
		Subject:    "  Гран-прі Монако  ",
		Values:     []int{100000, 80000, 130000, 80000, 100000},
		Source:     SourceGenerator,
		CapturedAt: now,
		Seed:       &seed,
	}

	got, err := Analyze(ds)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got.Subject != "Гран-прі Монако" {
		t.Fatalf("expected trimmed subject, got %q", got.Subject)
	}
	if got.SumMs != 490000 || got.MinMs != 80000 || got.MaxMs != 130000 {
		t.Fatalf("unexpected stats: sum=%d min=%d max=%d", got.SumMs, got.MinMs, got.MaxMs)
	}
	if !reflect.DeepEqual(got.MinLapNumbers, []int{2, 4}) {
		t.Fatalf("expected MinLapNumbers [2 4], got %v", got.MinLapNumbers)
	}
	if got.Categories[0].Count != 1 || got.Categories[1].Count != 2 || got.Categories[2].Count != 1 || got.Categories[3].Count != 0 {
		// 80000 двічі у категорії 0, 100000 двічі у 1, 130000 один раз у 2, 0 у 3
		if got.Categories[0].Count != 2 || got.Categories[1].Count != 2 || got.Categories[2].Count != 1 || got.Categories[3].Count != 0 {
			t.Fatalf("unexpected categories: %+v", got.Categories)
		}
	}
	if len(got.Duplicates) != 2 || !got.DuplicateChecksMatch {
		t.Fatalf("unexpected duplicates: %+v match=%v", got.Duplicates, got.DuplicateChecksMatch)
	}
	if got.Duplicates[0].ValueMs != 80000 || !reflect.DeepEqual(got.Duplicates[0].Positions, []int{2, 4}) {
		t.Fatalf("unexpected first duplicate: %+v", got.Duplicates[0])
	}
	if got.Duplicates[1].ValueMs != 100000 || !reflect.DeepEqual(got.Duplicates[1].Positions, []int{1, 5}) {
		t.Fatalf("unexpected second duplicate: %+v", got.Duplicates[1])
	}
	if got.Seed == nil || *got.Seed != 0 {
		t.Fatalf("expected seed 0 preserved, got %v", got.Seed)
	}
}

func TestFormatLapClock(t *testing.T) {
	if got := FormatLapClock(100000); got != "1:40" {
		t.Fatalf("expected 1:40, got %s", got)
	}
	if got := FormatLapClock(65000); got != "1:05" {
		t.Fatalf("expected 1:05, got %s", got)
	}
	if got := FormatLapClock(180000); got != "3:00" {
		t.Fatalf("expected 3:00, got %s", got)
	}
}

func TestValidateValuesRejectsOutOfRange(t *testing.T) {
	if err := ValidateValues([]int{59999, 70000, 80000, 90000, 100000}); err == nil {
		t.Fatal("expected error for 59999 ms")
	}
	if err := ValidateValues([]int{60000, 70000, 80000, 90000, 180001}); err == nil {
		t.Fatal("expected error for 180001 ms")
	}
}

func TestNormalizeAndValidateSubject(t *testing.T) {
	if _, err := NormalizeAndValidateSubject("   "); err == nil {
		t.Fatal("expected error for blank subject")
	}
	if _, err := NormalizeAndValidateSubject(strings.Repeat("а", MaxSubjectLen+1)); err == nil {
		t.Fatal("expected error for too long subject")
	}
	if _, err := NormalizeAndValidateSubject("Тест\nрядок"); err == nil {
		t.Fatal("expected error for control character")
	}
	if got, err := NormalizeAndValidateSubject("  Гран-прі Італії  "); err != nil || got != "Гран-прі Італії" {
		t.Fatalf("unexpected result: %q, %v", got, err)
	}
}
