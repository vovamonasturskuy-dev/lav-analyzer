package analyzer

import (
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	VariantID       = 17
	VariantName     = "Час кола у Формулі-1"
	UnitMs          = "ms"
	SourceGenerator = "generator"

	MinCount      = 5
	MaxCount      = 100
	MinLapMs      = 60000
	MaxLapMs      = 180000
	MaxSubjectLen = 100
)

type categorySpec struct {
	name       string
	rangeLabel string
}

var categorySpecs = []categorySpec{
	{name: "Дуже швидке коло", rangeLabel: "60 000–89 999 мс"},
	{name: "Швидке коло", rangeLabel: "90 000–119 999 мс"},
	{name: "Середнє коло", rangeLabel: "120 000–149 999 мс"},
	{name: "Повільне коло", rangeLabel: "150 000–180 000 мс"},
}

type LapCategory struct {
	Name       string
	RangeLabel string
	Count      int
}

type DuplicateEntry struct {
	ValueMs   int
	Clock     string
	Count     int
	Positions []int // 1-індексовані номери кіл у порядку обходу
}

type Dataset struct {
	Subject    string
	Values     []int
	Source     string
	CapturedAt time.Time
	Seed       *int64 // nil, якщо seed не передавався; &0 — якщо передано 0
}

type LapAnalysisReport struct {
	VariantID            int
	VariantName          string
	Subject              string
	Unit                 string
	Source               string
	CapturedAt           time.Time
	Seed                 *int64
	Values               []int
	Count                int
	SumMs                int64
	MinMs                int
	MaxMs                int
	AvgMs                float64
	MinLapNumbers        []int // 1-індексовані номери кіл із мінімальною тривалістю
	Categories           []LapCategory
	Duplicates           []DuplicateEntry
	DuplicateChecksMatch bool
}

// FormatLapClock перетворює мілісекунди у формат хв:с (наприклад, 100000 -> "1:40").
// Залишок мілісекунд відкидається лише для компактного відображення; точні мс зберігаються окремо.
func FormatLapClock(ms int) string {
	if ms < 0 {
		ms = 0
	}
	totalSeconds := ms / 1000
	minutes := totalSeconds / 60
	seconds := totalSeconds % 60
	return fmt.Sprintf("%d:%02d", minutes, seconds)
}

// ClassifyLap повертає індекс категорії (0..3) за часом кола в мс.
func ClassifyLap(ms int) int {
	switch {
	case ms < 90000:
		return 0
	case ms < 120000:
		return 1
	case ms < 150000:
		return 2
	default:
		return 3
	}
}

func CategoryName(ms int) string {
	return categorySpecs[ClassifyLap(ms)].name
}

func NormalizeAndValidateSubject(raw string) (string, error) {
	if !utf8.ValidString(raw) {
		return "", errors.New("параметр subject містить некоректний UTF-8")
	}
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("параметр subject не може бути порожнім")
	}
	if utf8.RuneCountInString(s) > MaxSubjectLen {
		return "", fmt.Errorf("параметр subject не може перевищувати %d символів", MaxSubjectLen)
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", errors.New("параметр subject не може містити керуючі символи")
		}
	}
	return s, nil
}

func ValidateCount(count int) error {
	if count < MinCount || count > MaxCount {
		return fmt.Errorf("кількість кіл має бути в межах від %d до %d (отримано %d)", MinCount, MaxCount, count)
	}
	return nil
}

func ValidateValues(values []int) error {
	if err := ValidateCount(len(values)); err != nil {
		return err
	}
	for i, v := range values {
		if v < MinLapMs || v > MaxLapMs {
			return fmt.Errorf("коло #%d має неприпустимий час %d мс (очікується %d–%d мс)", i+1, v, MinLapMs, MaxLapMs)
		}
	}
	return nil
}

func ValidateDataset(ds Dataset) (Dataset, error) {
	cleanSubject, err := NormalizeAndValidateSubject(ds.Subject)
	if err != nil {
		return Dataset{}, err
	}
	if ds.Source != SourceGenerator {
		return Dataset{}, fmt.Errorf("непідтримуване джерело набору %q (очікується %q)", ds.Source, SourceGenerator)
	}
	if ds.CapturedAt.IsZero() {
		return Dataset{}, errors.New("час отримання набору captured_at не задано")
	}
	if err := ValidateValues(ds.Values); err != nil {
		return Dataset{}, err
	}

	valuesCopy := make([]int, len(ds.Values))
	copy(valuesCopy, ds.Values)

	var seedCopy *int64
	if ds.Seed != nil {
		v := *ds.Seed
		seedCopy = &v
	}

	return Dataset{
		Subject:    cleanSubject,
		Values:     valuesCopy,
		Source:     ds.Source,
		CapturedAt: ds.CapturedAt,
		Seed:       seedCopy,
	}, nil
}

func GenerateDataset(count int, subject string, seed *int64, capturedAt time.Time) (Dataset, error) {
	if err := ValidateCount(count); err != nil {
		return Dataset{}, err
	}
	cleanSubject, err := NormalizeAndValidateSubject(subject)
	if err != nil {
		return Dataset{}, err
	}
	if capturedAt.IsZero() {
		return Dataset{}, errors.New("час отримання набору не може бути порожнім")
	}

	var rng *rand.Rand
	var seedCopy *int64
	if seed != nil {
		v := *seed
		seedCopy = &v
		rng = rand.New(rand.NewSource(v))
	} else {
		rng = rand.New(rand.NewSource(capturedAt.UnixNano() ^ rand.Int63()))
	}

	span := MaxLapMs - MinLapMs + 1
	values := make([]int, count)
	for i := range values {
		values[i] = MinLapMs + rng.Intn(span)
	}

	return Dataset{
		Subject:    cleanSubject,
		Values:     values,
		Source:     SourceGenerator,
		CapturedAt: capturedAt,
		Seed:       seedCopy,
	}, nil
}

func Analyze(ds Dataset) (LapAnalysisReport, error) {
	clean, err := ValidateDataset(ds)
	if err != nil {
		return LapAnalysisReport{}, err
	}

	categories := make([]LapCategory, len(categorySpecs))
	for i, spec := range categorySpecs {
		categories[i] = LapCategory{
			Name:       spec.name,
			RangeLabel: spec.rangeLabel,
		}
	}

	var sum int64
	minMs := clean.Values[0]
	maxMs := clean.Values[0]

	for _, v := range clean.Values {
		sum += int64(v)
		if v < minMs {
			minMs = v
		}
		if v > maxMs {
			maxMs = v
		}
		categories[ClassifyLap(v)].Count++
	}

	minLapNumbers := make([]int, 0, 1)
	for i, v := range clean.Values {
		if v == minMs {
			minLapNumbers = append(minLapNumbers, i+1)
		}
	}

	dupsBrute := findDuplicatesBrute(clean.Values)
	dupsMap := findDuplicatesMap(clean.Values)
	match := duplicateSlicesEqual(dupsBrute, dupsMap)

	return LapAnalysisReport{
		VariantID:            VariantID,
		VariantName:          VariantName,
		Subject:              clean.Subject,
		Unit:                 UnitMs,
		Source:               clean.Source,
		CapturedAt:           clean.CapturedAt,
		Seed:                 clean.Seed,
		Values:               clean.Values,
		Count:                len(clean.Values),
		SumMs:                sum,
		MinMs:                minMs,
		MaxMs:                maxMs,
		AvgMs:                float64(sum) / float64(len(clean.Values)),
		MinLapNumbers:        minLapNumbers,
		Categories:           categories,
		Duplicates:           dupsMap,
		DuplicateChecksMatch: match,
	}, nil
}

func findDuplicatesBrute(values []int) []DuplicateEntry {
	visited := make([]bool, len(values))
	entries := make([]DuplicateEntry, 0)

	for i := 0; i < len(values); i++ {
		if visited[i] {
			continue
		}
		positions := []int{i + 1}
		for j := i + 1; j < len(values); j++ {
			if values[j] == values[i] {
				visited[j] = true
				positions = append(positions, j+1)
			}
		}
		if len(positions) > 1 {
			entries = append(entries, DuplicateEntry{
				ValueMs:   values[i],
				Clock:     FormatLapClock(values[i]),
				Count:     len(positions),
				Positions: positions,
			})
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].ValueMs < entries[j].ValueMs
	})
	return entries
}

func findDuplicatesMap(values []int) []DuplicateEntry {
	posByVal := make(map[int][]int, len(values))
	for i, v := range values {
		posByVal[v] = append(posByVal[v], i+1)
	}

	entries := make([]DuplicateEntry, 0)
	for v, positions := range posByVal {
		if len(positions) > 1 {
			entries = append(entries, DuplicateEntry{
				ValueMs:   v,
				Clock:     FormatLapClock(v),
				Count:     len(positions),
				Positions: positions,
			})
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].ValueMs < entries[j].ValueMs
	})
	return entries
}

func duplicateSlicesEqual(a, b []DuplicateEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ValueMs != b[i].ValueMs || a[i].Count != b[i].Count || len(a[i].Positions) != len(b[i].Positions) {
			return false
		}
		for j := range a[i].Positions {
			if a[i].Positions[j] != b[i].Positions[j] {
				return false
			}
		}
	}
	return true
}

func JoinInts(nums []int) string {
	parts := make([]string, len(nums))
	for i, n := range nums {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ", ")
}

func FormatConsole(r LapAnalysisReport, runMode string) string {
	var b strings.Builder

	seedText := "не задано"
	if r.Seed != nil {
		seedText = strconv.FormatInt(*r.Seed, 10)
	}

	fmt.Fprintf(&b, "Варіант %d: %s\n", r.VariantID, r.VariantName)
	fmt.Fprintf(&b, "Предметний параметр: %s\n", r.Subject)
	fmt.Fprintf(&b, "Режим запуску: %s | Походження набору: %s\n", runMode, r.Source)
	fmt.Fprintf(&b, "Час отримання (RFC 3339): %s\n", r.CapturedAt.Format(time.RFC3339Nano))
	fmt.Fprintf(&b, "Seed: %s\n\n", seedText)

	b.WriteString("Результати кіл:\n")
	for i, v := range r.Values {
		fmt.Fprintf(&b, "  Коло %2d: %s (%d %s) — %s\n", i+1, FormatLapClock(v), v, r.Unit, CategoryName(v))
	}

	fmt.Fprintf(&b, "\nСтатистика:\n")
	fmt.Fprintf(&b, "  Кількість: %d\n", r.Count)
	fmt.Fprintf(&b, "  Сума: %s (%d %s)\n", FormatLapClock(int(r.SumMs)), r.SumMs, r.Unit)
	fmt.Fprintf(&b, "  Мінімум: %s (%d %s), номери кіл: %s\n", FormatLapClock(r.MinMs), r.MinMs, r.Unit, JoinInts(r.MinLapNumbers))
	fmt.Fprintf(&b, "  Максимум: %s (%d %s)\n", FormatLapClock(r.MaxMs), r.MaxMs, r.Unit)
	fmt.Fprintf(&b, "  Середнє: %s (%.2f %s)\n", FormatLapClock(int(r.AvgMs)), r.AvgMs, r.Unit)

	b.WriteString("\nКатегорії:\n")
	for _, c := range r.Categories {
		fmt.Fprintf(&b, "  %-20s (%s): %d\n", c.Name, c.RangeLabel, c.Count)
	}

	b.WriteString("\nПовтори:\n")
	if len(r.Duplicates) == 0 {
		b.WriteString("  Повторів не виявлено.\n")
	} else {
		for _, d := range r.Duplicates {
			fmt.Fprintf(&b, "  %s (%d %s): %d раз(и), кола: %s\n", d.Clock, d.ValueMs, r.Unit, d.Count, JoinInts(d.Positions))
		}
	}
	if r.DuplicateChecksMatch {
		b.WriteString("  Перевірка O(n^2) і O(n): результати збігаються.\n")
	} else {
		b.WriteString("  Перевірка O(n^2) і O(n): УВАГА — результати різняться.\n")
	}

	return b.String()
}
