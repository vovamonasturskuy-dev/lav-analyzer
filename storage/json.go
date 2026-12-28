package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/vovamonasturskuy-dev/lav-analyzer/analyzer"
)

const (
	SchemaVersion      = 1
	MaxJSONBytes       = 1 << 20 // 1 MiB (1 048 576 байтів)
	DefaultDatasetPath = "dataset.json"
)

type datasetWriteDTO struct {
	SchemaVersion int    `json:"schema_version"`
	Variant       int    `json:"variant"`
	Subject       string `json:"subject"`
	Unit          string `json:"unit"`
	Source        string `json:"source"`
	CapturedAt    string `json:"captured_at"`
	Seed          *int64 `json:"seed,omitempty"`
	Count         int    `json:"count"`
	Values        []int  `json:"values"`
}

type datasetReadDTO struct {
	SchemaVersion *int            `json:"schema_version"`
	Variant       *int            `json:"variant"`
	Subject       *string         `json:"subject"`
	Unit          *string         `json:"unit"`
	Source        *string         `json:"source"`
	CapturedAt    *string         `json:"captured_at"`
	Seed          json.RawMessage `json:"seed"`
	Count         *int            `json:"count"`
	Values        []*int          `json:"values"`
}

func EncodeDataset(ds analyzer.Dataset) ([]byte, error) {
	clean, err := analyzer.ValidateDataset(ds)
	if err != nil {
		return nil, fmt.Errorf("неможливо серіалізувати некоректний набір: %w", err)
	}

	dto := datasetWriteDTO{
		SchemaVersion: SchemaVersion,
		Variant:       analyzer.VariantID,
		Subject:       clean.Subject,
		Unit:          analyzer.UnitMs,
		Source:        clean.Source,
		CapturedAt:    clean.CapturedAt.Format(time.RFC3339Nano),
		Seed:          clean.Seed,
		Count:         len(clean.Values),
		Values:        clean.Values,
	}

	data, err := json.MarshalIndent(dto, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("помилка серіалізації JSON: %w", err)
	}
	data = append(data, '\n')
	if len(data) > MaxJSONBytes {
		return nil, fmt.Errorf("зформований JSON перевищує ліміт %d байтів (1 MiB)", MaxJSONBytes)
	}
	return data, nil
}

func DecodeDataset(data []byte) (analyzer.Dataset, error) {
	if len(data) > MaxJSONBytes {
		return analyzer.Dataset{}, fmt.Errorf("розмір JSON перевищує ліміт %d байтів (1 MiB)", MaxJSONBytes)
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	var dto datasetReadDTO
	if err := dec.Decode(&dto); err != nil {
		if errors.Is(err, io.EOF) {
			return analyzer.Dataset{}, errors.New("JSON-файл порожній")
		}
		return analyzer.Dataset{}, fmt.Errorf("помилка розбору JSON: %w", err)
	}

	// Вимагаємо рівно один JSON-документ (пробіли після нього дозволено).
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return analyzer.Dataset{}, errors.New("JSON-файл повинен містити рівно один документ без зайвих даних після нього")
	}

	if dto.SchemaVersion == nil {
		return analyzer.Dataset{}, errors.New("відсутнє обов'язкове поле schema_version")
	}
	if *dto.SchemaVersion != SchemaVersion {
		return analyzer.Dataset{}, fmt.Errorf("непідтримувана версія схеми %d (очікується %d)", *dto.SchemaVersion, SchemaVersion)
	}

	if dto.Variant == nil {
		return analyzer.Dataset{}, errors.New("відсутнє обов'язкове поле variant")
	}
	if *dto.Variant != analyzer.VariantID {
		return analyzer.Dataset{}, fmt.Errorf("невідповідний варіант %d (очікується %d)", *dto.Variant, analyzer.VariantID)
	}

	if dto.Subject == nil {
		return analyzer.Dataset{}, errors.New("відсутнє обов'язкове поле subject")
	}
	if dto.Unit == nil {
		return analyzer.Dataset{}, errors.New("відсутнє обов'язкове поле unit")
	}
	if *dto.Unit != analyzer.UnitMs {
		return analyzer.Dataset{}, fmt.Errorf("непідтримувана одиниця вимірювання %q (очікується %q)", *dto.Unit, analyzer.UnitMs)
	}

	if dto.Source == nil {
		return analyzer.Dataset{}, errors.New("відсутнє обов'язкове поле source")
	}
	if *dto.Source != analyzer.SourceGenerator {
		return analyzer.Dataset{}, fmt.Errorf("непідтримуване походження набору %q (очікується %q)", *dto.Source, analyzer.SourceGenerator)
	}

	if dto.CapturedAt == nil {
		return analyzer.Dataset{}, errors.New("відсутнє обов'язкове поле captured_at")
	}
	rawTime := *dto.CapturedAt
	if rawTime == "" || strings.TrimSpace(rawTime) != rawTime {
		return analyzer.Dataset{}, errors.New("поле captured_at має бути коректним часом у форматі RFC 3339 із часовим поясом")
	}
	capturedAt, err := time.Parse(time.RFC3339Nano, rawTime)
	if err != nil {
		return analyzer.Dataset{}, fmt.Errorf("некоректний формат часу captured_at (%q): %w", rawTime, err)
	}

	var seedPtr *int64
	if rawSeed := strings.TrimSpace(string(dto.Seed)); rawSeed != "" {
		if rawSeed == "null" {
			return analyzer.Dataset{}, errors.New("поле seed не може бути null (пропустіть його, якщо seed не використовувався)")
		}
		parsedSeed, err := strconv.ParseInt(rawSeed, 10, 64)
		if err != nil {
			return analyzer.Dataset{}, fmt.Errorf("поле seed має бути цілим числом (отримано %s)", rawSeed)
		}
		seedPtr = &parsedSeed
	}

	if dto.Values == nil {
		return analyzer.Dataset{}, errors.New("відсутнє обов'язкове поле values")
	}
	values := make([]int, len(dto.Values))
	for i, v := range dto.Values {
		if v == nil {
			return analyzer.Dataset{}, fmt.Errorf("елемент values[%d] не може бути null", i)
		}
		values[i] = *v
	}

	if dto.Count == nil {
		return analyzer.Dataset{}, errors.New("відсутнє обов'язкове поле count")
	}
	if *dto.Count != len(values) {
		return analyzer.Dataset{}, fmt.Errorf("поле count (%d) не збігається з довжиною values (%d)", *dto.Count, len(values))
	}

	return analyzer.ValidateDataset(analyzer.Dataset{
		Subject:    *dto.Subject,
		Values:     values,
		Source:     *dto.Source,
		CapturedAt: capturedAt,
		Seed:       seedPtr,
	})
}

func ReadDataset(r io.Reader) (analyzer.Dataset, error) {
	limited := io.LimitReader(r, MaxJSONBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return analyzer.Dataset{}, fmt.Errorf("помилка читання JSON-потоку: %w", err)
	}
	if len(data) > MaxJSONBytes {
		return analyzer.Dataset{}, fmt.Errorf("розмір JSON перевищує ліміт %d байтів (1 MiB)", MaxJSONBytes)
	}
	return DecodeDataset(data)
}

func LoadDatasetFile(path string) (analyzer.Dataset, error) {
	info, err := os.Stat(path)
	if err != nil {
		return analyzer.Dataset{}, fmt.Errorf("не вдалося відкрити файл %q: %w", path, err)
	}
	if info.IsDir() {
		return analyzer.Dataset{}, fmt.Errorf("шлях %q вказує на каталог, а не на файл", path)
	}

	f, err := os.Open(path)
	if err != nil {
		return analyzer.Dataset{}, fmt.Errorf("не вдалося відкрити файл %q для читання: %w", path, err)
	}

	ds, readErr := ReadDataset(f)
	closeErr := f.Close()
	if readErr != nil {
		return analyzer.Dataset{}, fmt.Errorf("некоректний вхідний файл %q: %w", path, readErr)
	}
	if closeErr != nil {
		return analyzer.Dataset{}, fmt.Errorf("помилка закриття файла %q: %w", path, closeErr)
	}
	return ds, nil
}

// WriteNewFile створює новий файл із забороною перезапису (O_CREATE|O_EXCL).
// Батьківські каталоги неявно не створюються; у разі збою запису неповний файл прибирається.
func WriteNewFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("файл %q уже існує; перезапис заборонено", path)
		}
		return fmt.Errorf("не вдалося створити файл %q: %w", path, err)
	}

	n, writeErr := f.Write(data)
	if writeErr == nil && n != len(data) {
		writeErr = io.ErrShortWrite
	}
	closeErr := f.Close()

	if writeErr != nil || closeErr != nil {
		var errs []error
		if writeErr != nil {
			errs = append(errs, fmt.Errorf("не вдалося записати файл %q: %w", path, writeErr))
		}
		if closeErr != nil {
			errs = append(errs, fmt.Errorf("не вдалося закрити файл %q: %w", path, closeErr))
		}
		if rmErr := os.Remove(path); rmErr != nil {
			errs = append(errs, fmt.Errorf("не вдалося прибрати неповний файл %q: %w", path, rmErr))
		}
		return errors.Join(errs...)
	}
	return nil
}

func SamePath(a, b string) (bool, error) {
	absA, err := filepath.Abs(filepath.Clean(a))
	if err != nil {
		return false, fmt.Errorf("не вдалося нормалізувати шлях %q: %w", a, err)
	}
	absB, err := filepath.Abs(filepath.Clean(b))
	if err != nil {
		return false, fmt.Errorf("не вдалося нормалізувати шлях %q: %w", b, err)
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(absA, absB), nil
	}
	return absA == absB, nil
}
