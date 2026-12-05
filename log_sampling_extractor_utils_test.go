package log_sampling_extractor_utils

import (
	"bytes"
	"encoding/json"
	"errors"
	"math/rand"
	"strings"
	"testing"
)

func fixedRand(seed int64) *rand.Rand {
	return rand.New(rand.NewSource(seed))
}

func TestProcessKeepsAllWithRateOne(t *testing.T) {
	in := strings.NewReader(`{"a":1}
{"b":2}
`)
	var out bytes.Buffer
	ext := NewExtractor(1, nil)
	ext.Rand = fixedRand(42)

	read, kept, err := ext.Process(in, &out)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if read != 2 {
		t.Fatalf("read = %d, want 2", read)
	}
	if kept != 2 {
		t.Fatalf("kept = %d, want 2", kept)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("output lines = %d, want 2", len(lines))
	}
	for i, line := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("line %d is not valid JSON: %v", i, err)
		}
	}
}

func TestProcessKeepsNoneWithRateZero(t *testing.T) {
	in := strings.NewReader(`{"a":1}
{"b":2}
`)
	var out bytes.Buffer
	ext := NewExtractor(0, nil)
	ext.Rand = fixedRand(7)

	read, kept, err := ext.Process(in, &out)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if read != 2 {
		t.Fatalf("read = %d, want 2", read)
	}
	if kept != 0 {
		t.Fatalf("kept = %d, want 0", kept)
	}
	if out.Len() != 0 {
		t.Fatalf("output = %q, want empty", out.String())
	}
}

func TestRuleFiltersBeforeSampling(t *testing.T) {
	in := strings.NewReader(`{"level":"debug"}
{"level":"error"}
{"level":"info"}
`)
	var out bytes.Buffer
	ext := NewExtractor(1, func(rec map[string]any) bool {
		return rec["level"] == "error"
	})
	ext.Rand = fixedRand(1)

	read, kept, err := ext.Process(in, &out)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if read != 3 {
		t.Fatalf("read = %d, want 3", read)
	}
	if kept != 1 {
		t.Fatalf("kept = %d, want 1", kept)
	}

	var m map[string]any
	if err := json.Unmarshal(out.Bytes(), &m); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	if m["level"] != "error" {
		t.Fatalf("kept record = %v, want level=error", m)
	}
}

func TestProcessRejectsNonObject(t *testing.T) {
	in := strings.NewReader(`[1,2,3]`)
	var out bytes.Buffer
	ext := NewExtractor(1, nil)
	ext.Rand = fixedRand(1)

	read, kept, err := ext.Process(in, &out)
	if !errors.Is(err, ErrInvalidJSON) {
		t.Fatalf("err = %v, want ErrInvalidJSON", err)
	}
	if read != 1 {
		t.Fatalf("read = %d, want 1", read)
	}
	if kept != 0 {
		t.Fatalf("kept = %d, want 0", kept)
	}
}

func TestProcessRejectsNull(t *testing.T) {
	in := strings.NewReader(`null`)
	var out bytes.Buffer
	ext := NewExtractor(1, nil)
	ext.Rand = fixedRand(1)

	_, _, err := ext.Process(in, &out)
	if !errors.Is(err, ErrInvalidJSON) {
		t.Fatalf("err = %v, want ErrInvalidJSON", err)
	}
}

func TestProcessSkipsBlankLines(t *testing.T) {
	in := strings.NewReader("\n{\"a\":1}\n\n\n{\"b\":2}\n")
	var out bytes.Buffer
	ext := NewExtractor(1, nil)
	ext.Rand = fixedRand(1)

	read, kept, err := ext.Process(in, &out)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if read != 2 {
		t.Fatalf("read = %d, want 2", read)
	}
	if kept != 2 {
		t.Fatalf("kept = %d, want 2", kept)
	}
}

func TestNewExtractorClampsRate(t *testing.T) {
	if got := NewExtractor(-0.5, nil).Rate; got != 0 {
		t.Fatalf("Rate = %v, want 0", got)
	}
	if got := NewExtractor(1.5, nil).Rate; got != 1 {
		t.Fatalf("Rate = %v, want 1", got)
	}
	if got := NewExtractor(0.25, nil).Rate; got != 0.25 {
		t.Fatalf("Rate = %v, want 0.25", got)
	}
}

func TestSamplingIsDeterministicWithSeed(t *testing.T) {
	input := "{\"n\":1}\n{\"n\":2}\n{\"n\":3}\n{\"n\":4}\n{\"n\":5}\n"

	var first bytes.Buffer
	ext1 := NewExtractor(0.5, nil)
	ext1.Rand = fixedRand(99)
	if _, _, err := ext1.Process(strings.NewReader(input), &first); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var second bytes.Buffer
	ext2 := NewExtractor(0.5, nil)
	ext2.Rand = fixedRand(99)
	if _, _, err := ext2.Process(strings.NewReader(input), &second); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if first.String() != second.String() {
		t.Fatalf("same seed produced different output:\nfirst:  %q\nsecond: %q", first.String(), second.String())
	}
}

func TestPartialOutputBeforeError(t *testing.T) {
	in := strings.NewReader(`{"a":1}
not-json
{"b":2}
`)
	var out bytes.Buffer
	ext := NewExtractor(1, nil)
	ext.Rand = fixedRand(1)

	read, kept, err := ext.Process(in, &out)
	if !errors.Is(err, ErrInvalidJSON) {
		t.Fatalf("err = %v, want ErrInvalidJSON", err)
	}
	if read != 2 {
		t.Fatalf("read = %d, want 2", read)
	}
	if kept != 1 {
		t.Fatalf("kept = %d, want 1", kept)
	}
	if !strings.Contains(out.String(), `"a":1`) {
		t.Fatalf("output missing first record: %q", out.String())
	}
}
