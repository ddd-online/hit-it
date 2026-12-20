package market

import (
	"math"
	"strconv"
	"strings"
)

func ToFloat(v any) *float64 {
	switch value := v.(type) {
	case nil:
		return nil
	case float64:
		return &value
	case float32:
		f := float64(value)
		return &f
	case int:
		f := float64(value)
		return &f
	case int64:
		f := float64(value)
		return &f
	case jsonNumber:
		f, err := strconv.ParseFloat(string(value), 64)
		if err != nil {
			return nil
		}
		return &f
	case string:
		text := strings.TrimSpace(strings.ReplaceAll(value, ",", ""))
		if text == "" || text == "-" {
			return nil
		}
		f, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil
		}
		return &f
	default:
		return nil
	}
}

// jsonNumber 避免引入 encoding/json 的循环依赖，调用方也可直接传 json.Number。
type jsonNumber string

func ToInt(v any) *int {
	switch value := v.(type) {
	case nil:
		return nil
	case int:
		return &value
	case int64:
		i := int(value)
		return &i
	case float64:
		i := int(value)
		return &i
	case string:
		text := strings.TrimSpace(strings.ReplaceAll(value, ",", ""))
		if text == "" || text == "-" {
			return nil
		}
		if i, err := strconv.Atoi(text); err == nil {
			return &i
		}
		if f, err := strconv.ParseFloat(text, 64); err == nil {
			i := int(f)
			return &i
		}
	}
	return nil
}

func ToString(v any) string {
	if v == nil {
		return ""
	}
	if text, ok := v.(string); ok {
		return strings.TrimSpace(text)
	}
	return strings.TrimSpace(strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(
		strconv.FormatFloat(ToFloat64(v), 'f', -1, 64), "\n", ""), "\r", "")))
}

func ToFloat64(v any) float64 {
	if value := ToFloat(v); value != nil {
		return *value
	}
	return 0
}

func Round(value float64, digits int) *float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return nil
	}
	scale := math.Pow10(digits)
	rounded := math.Round(value*scale) / scale
	return &rounded
}

func RoundValue(value float64, digits int) float64 {
	scale := math.Pow10(digits)
	return math.Round(value*scale) / scale
}

func Ptr[T any](value T) *T {
	return &value
}

func StringPtrOrNil(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" || value == "-" {
		return nil
	}
	return &value
}

func InferSecCode(digits string) string {
	digits = strings.TrimSpace(digits)
	if len(digits) != 6 {
		return ""
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return ""
		}
	}
	if digits[0] == '6' {
		return "sh" + digits
	}
	if digits[0] == '4' || digits[0] == '8' || strings.HasPrefix(digits, "92") {
		return "bj" + digits
	}
	return "sz" + digits
}

func IsBJCode(digits string) bool {
	return strings.HasPrefix(digits, "92") || (len(digits) > 0 && (digits[0] == '4' || digits[0] == '8'))
}

func ToSecCode(market string, digits string) string {
	if market == "1" {
		return "sh" + digits
	}
	if strings.HasPrefix(digits, "92") || (len(digits) > 0 && (digits[0] == '4' || digits[0] == '8')) {
		return "bj" + digits
	}
	return "sz" + digits
}

func ClearDuplicateGain10(rows []map[string]any) bool {
	pairs := make([][2]float64, 0)
	for _, row := range rows {
		five := ToFloat(row["change5_pct"])
		ten := ToFloat(row["change10_pct"])
		if five != nil && ten != nil {
			pairs = append(pairs, [2]float64{*five, *ten})
		}
	}
	duplicate := len(pairs) >= 2
	if duplicate {
		for _, pair := range pairs {
			if pair[0] != pair[1] {
				duplicate = false
				break
			}
		}
	}
	if duplicate {
		for _, row := range rows {
			row["change10_pct"] = nil
			row["change10_duplicate"] = true
		}
	}
	return duplicate
}

func SliceFloat(values []*float64) []float64 {
	out := make([]float64, 0, len(values))
	for _, value := range values {
		if value != nil {
			out = append(out, *value)
		}
	}
	return out
}

func PctChange(now, before *float64) *float64 {
	if now == nil || before == nil || *before == 0 {
		return nil
	}
	return Round((*now / *before - 1)*100, 2)
}
