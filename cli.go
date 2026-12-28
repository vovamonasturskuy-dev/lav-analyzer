package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/vovamonasturskuy-dev/lav-analyzer/analyzer"
	"github.com/vovamonasturskuy-dev/lav-analyzer/report"
	"github.com/vovamonasturskuy-dev/lav-analyzer/storage"
)

const (
	exitOK         = 0
	exitRuntimeErr = 1
	exitCLIErr     = 2

	appVersion = "1.2.0 (ЛР № 4, варіант 17)"
)

type deps struct {
	stdout io.Writer
	stderr io.Writer
	now    func() time.Time
}

type namedPath struct {
	label string
	path  string
}

func run(args []string, d deps) int {
	if len(args) == 0 {
		fmt.Fprintln(d.stderr, "Помилка: не вказано підкоманду. Використовуйте: analyze, help або version.")
		return exitCLIErr
	}

	switch args[0] {
	case "help", "-h", "--help":
		if len(args) > 1 {
			if len(args) == 2 && args[1] == "analyze" {
				fmt.Fprint(d.stdout, analyzeHelpText())
				return exitOK
			}
			fmt.Fprintf(d.stderr, "Помилка: зайві аргументи для help: %s\n", strings.Join(args[1:], " "))
			return exitCLIErr
		}
		fmt.Fprint(d.stdout, generalHelpText())
		return exitOK

	case "version":
		if len(args) > 1 {
			fmt.Fprintf(d.stderr, "Помилка: команда version не приймає аргументів: %s\n", strings.Join(args[1:], " "))
			return exitCLIErr
		}
		fmt.Fprintf(d.stdout, "lav-analyzer %s\n", appVersion)
		return exitOK

	case "analyze":
		return runAnalyze(args[1:], d)

	default:
		fmt.Fprintf(d.stderr, "Помилка: невідома підкоманда %q. Доступні: analyze, help, version.\n", args[0])
		return exitCLIErr
	}
}

func checkDistinctPaths(paths []namedPath) error {
	for i := 0; i < len(paths); i++ {
		for j := i + 1; j < len(paths); j++ {
			same, err := storage.SamePath(paths[i].path, paths[j].path)
			if err != nil {
				return fmt.Errorf("помилка перевірки шляхів: %w", err)
			}
			if same {
				return fmt.Errorf("шляхи %s і %s не можуть збігатися", paths[i].label, paths[j].label)
			}
		}
	}
	return nil
}

func runAnalyze(args []string, d deps) int {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var (
		mode           string
		count          int
		subject        string
		seed           int64
		savePath       string
		inputPath      string
		reportPath     string
		jsonReportPath string
	)

	fs.StringVar(&mode, "mode", "online", "Режим роботи: online або offline")
	fs.IntVar(&count, "count", 0, "Кількість кіл (5..100, лише online)")
	fs.StringVar(&subject, "subject", "", "Назва сесії або пілота (лише online)")
	fs.Int64Var(&seed, "seed", 0, "Необов'язковий seed генератора (лише online)")
	fs.StringVar(&savePath, "save", "", "Шлях нового JSON-файла набору (лише online)")
	fs.StringVar(&inputPath, "input", "", "Шлях JSON-файла для читання (лише offline; типово dataset.json)")
	fs.StringVar(&reportPath, "report", "", "Шлях нового HTML-звіту")
	fs.StringVar(&jsonReportPath, "json-report", "", "Шлях нового JSON-звіту (пілот, найкращий час, відставання по колах)")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(d.stdout, analyzeHelpText())
			return exitOK
		}
		fmt.Fprintf(d.stderr, "Помилка аргументів analyze: %v\nВикористайте 'analyze -h' для довідки.\n", err)
		return exitCLIErr
	}

	if fs.NArg() > 0 {
		fmt.Fprintf(d.stderr, "Помилка: зайві позиційні аргументи: %s\n", strings.Join(fs.Args(), " "))
		return exitCLIErr
	}

	seen := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		seen[f.Name] = true
	})

	if seen["mode"] {
		if mode != "online" && mode != "offline" {
			fmt.Fprintf(d.stderr, "Помилка: невідомий режим %q (дозволено лише online або offline).\n", mode)
			return exitCLIErr
		}
	} else {
		mode = "online"
	}

	if seen["save"] && strings.TrimSpace(savePath) == "" {
		fmt.Fprintln(d.stderr, "Помилка: прапорець --save не може мати порожній шлях.")
		return exitCLIErr
	}
	if seen["input"] && strings.TrimSpace(inputPath) == "" {
		fmt.Fprintln(d.stderr, "Помилка: прапорець --input не може мати порожній шлях.")
		return exitCLIErr
	}
	if seen["report"] && strings.TrimSpace(reportPath) == "" {
		fmt.Fprintln(d.stderr, "Помилка: прапорець --report не може мати порожній шлях.")
		return exitCLIErr
	}
	if seen["json-report"] && strings.TrimSpace(jsonReportPath) == "" {
		fmt.Fprintln(d.stderr, "Помилка: прапорець --json-report не може мати порожній шлях.")
		return exitCLIErr
	}

	var ds analyzer.Dataset
	var err error

	if mode == "online" {
		if seen["input"] {
			fmt.Fprintln(d.stderr, "Помилка: прапорець --input заборонений у режимі online.")
			return exitCLIErr
		}
		if !seen["count"] {
			fmt.Fprintln(d.stderr, "Помилка: у режимі online обов'язковий прапорець --count (5..100).")
			return exitCLIErr
		}
		if !seen["subject"] {
			fmt.Fprintln(d.stderr, "Помилка: у режимі online обов'язковий прапорець --subject.")
			return exitCLIErr
		}
		if err := analyzer.ValidateCount(count); err != nil {
			fmt.Fprintf(d.stderr, "Помилка: %v\n", err)
			return exitCLIErr
		}
		if _, err := analyzer.NormalizeAndValidateSubject(subject); err != nil {
			fmt.Fprintf(d.stderr, "Помилка: %v\n", err)
			return exitCLIErr
		}

		var paths []namedPath
		if seen["save"] {
			paths = append(paths, namedPath{label: "--save", path: savePath})
		}
		if seen["report"] {
			paths = append(paths, namedPath{label: "--report", path: reportPath})
		}
		if seen["json-report"] {
			paths = append(paths, namedPath{label: "--json-report", path: jsonReportPath})
		}
		if err := checkDistinctPaths(paths); err != nil {
			fmt.Fprintf(d.stderr, "Помилка: %v.\n", err)
			return exitCLIErr
		}

		var seedPtr *int64
		if seen["seed"] {
			v := seed
			seedPtr = &v
		}

		ds, err = analyzer.GenerateDataset(count, subject, seedPtr, d.now())
		if err != nil {
			fmt.Fprintf(d.stderr, "Помилка генерації набору: %v\n", err)
			return exitRuntimeErr
		}
	} else {
		// offline
		if seen["count"] {
			fmt.Fprintln(d.stderr, "Помилка: прапорець --count заборонений у режимі offline.")
			return exitCLIErr
		}
		if seen["subject"] {
			fmt.Fprintln(d.stderr, "Помилка: прапорець --subject заборонений у режимі offline.")
			return exitCLIErr
		}
		if seen["seed"] {
			fmt.Fprintln(d.stderr, "Помилка: прапорець --seed заборонений у режимі offline.")
			return exitCLIErr
		}
		if seen["save"] {
			fmt.Fprintln(d.stderr, "Помилка: прапорець --save заборонений у режимі offline.")
			return exitCLIErr
		}

		if !seen["input"] {
			inputPath = storage.DefaultDatasetPath
		}

		paths := []namedPath{{label: "--input", path: inputPath}}
		if seen["report"] {
			paths = append(paths, namedPath{label: "--report", path: reportPath})
		}
		if seen["json-report"] {
			paths = append(paths, namedPath{label: "--json-report", path: jsonReportPath})
		}
		if err := checkDistinctPaths(paths); err != nil {
			fmt.Fprintf(d.stderr, "Помилка: %v.\n", err)
			return exitCLIErr
		}

		ds, err = storage.LoadDatasetFile(inputPath)
		if err != nil {
			fmt.Fprintf(d.stderr, "Помилка читання офлайн-набору: %v\n", err)
			return exitRuntimeErr
		}
	}

	res, err := analyzer.Analyze(ds)
	if err != nil {
		fmt.Fprintf(d.stderr, "Помилка аналізу даних: %v\n", err)
		return exitRuntimeErr
	}

	// Повністю готуємо всі вихідні файли в пам'яті до будь-якого запису на диск.
	generatedAt := d.now()

	var jsonBytes []byte
	if seen["save"] {
		jsonBytes, err = storage.EncodeDataset(ds)
		if err != nil {
			fmt.Fprintf(d.stderr, "Помилка підготовки JSON: %v\n", err)
			return exitRuntimeErr
		}
	}

	var jsonReportBytes []byte
	if seen["json-report"] {
		jsonRep := report.BuildJSONReport(res, generatedAt)
		jsonReportBytes, err = report.MarshalJSONReport(jsonRep)
		if err != nil {
			fmt.Fprintf(d.stderr, "Помилка підготовки JSON-звіту: %v\n", err)
			return exitRuntimeErr
		}
	}

	var htmlBytes []byte
	if seen["report"] {
		var buf bytes.Buffer
		view := report.BuildView(res, mode, generatedAt)
		if err := report.Render(&buf, view); err != nil {
			fmt.Fprintf(d.stderr, "Помилка формування HTML-звіту: %v\n", err)
			return exitRuntimeErr
		}
		htmlBytes = buf.Bytes()
	}

	// Записуємо файли (спочатку JSON набору, далі JSON-звіт, потім HTML-звіт).
	created := make([]string, 0, 3)

	if seen["save"] {
		if err := storage.WriteNewFile(savePath, jsonBytes); err != nil {
			fmt.Fprintf(d.stderr, "Помилка збереження JSON: %v\n", err)
			return exitRuntimeErr
		}
		created = append(created, savePath)
	}

	if seen["json-report"] {
		if err := storage.WriteNewFile(jsonReportPath, jsonReportBytes); err != nil {
			if len(created) > 0 {
				fmt.Fprintf(d.stderr, "Помилка збереження JSON-звіту: %v. Увага: уже створено файли: %s.\n", err, strings.Join(created, ", "))
			} else {
				fmt.Fprintf(d.stderr, "Помилка збереження JSON-звіту: %v\n", err)
			}
			return exitRuntimeErr
		}
		created = append(created, jsonReportPath)
	}

	if seen["report"] {
		if err := storage.WriteNewFile(reportPath, htmlBytes); err != nil {
			if len(created) > 0 {
				fmt.Fprintf(d.stderr, "Помилка збереження HTML-звіту: %v. Увага: уже створено файли: %s.\n", err, strings.Join(created, ", "))
			} else {
				fmt.Fprintf(d.stderr, "Помилка збереження HTML-звіту: %v\n", err)
			}
			return exitRuntimeErr
		}
		created = append(created, reportPath)
	}

	fmt.Fprint(d.stdout, analyzer.FormatConsole(res, mode))
	if seen["save"] {
		fmt.Fprintf(d.stdout, "\nJSON збережено у: %s\n", savePath)
	}
	if seen["json-report"] {
		fmt.Fprintf(d.stdout, "JSON-звіт збережено у: %s\n", jsonReportPath)
	}
	if seen["report"] {
		fmt.Fprintf(d.stdout, "HTML-звіт збережено у: %s\n", reportPath)
	}
	return exitOK
}

func generalHelpText() string {
	return `lav-analyzer — аналізатор часу кола у Формулі-1 (Варіант 17, ЛР № 4)

Використання:
  lav-analyzer analyze [прапорці]
  lav-analyzer help [analyze]
  lav-analyzer version

Підкоманди:
  analyze   Запуск аналізу в режимі online (генератор) або offline (з JSON-файла)
  help      Показати довідку
  version   Показати версію програми

Коди завершення:
  0 — успіх
  1 — помилка генератора, читання, даних, шаблона або запису
  2 — помилка аргументів CLI

Для докладної інформації виконайте: lav-analyzer analyze -h
`
}

func analyzeHelpText() string {
	return `Використання:
  lav-analyzer analyze [прапорці]

Режими роботи (--mode):
  online   (за замовчуванням) — генерація нового навчального набору
           Обов'язкові: --count (5..100), --subject (непорожній, до 100 символів)
           Необов'язкові: --seed, --save PATH, --json-report PATH, --report PATH
           Заборонений: --input

  offline  — повторний аналіз набору з JSON-файла без виклику генератора
           Необов'язкові: --input PATH (типово dataset.json відносно поточного каталогу), --json-report PATH, --report PATH
           Заборонені: --count, --subject, --seed, --save

Правила безпеки файлів:
  - Наявні файли не перезаписуються (створюються через O_CREATE|O_EXCL).
  - Для повторного запису вкажіть нове ім'я файла.
  - Відсутні батьківські каталоги неявно не створюються.
  - Ліміт читання JSON: 1 MiB (1 048 576 байтів).
  - Порожні явно передані шляхи та однакові шляхи виводу відхиляються.

Приклади:
  lav-analyzer analyze --count 20 --subject "Гран-прі Монако" --seed 42
  lav-analyzer analyze --mode online --count 20 --subject "Гран-прі Монако" --seed 42 --save dataset.json --report report-online.html
  lav-analyzer analyze --mode offline
  lav-analyzer analyze --mode offline --input dataset.json --json-report report-export.json
  lav-analyzer analyze --mode offline --input dataset.json --report report-offline.html
`
}
