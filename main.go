package main

import (
	"errors"
	"f1-lap-analyzer/analyzer"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/compilyator/VNTU_GoLang/labs/Lab2Data/f1laps"
)

const (
	appName        = "fl-lap-analyzer"
	appVersion     = "0.3.0"
	variantNumber  = 17
	variantTitle   = "Час кола у Формулі-1"
	maxSubjectRune = 100

	exitOK       = 0
	exitDataErr  = 1
	exitUsageErr = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printHelp(stderr)
		return exitUsageErr
	}

	switch args[0] {
	case "help", "-h", "--help":
		if len(args) > 1 {
			fmt.Fprintf(stderr, "Помилка: зайві аргументи для help: %v\n", args[1:])
			return exitUsageErr
		}
		printHelp(stdout)
		return exitOK

	case "version", "--version", "-v":
		if len(args) > 1 {
			fmt.Fprintf(stderr, "Помилка: зайві аргументи для version: %v\n", args[1:])
			return exitUsageErr
		}
		fmt.Fprintf(stdout, "%s %s (Варіант %d: %s)\n", appName, appVersion, variantNumber, variantTitle)
		return exitOK

	case "analyze":
		return runAnalyze(args[1:], stdout, stderr)

	default:
		fmt.Fprintf(stderr, "Помилка: невідома підкоманда %q.\n", args[0])
		printHelp(stderr)
		return exitUsageErr
	}
}

func runAnalyze(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var count int
	var subject string
	var seed int64
	var hasSeed bool

	fs.IntVar(&count, "count", 0, "кількість кіл (5..100)")
	fs.StringVar(&subject, "subject", "", "ідентифікатор/ім'я пілота (до 100 символів)")
	fs.Func("seed", "необов'язковий числовий seed для генератора", func(val string) error {
		var parsed int64
		if _, err := fmt.Sscanf(val, "%d", &parsed); err != nil {
			return errors.New("очікується ціле число")
		}
		seed = parsed
		hasSeed = true
		return nil
	})

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsageErr
	}

	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "Помилка: зайві позиційні аргументи: %v\n", fs.Args())
		return exitUsageErr
	}

	cleanSubject := strings.TrimSpace(subject)
	if cleanSubject == "" {
		fmt.Fprintln(stderr, "Помилка: обов'язковий параметр --subject не може бути порожнім.")
		return exitUsageErr
	}
	if utf8.RuneCountInString(cleanSubject) > maxSubjectRune {
		fmt.Fprintf(stderr, "Помилка: --subject перевищує %d символів.\n", maxSubjectRune)
		return exitUsageErr
	}

	cfg, err := analyzer.NewLapAnalysisConfig(count, cleanSubject, seed, hasSeed)
	if err != nil {
		fmt.Fprintf(stderr, "Помилка параметрів: %v\n", err)
		return exitUsageErr
	}

	rawLaps, err := generateLaps(cfg)
	if err != nil {
		fmt.Fprintf(stderr, "Помилка генератора: %v\n", err)
		return exitDataErr
	}

	report, err := analyzer.AnalyzeLaps(cfg, rawLaps)
	if err != nil {
		fmt.Fprintf(stderr, "Помилка аналізу даних: %v\n", err)
		return exitDataErr
	}

	fmt.Fprint(stdout, report.FormatReport())
	return exitOK
}

func generateLaps(cfg analyzer.LapAnalysisConfig) ([]int, error) {
	if cfg.HasSeed() {
		// У методичці точне ім'я seeded-функції пакета варіанта не вказане;
		// перевір у локальному fllaps сигнатуру (наприклад, GenerateWithSeed) перед увімкненням.
		return nil, fmt.Errorf("генерація з --seed=%d потребує перевірки API пакета fllaps", cfg.Seed())
	}
	return f1laps.Generate(cfg.LapCount(), cfg.DriverID())
}

func printHelp(w io.Writer) {
	fmt.Fprintf(w, "%s — Варіант %d: %s\n\n", appName, variantNumber, variantTitle)
	fmt.Fprintln(w, "Використання:")
	fmt.Fprintln(w, "  analyze --count <5..100> --subject <пілот> [--seed <N>]")
	fmt.Fprintln(w, "  help")
	fmt.Fprintln(w, "  version")
}
