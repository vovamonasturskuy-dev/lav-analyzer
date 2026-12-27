package analyzer

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	MinLapCount      = 5
	MaxLapCount      = 100
	MinLapDurationMs = 60_000
	MaxLapDurationMs = 180_000
	MaxDriverRunes   = 100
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
		return LapAnalysisConfig{}, fmt.Errorf("кількість кіл %d поза діапазоном %d..%d", lapCount, MinLapCount, MaxLapCount)
	}
	trimmed := strings.TrimSpace(driverID)
	if trimmed == "" {
		return LapAnalysisConfig{}, errors.New("ідентифікатор пілота не може бути порожнім")
	}
	if utf8.RuneCountInString(trimmed) > MaxDriverRunes {
		return LapAnalysisConfig{}, fmt.Errorf("ідентифікатор пілота перевищує %d символів", MaxDriverRunes)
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
	MinLapNumbers  []int
	MaxMs          int
	AverageMs      float64
	CategoryCounts map[LapCategory]int
	Duplicates     []DuplicateLap
}

func ClassifyLapDuration(ms int) LapCategory {
	switch {
	case ms < 80_000:
		return CategoryVeryFast
	case ms < 100_000:
		return CategoryFast
	case ms < 130_000:
		return CategoryMedium
	default:
		return CategorySlow
	}
}

func FormatLapClock(ms int) string {
	if ms < 0 {
		ms = 0
	}
	minutes := ms / 60_000
	rem := ms % 60_000
	seconds := rem / 1_000
	millis := rem % 1_000
	return fmt.Sprintf("%02d:%02d.%03d", minutes, seconds, millis)
}

func FindDuplicatesStable(values []int) []DuplicateLap {
	counts := make(map[int]int, len(values))
	order := make([]int, 0, len(values))
	for _, v := range values {
		if counts[v] == 0 {
			order = append(order, v)
		}
		counts[v]++
	}

	var dups []DuplicateLap
	for _, v := range order {
		if counts[v] > 1 {
			dups = append(dups, DuplicateLap{
				DurationMs: v,
				Count:      counts[v],
			})
		}
	}
	return dups
}

func AnalyzeLaps(cfg LapAnalysisConfig, valuesMs []int) (LapAnalysisReport, error) {
	if cfg.lapCount < MinLapCount || cfg.lapCount > MaxLapCount {
		return LapAnalysisReport{}, fmt.Errorf("кількість кіл у конфігурації %d поза діапазоном %d..%d",
			cfg.lapCount, MinLapCount, MaxLapCount)
	}
	if len(valuesMs) != cfg.lapCount {
		return LapAnalysisReport{}, fmt.Errorf("очікувалось %d кіл, отримано %d", cfg.lapCount, len(valuesMs))
	}

	copied := make([]int, len(valuesMs))
	counts := make(map[LapCategory]int, len(CategoryOrder))
	for _, cat := range CategoryOrder {
		counts[cat] = 0
	}

	total := 0
	minVal := valuesMs[0]
	maxVal := valuesMs[0]
	var minLapNumbers []int

	for i, ms := range valuesMs {
		if ms < MinLapDurationMs || ms > MaxLapDurationMs {
			return LapAnalysisReport{}, fmt.Errorf("коло #%d (%d мс) поза діапазоном %d..%d мс",
				i+1, ms, MinLapDurationMs, MaxLapDurationMs)
		}
		copied[i] = ms
		total += ms
		if ms < minVal {
			minVal = ms
			minLapNumbers = []int{i + 1}
		} else if ms == minVal {
			minLapNumbers = append(minLapNumbers, i+1)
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
		MinLapNumbers:  minLapNumbers,
		MaxMs:          maxVal,
		AverageMs:      avg,
		CategoryCounts: counts,
		Duplicates:     dups,
	}, nil
}

func (r LapAnalysisReport) FormatReport() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Пілот: %s | Кіл: %d\n", r.DriverID, r.LapCount)
	fmt.Fprintf(&b, "Сума: %d мс | Мін: %d мс | Макс: %d мс | Середнє: %.2f мс\n",
		r.TotalMs, r.MinMs, r.MaxMs, r.AverageMs)

	if len(r.MinLapNumbers) > 0 {
		nums := make([]string, len(r.MinLapNumbers))
		for i, num := range r.MinLapNumbers {
			nums[i] = fmt.Sprintf("#%d", num)
		}
		label := "Найшвидше коло"
		if len(r.MinLapNumbers) > 1 {
			label = "Найшвидші кола"
		}
		fmt.Fprintf(&b, "%s: %s (%d мс, %s)\n",
			label, strings.Join(nums, ", "), r.MinMs, FormatLapClock(r.MinMs))
	}

	fmt.Fprintln(&b, "Категорії:")
	for _, cat := range CategoryOrder {
		fmt.Fprintf(&b, "  %s: %d\n", cat, r.CategoryCounts[cat])
	}

	fmt.Fprintln(&b, "Кола:")
	for i, ms := range r.ValuesMs {
		fmt.Fprintf(&b, "  %d. %d мс (%s) — %s\n",
			i+1, ms, FormatLapClock(ms), ClassifyLapDuration(ms))
	}

	fmt.Fprintln(&b, "Повтори:")
	if len(r.Duplicates) == 0 {
		fmt.Fprintln(&b, "  Повторів немає.")
	} else {
		for _, d := range r.Duplicates {
			fmt.Fprintf(&b, "  %d мс (%s) — %d раз(ів)\n",
				d.DurationMs, FormatLapClock(d.DurationMs), d.Count)
		}
	}

	return b.String()
}
