// patrolgen renders the synthetic 15-minute patrol (internal/testharness.GenerateEvents) into
// testdata/patrol/cot.xml and testdata/patrol/cot.ndjson — phase-2 brief item 5's "one source of
// truth" files, checked into the repo so the gate and the demo replay the same fixed patrol
// without regenerating it (and so a diff shows if the patrol script ever changes).
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"brain/internal/testharness"
)

// fixedStart is deliberately constant: testdata/patrol/*.{xml,ndjson} are checked-in fixtures,
// not regenerated per run, so every evidence ID in them is stable across machines and over time.
var fixedStart = time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)

func main() {
	outDir := flag.String("out", "testdata/patrol", "output directory")
	flag.Parse()

	events := testharness.GenerateEvents(fixedStart)

	var xmlBuf bytes.Buffer
	var jsonBuf bytes.Buffer
	for _, e := range events {
		xmlBuf.WriteString(e.ToCoTXML())
		xmlBuf.WriteString("\n")
		rec := e.ToOpsCoTV1(e.Time.Add(600 * time.Millisecond)) // t_ingest shortly after t_source, synthetic
		b, err := json.Marshal(rec)
		if err != nil {
			fmt.Fprintln(os.Stderr, "patrolgen:", err)
			os.Exit(1)
		}
		jsonBuf.Write(b)
		jsonBuf.WriteString("\n")
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "patrolgen:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*outDir+"/cot.xml", xmlBuf.Bytes(), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "patrolgen:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*outDir+"/cot.ndjson", jsonBuf.Bytes(), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "patrolgen:", err)
		os.Exit(1)
	}
	fmt.Printf("patrolgen: wrote %d events to %s/cot.xml and %s/cot.ndjson\n", len(events), *outDir, *outDir)
}
