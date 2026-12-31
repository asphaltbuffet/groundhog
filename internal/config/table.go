// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/asphaltbuffet/groundhog/internal/job"
)

const tenthsPerMM = 10

// table is the content of a TOML file. Its methods take one key each and collect every problem, so
// that the user can fix a file in one go.
type table struct {
	values   map[string]any // what hasn't been taken yet
	problems []string
}

func parse(text string) (*table, error) {
	t := &table{}
	if _, err := toml.Decode(text, &t.values); err != nil {
		return nil, fmt.Errorf("%s", strings.TrimPrefix(err.Error(), "toml: "))
	}

	return t, nil
}

func (t *table) problemf(format string, args ...any) {
	t.problems = append(t.problems, fmt.Sprintf(format, args...))
}

func (t *table) has(key string) bool {
	_, ok := t.values[key]

	return ok
}

func (t *table) take(key string) (any, bool) {
	value, ok := t.values[key]
	delete(t.values, key)

	return value, ok
}

// text takes a string, and reports whether there is one.
func (t *table) text(key string) (string, bool) {
	value, ok := t.take(key)
	if !ok {
		return "", false
	}

	text, ok := value.(string)
	if !ok {
		t.problemf("%s must be text", key)
	}

	return text, ok
}

// integer takes a whole number from lo to hi. It is def if the key is missing.
func (t *table) integer(key string, lo, hi, def int) int {
	value, ok := t.take(key)
	if !ok {
		return def
	}

	number, ok := value.(int64)

	switch {
	case !ok:
		t.problemf("%s must be a whole number", key)
	case number < int64(lo) || number > int64(hi):
		t.problemf("%s must be from %d to %d, not %d", key, lo, hi, number)
	default:
		return int(number)
	}

	return def
}

// required is like integer, for a key that must be there.
func (t *table) required(key string, lo, hi int) int {
	if !t.has(key) {
		t.problemf("%s is missing", key)
	}

	return t.integer(key, lo, hi, 0)
}

// tenths takes a length from 0 to hi tenths of a millimeter, in steps of one. It is 0 if the key is missing.
func (t *table) tenths(key string, hi int) int {
	const rounding = 1e-9 // 0.7 * 10 isn't exactly 7

	value, ok := t.take(key)
	if !ok {
		return 0
	}

	var length float64

	switch number := value.(type) {
	case int64:
		length = float64(number)
	case float64:
		length = number
	default:
		t.problemf("%s must be a number", key)

		return 0
	}

	steps := math.Round(length * tenthsPerMM)

	switch {
	// NaN fails every comparison, so this asks whether the length is good.
	case !(length >= 0 && length*tenthsPerMM <= float64(hi)+rounding):
		t.problemf("%s must be from 0 to %g mm, not %v", key, float64(hi)/tenthsPerMM, length)
	case math.Abs(length*tenthsPerMM-steps) > rounding:
		t.problemf("%s must be in steps of 0.1 mm, not %v", key, length)
	default:
		return int(steps)
	}

	return 0
}

// factor takes a correction factor, which must be there.
func (t *table) factor(key string) float64 {
	value, ok := t.take(key)

	factor, isFloat := value.(float64)
	if whole, isInt := value.(int64); isInt {
		factor, isFloat = float64(whole), true
	}

	switch {
	case !ok:
		t.problemf("%s is missing", key)
	case !isFloat || !job.ValidFactor(factor):
		t.problemf("%s must be a number from %g to %g", key, job.MinFactor, job.MaxFactor)
	}

	return factor
}

// finish reports the keys that nothing took, and returns all problems.
func (t *table) finish() []string {
	for _, key := range slices.Sorted(maps.Keys(t.values)) {
		t.problemf("unknown key %q", key)
	}

	return t.problems
}
