// Package log_sampling_extractor_utils reads structured JSON log lines and
// decides which ones to keep using either probabilistic sampling or a
// rule-based predicate.
//
// The package is deliberately small and has no third-party dependencies. It
// operates on io.Reader streams and writes kept records to an io.Writer, one
// JSON object per line.
package log_sampling_extractor_utils

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"math/rand"
)

// Rule is a predicate over a decoded JSON log record. It returns true when the
// record should be kept.
type Rule func(record map[string]any) bool

// Extractor reads JSON log lines from a reader and writes the records that
// pass both the optional rule and the probabilistic sampler to a writer.
type Extractor struct {
	// Rate is the probability in the range [0, 1] that a record which passes
	// Rule is kept. A Rate of 0 keeps nothing, a Rate of 1 keeps everything.
	Rate float64

	// Rule, when non-nil, is applied before sampling. Records for which Rule
	// returns false are dropped without consuming a random value.
	Rule Rule

	// Rand is the source of randomness used for sampling. When nil, a
	// deterministic source seeded with 1 is used. Tests can supply a custom
	// source to make behaviour reproducible.
	Rand *rand.Rand
}

// NewExtractor returns an Extractor with the given rate and rule. The rate is
// clamped to the range [0, 1] so that callers cannot accidentally request
// probabilities outside the valid range. A nil rule means "keep all records".
func NewExtractor(rate float64, rule Rule) *Extractor {
	if rate < 0 {
		rate = 0
	}
	if rate > 1 {
		rate = 1
	}
	return &Extractor{Rate: rate, Rule: rule}
}

// ErrInvalidJSON is returned when a line cannot be decoded as a JSON object.
var ErrInvalidJSON = errors.New("log_sampling_extractor_utils: invalid JSON object")

// Process reads newline-delimited JSON objects from r and writes the kept
// records to w. It returns the number of records read and the number kept.
//
// Blank lines are skipped. A line that is not a JSON object causes Process to
// return ErrInvalidJSON along with the counts accumulated so far; records
// already written remain written.
func (e *Extractor) Process(r io.Reader, w io.Writer) (read int, kept int, err error) {
	scanner := bufio.NewScanner(r)
	// Log lines can be long; allow up to 1 MiB per line.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	rng := e.Rand
	if rng == nil {
		rng = rand.New(rand.NewSource(1))
	}

	enc := json.NewEncoder(w)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		read++

		var record map[string]any
		if err := json.Unmarshal(line, &record); err != nil {
			return read, kept, ErrInvalidJSON
		}
		if record == nil {
			// A JSON literal like "null" decodes to a nil map; treat it as
			// invalid because it is not a log record.
			return read, kept, ErrInvalidJSON
		}

		if e.Rule != nil && !e.Rule(record) {
			continue
		}

		if e.Rate < 1 && rng.Float64() >= e.Rate {
			continue
		}

		if err := enc.Encode(record); err != nil {
			return read, kept, err
		}
		kept++
	}

	if err := scanner.Err(); err != nil {
		return read, kept, err
	}
	return read, kept, nil
}
