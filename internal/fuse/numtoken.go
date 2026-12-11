// Numeric token extraction and comparison for §4.3 point 3 (checkNamedTokens/checkShortCounts
// below, and internal/analyst's own checkFreeTextLaundering, which reuses this exported API
// rather than keeping a second, divergent copy of the same regexes). Phase-6 round-4 Fix 1: the
// old check matched claim text against evidence TEXT (a lexical substring scan), which splits a
// decimal like "51.00054" at its own decimal point the instant a 3+-digit-run regex is applied to
// it — the fractional part "00054" then has to appear VERBATIM in the evidence's raw bytes, which
// fails whenever the model's 5-decimal-place rendering of a coordinate (retrieve.go's own
// "%.5f") doesn't bit-exactly match the evidence's full-precision float64 encoding, even though
// the two values are the same point to well within any sane tolerance (measured live,
// ops/phase-6/REVIEW.md round-3 §2: 5/5 isolated runs of G-ANA-1 refused an otherwise-correct
// claim this way). The fix: extract whole numbers as TYPED TOKENS first (a decimal is consumed in
// one piece, never fragmented), then compare each claim token to the matching-category evidence
// tokens NUMERICALLY — exact for integers/counts/grids/times, within a tolerance for decimals.
package fuse

import (
	"regexp"
	"strconv"
	"strings"
)

// DefaultCoordTolerance is how far a claimed decimal number may differ from the closest matching
// decimal number actually present in the cited evidence and still count as the same value —
// phase-6 round-4 Fix 1's own figure, "default 1e-5 degrees" per the brief. Chosen against this
// package's own render precision: internal/analyst/retrieve.go shows a coordinate to the model
// rounded to 5 decimal places, so the worst-case rounding gap at that precision is half a step,
// 0.5e-5 degrees (~0.55m at the equator) — 1e-5 covers that with a full step of margin.
const DefaultCoordTolerance = 1e-5

// NumToken is one number-shaped substring this package found in claim or evidence text,
// classified by Category so callers compare like with like rather than as raw text.
type NumToken struct {
	// Category is "grid" (MGRS-ish alphanumeric or a bare 3+ digit run — compared by normalised
	// string), "decimal" (a signed number with a fractional part — compared within tolerance),
	// "count" (a bare integer or spelled-out number word — compared by exact value), or
	// "callsign" (a "Capitalized word, digits" token — compared by substring containment against
	// the evidence's own text, same as before this fix: a callsign is not itself a number to
	// compare numerically).
	Category string
	// Short is true only for a Category "count" token written as 1-2 bare digits (never for a
	// number word) — the phase-6 round-2 Finding-5 distinction: a short digit count is policed
	// ONLY for model-drafted claims (checkShortCounts' own caller-side Kind guard), unlike every
	// other category here, which applies to every non-keyframe kind.
	Short bool
	Text  string  // the raw matched substring (grid/time already normalised; used verbatim in error messages)
	IVal  int64   // populated for Category "count"
	FVal  float64 // populated for Category "decimal"
}

var (
	callsignTokenRe = regexp.MustCompile(`\b[A-Z][A-Za-z]* \d+\b`)
	decimalTokenRe  = regexp.MustCompile(`-?\d+\.\d+`)
	timeTokenRe     = regexp.MustCompile(`\b\d{1,2}:\d{2}(?::\d{2})?Z?\b`)
	// mgrsTokenRe is a best-effort MGRS/alphanumeric-grid pattern (a 1-2 digit zone followed by
	// letters and more alphanumerics) — tried before the bare digit-run pattern so a grid like
	// this is never split into its own digit fragments either. No fixture in this phase exercises
	// a real MGRS string (every demo grid is plain digits, caught by digitRunTokenRe below), so
	// this is deliberately conservative rather than a full MGRS grammar.
	mgrsTokenRe = regexp.MustCompile(`\b\d{1,2}[A-Za-z]{1,3}[A-Za-z0-9]{3,}\b`)
	wordTokenRe = regexp.MustCompile(`(?i)\b(one|two|three|four|five|six|seven|eight|nine|ten)\b`)
	// digitRunTokenRe deliberately has NO trailing \b: a unit abbreviation directly follows a
	// digit run with no boundary between them ("60m", "10s" — fused.go's own joinClause render,
	// and internal/obs's own "err=5.0m"), so requiring one would make a perfectly ordinary
	// evidence number like "60m" invisible to this tokenizer entirely (measured live: the old
	// text-fragment Contains() check never had this problem, since a raw substring scan does not
	// care about word boundaries — only the SWITCH to boundary-based token extraction introduced
	// the gap). Safe to drop here specifically because this is the LAST extraction pass: every
	// digit run that should be read as something else (a decimal, a time, an MGRS-ish grid) has
	// already been consumed and blanked out by an earlier pass.
	digitRunTokenRe = regexp.MustCompile(`\b\d+`)
)

var wordValues = map[string]int64{
	"one": 1, "two": 2, "three": 3, "four": 4, "five": 5,
	"six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
}

// ExtractNumTokens scans text for every number-shaped substring, classifying each so a caller
// compares values, not fragments. Matches are extracted in an order that consumes the WHOLE of a
// wider pattern (a callsign, a decimal, a clock time, an MGRS-like grid) before any narrower
// bare-digit pattern gets a chance to match a leftover piece of it.
func ExtractNumTokens(text string) []NumToken {
	var out []NumToken
	remaining := text
	remaining = extractMatches(&out, remaining, callsignTokenRe, func(m string) NumToken {
		return NumToken{Category: "callsign", Text: m}
	})
	remaining = extractMatches(&out, remaining, decimalTokenRe, func(m string) NumToken {
		f, _ := strconv.ParseFloat(m, 64)
		return NumToken{Category: "decimal", Text: m, FVal: f}
	})
	remaining = extractMatches(&out, remaining, timeTokenRe, func(m string) NumToken {
		return NumToken{Category: "time", Text: normalizeTime(m)}
	})
	remaining = extractMatches(&out, remaining, mgrsTokenRe, func(m string) NumToken {
		return NumToken{Category: "grid", Text: normalizeGrid(m)}
	})
	remaining = extractMatches(&out, remaining, wordTokenRe, func(m string) NumToken {
		return NumToken{Category: "count", Text: m, IVal: wordValues[strings.ToLower(m)]}
	})
	extractMatches(&out, remaining, digitRunTokenRe, func(m string) NumToken {
		v, _ := strconv.ParseInt(m, 10, 64)
		if len(m) >= 3 {
			return NumToken{Category: "grid", Text: normalizeGrid(m), IVal: v}
		}
		return NumToken{Category: "count", Text: m, IVal: v, Short: true}
	})
	return out
}

// extractMatches finds every non-overlapping match of re in text, appends its classification to
// *out, and returns text with every matched span blanked out (replaced by a single space) so a
// later, narrower pattern cannot re-match a fragment of something already classified.
func extractMatches(out *[]NumToken, text string, re *regexp.Regexp, classify func(string) NumToken) string {
	locs := re.FindAllStringIndex(text, -1)
	if len(locs) == 0 {
		return text
	}
	var b strings.Builder
	last := 0
	for _, loc := range locs {
		*out = append(*out, classify(text[loc[0]:loc[1]]))
		b.WriteString(text[last:loc[0]])
		b.WriteByte(' ')
		last = loc[1]
	}
	b.WriteString(text[last:])
	return b.String()
}

func normalizeGrid(s string) string {
	return strings.ToUpper(strings.Join(strings.Fields(s), ""))
}

func normalizeTime(s string) string {
	s = strings.TrimSuffix(strings.ToUpper(s), "Z")
	parts := strings.Split(s, ":")
	for i, p := range parts {
		if len(p) == 1 {
			parts[i] = "0" + p
		}
	}
	return strings.Join(parts, ":")
}

// TokenMatchesEvidence reports whether tok has a corresponding number/string in evidenceTokens
// (the SAME extraction, run over the evidence text) — decimals within DefaultCoordTolerance,
// grids/times by normalised string equality, counts (digits or number words) by exact integer
// value, and callsigns by case-insensitive substring containment against lowerEvidenceBlob (a
// callsign is matched as literal text, not as a number, same as before this fix).
func TokenMatchesEvidence(tok NumToken, evidenceTokens []NumToken, lowerEvidenceBlob string) bool {
	if tok.Category == "callsign" {
		return strings.Contains(lowerEvidenceBlob, strings.ToLower(tok.Text))
	}
	for _, e := range evidenceTokens {
		if e.Category != tok.Category {
			continue
		}
		switch tok.Category {
		case "decimal":
			d := tok.FVal - e.FVal
			if d < 0 {
				d = -d
			}
			if d <= DefaultCoordTolerance {
				return true
			}
		case "grid", "time":
			if tok.Text == e.Text {
				return true
			}
		case "count":
			if tok.IVal == e.IVal {
				return true
			}
		}
	}
	return false
}
