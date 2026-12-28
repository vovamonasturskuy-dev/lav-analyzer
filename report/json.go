package report

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/vovamonasturskuy-dev/lav-analyzer/analyzer"
)

const jsonReportSchemaVersion = 1

type JSONLapRow struct {
	LapNumber   int    `json:"lap_number"`
	TimeMs      int    `json:"time_ms"`
	TimeClock   string `json:"time_clock"`
	GapToBestMs int    `json:"gap_to_best_ms"`
}

type JSONReport struct {
	SchemaVersion int          `json:"schema_version"`
	Variant       int          `json:"variant"`
	Pilot         string       `json:"pilot"`
	Unit          string       `json:"unit"`
	CapturedAt    string       `json:"captured_at"`
	GeneratedAt   string       `json:"generated_at"`
	BestLapMs     int          `json:"best_lap_ms"`
	BestLapClock  string       `json:"best_lap_clock"`
	Laps          []JSONLapRow `json:"laps"`
}

// BuildJSONReport формує структуру JSON-звіту зі збереженням початкового порядку кіл.
func BuildJSONReport(res analyzer.LapAnalysisReport, generatedAt time.Time) JSONReport {
	laps := make([]JSONLapRow, len(res.Values))
	for i, v := range res.Values {
		laps[i] = JSONLapRow{
			LapNumber:   i + 1,
			TimeMs:      v,
			TimeClock:   analyzer.FormatLapClock(v),
			GapToBestMs: v - res.MinMs,
		}
	}

	return JSONReport{
		SchemaVersion: jsonReportSchemaVersion,
		Variant:       res.VariantID,
		Pilot:         res.Subject,
		Unit:          res.Unit,
		CapturedAt:    res.CapturedAt.Format(time.RFC3339Nano),
		GeneratedAt:   generatedAt.Format(time.RFC3339),
		BestLapMs:     res.MinMs,
		BestLapClock:  analyzer.FormatLapClock(res.MinMs),
		Laps:          laps,
	}
}

func MarshalJSONReport(rep JSONReport) ([]byte, error) {
	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("помилка серіалізації JSON-звіту: %w", err)
	}
	return append(data, '\n'), nil
}
