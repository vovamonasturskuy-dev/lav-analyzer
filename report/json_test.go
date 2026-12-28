package report

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/vovamonasturskuy-dev/lav-analyzer/analyzer"
)

func TestBuildAndMarshalJSONReportPreservesOrderAndGaps(t *testing.T) {
	captured := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	generated := time.Date(2026, 12, 28, 18, 15, 0, 0, time.UTC)
	values := []int{100000, 80000, 130000, 80000, 95000}

	res, err := analyzer.Analyze(analyzer.Dataset{
		Subject:    "Льюїс Хемілтон",
		Values:     values,
		Source:     analyzer.SourceGenerator,
		CapturedAt: captured,
	})
	if err != nil {
		t.Fatalf("Analyze error: %v", err)
	}

	rep := BuildJSONReport(res, generated)
	raw, err := MarshalJSONReport(rep)
	if err != nil {
		t.Fatalf("MarshalJSONReport error: %v", err)
	}

	var decoded JSONReport
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal error: %v", err)
	}

	if decoded.Pilot != "Льюїс Хемілтон" {
		t.Fatalf("expected pilot Льюїс Хемілтон, got %q", decoded.Pilot)
	}
	if decoded.BestLapMs != 80000 || decoded.BestLapClock != "1:20" {
		t.Fatalf("unexpected best lap: %d (%s)", decoded.BestLapMs, decoded.BestLapClock)
	}
	if len(decoded.Laps) != len(values) {
		t.Fatalf("expected %d laps, got %d", len(values), len(decoded.Laps))
	}

	wantClocks := []string{"1:40", "1:20", "2:10", "1:20", "1:35"}
	wantGaps := []int{20000, 0, 50000, 0, 15000}
	for i, lap := range decoded.Laps {
		if lap.LapNumber != i+1 {
			t.Fatalf("lap[%d]: expected lap_number=%d, got %d", i, i+1, lap.LapNumber)
		}
		if lap.TimeMs != values[i] {
			t.Fatalf("lap[%d]: expected time_ms=%d, got %d", i, values[i], lap.TimeMs)
		}
		if lap.TimeClock != wantClocks[i] {
			t.Fatalf("lap[%d]: expected time_clock=%s, got %s", i, wantClocks[i], lap.TimeClock)
		}
		if lap.GapToBestMs != wantGaps[i] {
			t.Fatalf("lap[%d]: expected gap_to_best_ms=%d, got %d", i, wantGaps[i], lap.GapToBestMs)
		}
	}
}
