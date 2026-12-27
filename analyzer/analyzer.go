package analyzer

import (
	"errors"
	"fmt"
	"strings"
)

const (
	MinLapCount = 5
	MaxLapCount = 100

	MinLapDurationMs = 60_000
	MaxLapDurationMs = 180_000

	VeryFastMaxMs = 79_999
	FastMaxMs     = 99_999
	MediumMaxMs   = 129_999
)

type LapCategory string

const (
	CategoryVeryFast LapCategory = "Дуже швидке"
	CategoryFast     LapCategory = "Швидке"
	CategoryMedium   LapCategory = "Середнє"
	CategorySlow     LapCategory = "Повільне"
)

var CategoryOrder = []LapCategory{
	CategoryVeryFast,
	CategoryFast,
	CategoryMedium,
	CategorySlow,
}

type LapAnalysisConfig struct {
	lapCount int
	driverID string
	seed     int64
	hasSeed  bool
}

func NewLapAnalysisConfig(lapCount int, driverID string, seed int64, hasSeed bool) (LapAnalysisConfig, error) {
	if lapCount < MinLapCount || lapCount > MaxLapCount {
		return LapAnalysisConfig{}, fmt.Errorf("кількість кіл має бути в межах %d..%d, отримано %d", MinLapCount, MaxLapCount, lapCount)
	}
	trimmed := strings.TrimSpace(driverID)
	if trimmed == "" {
		return LapAnalysisConfig{}, errors.New("ідентифікатор пілота не може бути порожнім")
	}
	return LapAnalysisConfig{
		lapCount: lapCount,
		driverID: trimmed,
		seed:     seed,
		hasSeed:  hasSeed,
	}, nil
}

func (c LapAnalysisConfig) LapCount() int    { return c.lapCount }
func (c LapAnalysisConfig) DriverID() string { return c.driverID }
func (c LapAnalysisConfig) Seed() int64      { return c.seed }
func (c LapAnalysisConfig) HasSeed() bool    { return c.hasSeed }

type DuplicateLap struct {
	DurationMs int
	Count      int
}

type LapAnalysisReport struct {
	DriverID       string
	LapCount       int
	ValuesMs       []int
	TotalMs        int
	MinMs          int
	MaxMs          int
	AverageMs      float64
	CategoryCounts map[LapCategory]int
	Duplicates     []DuplicateLap
}

func ClassifyLapDuration(ms int) LapCategory {
	switch {
	case ms <= VeryFastMaxMs:
		return CategoryVeryFast
	case ms <= FastMaxMs:
		return CategoryFast
	case ms <= MediumMaxMs:
		return CategoryMedium
	default:
		return CategorySlow
	}
}

func AnalyzeLaps(cfg LapAnalysisConfig, valuesMs []int) (LapAnalysisReport, error) {
	if len(valuesMs) != cfg.LapCount() {
		return LapAnalysisReport{}, fmt.Errorf("очікувалось %d значень, отримано %d", cfg.LapCount(), len(valuesMs))
	}
	if len(valuesMs) == 0 {
		return LapAnalysisReport{}, errors.New("набір значень кіл порожній")
	}

	copied := make([]int, len(valuesMs))
	counts := make(map[LapCategory]int, len(CategoryOrder))
	for _, cat := range CategoryOrder {
		counts[cat] = 0
	}

	total := 0
	minVal := valuesMs[0]
	maxVal := valuesMs[0]

	for i, ms := range valuesMs {
		if ms < MinLapDurationMs || ms > MaxLapDurationMs {
			return LapAnalysisReport{}, fmt.Errorf("коло #%d (%d мс) поза діапазоном %d..%d мс", i+1, ms, MinLapDurationMs, MaxLapDurationMs)
		}
		copied[i] = ms
		total += ms
		if ms < minVal {
			minVal = ms
		}
		if ms > maxVal {
			maxVal = ms
		}
		counts[ClassifyLapDuration(ms)]++
	}

	dups := FindDuplicatesStable(copied)
	avg := float64(total) / float64(len(copied))

	return LapAnalysisReport{
		DriverID:       cfg.DriverID(),
		LapCount:       cfg.LapCount(),
		ValuesMs:       copied,
		TotalMs:        total,
		MinMs:          minVal,
		MaxMs:          maxVal,
		AverageMs:      avg,
		CategoryCounts: counts,
		Duplicates:     dups,
	}, nil
}

// FindDuplicatesStable повертає повторювані значення у порядку першої появи.
func FindDuplicatesStable(values []int) []DuplicateLap {
	freq := make(map[int]int, len(values))
	for _, v := range values {
		freq[v]++
	}

	seen := make(map[int]bool)
	var result []DuplicateLap
	for _, v := range values {
		if freq[v] > 1 && !seen[v] {
			seen[v] = true
			result = append(result, DuplicateLap{
				DurationMs: v,
				Count:      freq[v],
			})
		}
	}
	return result
}

func FormatLapClock(ms int) string {
	minutes := ms / 60_000
	seconds := (ms % 60_000) / 1000
	millis := ms % 1000
	return fmt.Sprintf("%02d:%02d.%03d", minutes, seconds, millis)
}

func (r LapAnalysisReport) FormatReport() string {
	var b strings.Builder

	fmt.Fprintf(&b, "Пілот: %s | Кілець: %d\n", r.DriverID, r.LapCount)
	fmt.Fprintf(&b, "Сума: %d мс | Мін: %d мс | Макс: %d мс | Середнє: %.2f мс\n",
		r.TotalMs, r.MinMs, r.MaxMs, r.AverageMs)

	b.WriteString("Категорії:\n")
	for _, cat := range CategoryOrder {
		fmt.Fprintf(&b, "  %s: %d\n", cat, r.CategoryCounts[cat])
	}

	b.WriteString("Кола:\n")
	for i, ms := range r.ValuesMs {
		fmt.Fprintf(&b, "  %d. %d мс (%s) — %s\n", i+1, ms, FormatLapClock(ms), ClassifyLapDuration(ms))
	}

	if len(r.Duplicates) == 0 {
		b.WriteString("Повтори: відсутні\n")
	} else {
		b.WriteString("Повтори:\n")
		for _, d := range r.Duplicates {
			fmt.Fprintf(&b, "  %d мс — %d раз(ів)\n", d.DurationMs, d.Count)
		}
	}

	return b.String()
}
