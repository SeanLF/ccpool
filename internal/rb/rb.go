package rb

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
)

func ParseObject(b []byte) map[string]any {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}

	if _, err := dec.Token(); err != io.EOF {
		return nil
	}
	return m
}

func Num(v any) (float64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	f, err := n.Float64()
	return f, err == nil
}

func RoundToInt(f float64) int { return int(math.Round(f)) }

func Round1(f float64) float64 { return math.Round(f*10) / 10 }

func RoundN(f float64, n int) float64 {
	p := math.Pow(10, float64(n))
	return math.Round(f*p) / p
}

func Fmt1(f float64) string { return strconv.FormatFloat(Round1(f), 'f', 1, 64) }

func ToI(s string) int {
	s = strings.TrimLeft(s, " \t\n\r\f\v")
	i, sign := 0, 1
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		if s[i] == '-' {
			sign = -1
		}
		i++
	}
	var digits []byte
	lastDigit := false
	for i < len(s) {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			digits = append(digits, c)
			lastDigit = true
			i++
		case c == '_' && lastDigit && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9':

			lastDigit = false
			i++
		default:
			i = len(s)
		}
	}
	if len(digits) == 0 {
		return 0
	}
	n, err := strconv.Atoi(string(digits))
	if err != nil {
		return 0
	}
	return sign * n
}

func ToF(s string) float64 {
	s = strings.TrimLeft(s, " \t\n\r\f\v")
	end := floatPrefixLen(s)
	if end == 0 {
		return 0.0
	}

	clean := strings.ReplaceAll(s[:end], "_", "")
	f, err := strconv.ParseFloat(clean, 64)
	if err != nil {

		if errors.Is(err, strconv.ErrRange) {
			return f
		}
		return 0.0
	}
	return f
}

func floatPrefixLen(s string) int {
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digitsBefore := 0
	for i < len(s) && (isDigit(s[i]) || (s[i] == '_' && digitsBefore > 0)) {
		if isDigit(s[i]) {
			digitsBefore++
		}
		i++
	}
	digitsAfter := 0
	if i < len(s) && s[i] == '.' {
		j := i + 1
		for j < len(s) && (isDigit(s[j]) || (s[j] == '_' && digitsAfter > 0)) {
			if isDigit(s[j]) {
				digitsAfter++
			}
			j++
		}
		if digitsAfter > 0 {
			i = j
		}
	}
	if digitsBefore == 0 && digitsAfter == 0 {
		return 0
	}

	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		expDigits := 0
		for j < len(s) && isDigit(s[j]) {
			expDigits++
			j++
		}
		if expDigits > 0 {
			i = j
		}
	}
	return i
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
