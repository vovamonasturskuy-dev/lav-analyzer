package report

import (
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/vovamonasturskuy-dev/lav-analyzer/analyzer"
)

//go:embed report.html.tmpl
var defaultTemplateText string

type LapRow struct {
	Position int
	ValueMs  int
	Clock    string
	Category string
	IsMin    bool
}

type CategoryRow struct {
	Name       string
	RangeLabel string
	Count      int
	ShareText  string
}

type DuplicateRow struct {
	ValueMs       int
	Clock         string
	Count         int
	PositionsText string
}

type ReportView struct {
	Title                string
	VariantID            int
	VariantName          string
	Subject              string
	Source               string
	RunMode              string
	CapturedAt           string
	GeneratedAt          string
	SeedText             string
	Unit                 string
	Count                int
	SumMs                int64
	SumClock             string
	MinMs                int
	MinClock             string
	MinLapNumbersText    string
	MaxMs                int
	MaxClock             string
	AvgMsText            string
	AvgClock             string
	Laps                 []LapRow
	Categories           []CategoryRow
	HasDuplicates        bool
	Duplicates           []DuplicateRow
	DuplicateChecksMatch bool
}

func BuildView(res analyzer.LapAnalysisReport, runMode string, generatedAt time.Time) ReportView {
	seedText := "не задано"
	if res.Seed != nil {
		seedText = strconv.FormatInt(*res.Seed, 10)
	}

	laps := make([]LapRow, len(res.Values))
	for i, v := range res.Values {
		laps[i] = LapRow{
			Position: i + 1,
			ValueMs:  v,
			Clock:    analyzer.FormatLapClock(v),
			Category: analyzer.CategoryName(v),
			IsMin:    v == res.MinMs,
		}
	}

	categories := make([]CategoryRow, len(res.Categories))
	for i, c := range res.Categories {
		share := 0.0
		if res.Count > 0 {
			share = float64(c.Count) * 100.0 / float64(res.Count)
		}
		categories[i] = CategoryRow{
			Name:       c.Name,
			RangeLabel: c.RangeLabel,
			Count:      c.Count,
			ShareText:  fmt.Sprintf("%.1f%%", share),
		}
	}

	dups := make([]DuplicateRow, len(res.Duplicates))
	for i, d := range res.Duplicates {
		dups[i] = DuplicateRow{
			ValueMs:       d.ValueMs,
			Clock:         d.Clock,
			Count:         d.Count,
			PositionsText: analyzer.JoinInts(d.Positions),
		}
	}

	return ReportView{
		Title:                "Аналіз часу кіл у Формулі-1",
		VariantID:            res.VariantID,
		VariantName:          res.VariantName,
		Subject:              res.Subject,
		Source:               res.Source,
		RunMode:              strings.TrimSpace(runMode),
		CapturedAt:           res.CapturedAt.Format(time.RFC3339Nano),
		GeneratedAt:          generatedAt.Format(time.RFC3339),
		SeedText:             seedText,
		Unit:                 res.Unit,
		Count:                res.Count,
		SumMs:                res.SumMs,
		SumClock:             analyzer.FormatLapClock(int(res.SumMs)),
		MinMs:                res.MinMs,
		MinClock:             analyzer.FormatLapClock(res.MinMs),
		MinLapNumbersText:    analyzer.JoinInts(res.MinLapNumbers),
		MaxMs:                res.MaxMs,
		MaxClock:             analyzer.FormatLapClock(res.MaxMs),
		AvgMsText:            fmt.Sprintf("%.2f", res.AvgMs),
		AvgClock:             analyzer.FormatLapClock(int(res.AvgMs)),
		Laps:                 laps,
		Categories:           categories,
		HasDuplicates:        len(dups) > 0,
		Duplicates:           dups,
		DuplicateChecksMatch: res.DuplicateChecksMatch,
	}
}

func Render(w io.Writer, view ReportView) error {
	return RenderWithTemplate(w, view, defaultTemplateText)
}

func RenderWithTemplate(w io.Writer, view ReportView, tmplText string) error {
	tmpl, err := template.New("report").Option("missingkey=error").Parse(tmplText)
	if err != nil {
		return fmt.Errorf("помилка розбору HTML-шаблона: %w", err)
	}
	if err := tmpl.Execute(w, view); err != nil {
		return fmt.Errorf("помилка виконання HTML-шаблона: %w", err)
	}
	return nil
}
