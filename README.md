# log_sampling_extractor_utils

Reads newline-delimited JSON log records and keeps a subset of them, either by a rule predicate, by probabilistic sampling, or both.

```go
package main

import (
	"bytes"
	"fmt"
	"math/rand"
	"strings"

	logext "log_sampling_extractor_utils"
)

func main() {
	input := strings.NewReader(`{"level":"error","msg":"boom"}
{"level":"info","msg":"ok"}
{"level":"error","msg":"again"}
`)
	var out bytes.Buffer

	ext := logext.NewExtractor(0.5, func(rec map[string]any) bool {
		return rec["level"] == "error"
	})
	ext.Rand = rand.New(rand.NewSource(1))

	read, kept, err := ext.Process(input, &out)
	if err != nil {
		panic(err)
	}
	fmt.Printf("read=%d kept=%d\n", read, kept)
	fmt.Print(out.String())
}
```

## Why this exists

The problem is that a service emitting structured JSON logs can easily produce more volume than a downstream collector wants to accept. Sampling at the producer is cheap, but doing it correctly means applying a filter first and only then rolling the dice, otherwise a rule that selects a tiny subset of records is diluted by the global sampling rate.

The trade-off is that this library works on streams and does not buffer. It writes each kept record as it is read, so a malformed line in the middle of the stream leaves earlier records already written to the destination. Callers who need all-or-nothing behaviour must buffer the writer themselves. The alternative, buffering everything internally, would make the library unsuitable for large log files.

## Behaviour

- `NewExtractor(rate, rule)` clamps `rate` into `[0, 1]` and stores the rule. A nil rule means "keep all records".
- `Process(r, w)` reads newline-delimited JSON objects, skips blank lines, applies the rule, then samples with probability `rate`, and writes kept records as JSON objects, one per line.
- The rule runs before the sampler, so a record rejected by the rule never consumes a random value. This keeps the sampling decision for a given stream independent of the rule's selectivity.
- A line that decodes to something other than a JSON object (an array, a scalar, or `null`) returns `ErrInvalidJSON`.
- The returned counts are the number of non-blank lines read and the number of records written. On error the counts reflect the work done up to that point.

## Edge you will hit

`Process` writes records as it goes, so an error partway through a stream does not roll back the records already written. If your destination cannot tolerate partial output, wrap it in a buffer and copy it only after `Process` returns nil.
