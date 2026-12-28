package analyzer

import (
	"slices"
	"strings"
	"testing"
)

func TestAnalyzeLaps_TableDriven(t *testing.T) {
	cfg5, err := NewLapAnalysisConfig(5, "Verstappen", 0, false)
	if err != nil {
		t.Fatalf("неочікувана помилка конфігурації: %v", err)
	}

	tests := []struct {
		name           string
		cfg            LapAnalysisConfig
		values         []int
		wantErr        bool
		wantTotal      int
		wantMin        int
		wantMinLaps    []int
		wantMax        int
		wantDups       int
		wantReportLine string
	}{
		{
			name:           "два мінімальні кола на позиціях 1 і 5",
			cfg:            cfg5,
			values:         []int{60_000, 79_999, 80_000, 129_999, 60_000},
			wantTotal:      409_998,
			wantMin:        60_000,
			wantMinLaps:    []int{1, 5},
			wantMax:        129_999,
			wantDups:       1,
			wantReportLine: "Найшвидші кола: #1, #5 (60000 мс, 01:00.000)",
		},
		{
			name:           "одне мінімальне коло без повторів",
			cfg:            cfg5,
			values:         []int{70_000, 85_000, 105_000, 140_000, 180_000},
			wantTotal:      580_000,
			wantMin:        70_000,
			wantMinLaps:    []int{1},
			wantMax:        180_000,
			wantDups:       0,
			wantReportLine: "Найшвидше коло: #1 (70000 мс, 01:10.000)",
		},
		{
			name:           "кілька мінімальних кіл не з першої позиції",
			cfg:            cfg5,
			values:         []int{90_000, 75_000, 80_000, 75_000, 75_000},
			wantTotal:      395_000,
			wantMin:        75_000,
			wantMinLaps:    []int{2, 4, 5},
			wantMax:        90_000,
			wantDups:       1,
			wantReportLine: "Найшвидші кола: #2, #4, #5 (75000 мс, 01:15.000)",
		},
		{
			name:           "усі кола однакові",
			cfg:            cfg5,
			values:         []int{80_000, 80_000, 80_000, 80_000, 80_000},
			wantTotal:      400_000,
			wantMin:        80_000,
			wantMinLaps:    []int{1, 2, 3, 4, 5},
			wantMax:        80_000,
			wantDups:       1,
			wantReportLine: "Найшвидші кола: #1, #2, #3, #4, #5 (80000 мс, 01:20.000)",
		},
		{
			name:    "невідповідна довжина",
			cfg:     cfg5,
			values:  []int{70_000, 80_000},
			wantErr: true,
		},
		{
			name:    "значення поза діапазоном",
			cfg:     cfg5,
			values:  []int{59_999, 80_000, 90_000, 100_000, 110_000},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			report, err := AnalyzeLaps(tc.cfg, tc.values)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("очікувалась помилка, але отримано nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("неочікувана помилка: %v", err)
			}
			if report.TotalMs != tc.wantTotal || report.MinMs != tc.wantMin || report.MaxMs != tc.wantMax {
				t.Fatalf("статистика не збігається: got=(%d,%d,%d) want=(%d,%d,%d)",
					report.TotalMs, report.MinMs, report.MaxMs, tc.wantTotal, tc.wantMin, tc.wantMax)
			}
			if !slices.Equal(report.MinLapNumbers, tc.wantMinLaps) {
				t.Fatalf("номери мінімальних кіл: got=%v want=%v", report.MinLapNumbers, tc.wantMinLaps)
			}
			if len(report.Duplicates) != tc.wantDups {
				t.Fatalf("кількість повторів: got=%d want=%d", len(report.Duplicates), tc.wantDups)
			}
			formatted := report.FormatReport()
			if !strings.Contains(formatted, tc.wantReportLine) {
				t.Fatalf("у виводі немає очікуваного рядка %q:\n%s", tc.wantReportLine, formatted)
			}
		})
	}
}
