package voice

import "strings"

// normalizeWords lowercases and strips the punctuation a transcript naturally carries
// (periods, commas) that a ground-truth script and an ASR transcript would otherwise disagree
// about for reasons that have nothing to do with speech recognition accuracy.
func normalizeWords(s string) []string {
	s = strings.ToLower(s)
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '.', ',', '!', '?', ':', ';', '"', '\'', '-':
			b = append(b, ' ')
		default:
			b = append(b, c)
		}
	}
	return strings.Fields(string(b))
}

// WordErrorRate computes the standard ASR metric: (substitutions + deletions + insertions) /
// len(reference words), via word-level Levenshtein edit distance. Returns the error rate and
// the reference word count (so callers can pool multiple calls' errors over the union of
// reference words rather than averaging per-call rates, which over/under-weights short calls).
func WordErrorRate(reference, hypothesis string) (wer float64, refWords int) {
	ref := normalizeWords(reference)
	hyp := normalizeWords(hypothesis)
	edits := wordEditDistance(ref, hyp)
	if len(ref) == 0 {
		return 0, 0
	}
	return float64(edits) / float64(len(ref)), len(ref)
}

// WordEdits is WordErrorRate's numerator alone — the edit count, for pooling across calls
// (sum of edits / sum of reference words, the standard corpus-level WER definition).
func WordEdits(reference, hypothesis string) (edits, refWords int) {
	ref := normalizeWords(reference)
	hyp := normalizeWords(hypothesis)
	return wordEditDistance(ref, hyp), len(ref)
}

func wordEditDistance(a, b []string) int {
	n, m := len(a), len(b)
	prev := make([]int, m+1)
	cur := make([]int, m+1)
	for j := 0; j <= m; j++ {
		prev[j] = j
	}
	for i := 1; i <= n; i++ {
		cur[0] = i
		for j := 1; j <= m; j++ {
			if a[i-1] == b[j-1] {
				cur[j] = prev[j-1]
			} else {
				del := prev[j] + 1
				ins := cur[j-1] + 1
				sub := prev[j-1] + 1
				cur[j] = min3(del, ins, sub)
			}
		}
		prev, cur = cur, prev
	}
	return prev[m]
}

func min3(a, b, c int) int {
	m := a
	if b < m {
		m = b
	}
	if c < m {
		m = c
	}
	return m
}
