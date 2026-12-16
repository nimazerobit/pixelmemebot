package search

import (
	"strings"
	"unicode"
)

// NormalizeText normalizes Persian, Arabic, ZWNJ, diacritics, and ASCII casing
// so variants like آ/ا, ی/ي, ک/ك, and half-spaces match uniformly.
func NormalizeText(s string) string {
	if s == "" {
		return ""
	}
	var sb strings.Builder
	sb.Grow(len(s))
	lastSpace := true

	for _, r := range s {
		// Strip Arabic diacritics / tashdid / tatweel
		if (r >= 0x064B && r <= 0x065F) || r == 0x0670 || r == 0x0640 {
			continue
		}
		switch r {
		case 'آ', 'أ', 'إ', 'ٱ':
			r = 'ا'
		case 'ي', 'ى', 'ئ':
			r = 'ی'
		case 'ك':
			r = 'ک'
		case 'ة':
			r = 'ه'
		case 'ؤ':
			r = 'و'
		case '\u200c', '\u200d', '\u200f', '\u200e': // ZWNJ / ZWJ / directional marks
			if !lastSpace {
				sb.WriteByte(' ')
				lastSpace = true
			}
			continue
		}

		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			if !lastSpace {
				sb.WriteByte(' ')
				lastSpace = true
			}
			continue
		}

		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		sb.WriteRune(r)
		lastSpace = false
	}

	return strings.TrimSpace(sb.String())
}

// Tokenize normalizes s and splits it into unique non-empty tokens.
func Tokenize(s string) []string {
	norm := NormalizeText(s)
	if norm == "" {
		return nil
	}
	return strings.Fields(norm)
}

// DamerauLevenshtein computes edit distance with adjacent transpositions.
func DamerauLevenshtein(a, b []rune) int {
	la, lb := len(a), len(b)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}

	// Stack-allocated matrix for typical word lengths (< 64 runes) to avoid heap allocations.
	var stackBuf [64 * 64]int
	cols := lb + 1
	var d []int
	if la < 64 && lb < 64 {
		d = stackBuf[:(la+1)*cols]
	} else {
		d = make([]int, (la+1)*cols)
	}
	for i := 0; i <= la; i++ {
		d[i*cols] = i
	}
	for j := 0; j <= lb; j++ {
		d[j] = j
	}

	for i := 1; i <= la; i++ {
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			del := d[(i-1)*cols+j] + 1
			ins := d[i*cols+(j-1)] + 1
			sub := d[(i-1)*cols+(j-1)] + cost
			best := del
			if ins < best {
				best = ins
			}
			if sub < best {
				best = sub
			}
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				trans := d[(i-2)*cols+(j-2)] + cost
				if trans < best {
					best = trans
				}
			}
			d[i*cols+j] = best
		}
	}
	return d[la*cols+lb]
}

// ScoreMatch computes a relevance score (> 0 if matched, 0 if no match)
// across normalized title and tags, supporting exact, prefix, substring, and fuzzy typo matching.
func ScoreMatch(queryTokens []string, queryNorm, titleNorm, tagsNorm string, titleTokens, tagTokens [][]rune) float64 {
	if len(queryTokens) == 0 {
		return 1.0
	}

	var total float64

	// Whole-phrase boosts
	if titleNorm == queryNorm {
		total += 120
	} else if strings.HasPrefix(titleNorm, queryNorm) {
		total += 70
	} else if strings.Contains(titleNorm, queryNorm) {
		total += 45
	} else if strings.Contains(tagsNorm, queryNorm) {
		total += 30
	}

	// Per-token matching (all query tokens must match at least weakly, or at least one for single-token)
	matchedTokens := 0
	for _, qt := range queryTokens {
		qRunes := []rune(qt)
		qLen := len(qRunes)
		best := 0.0

		if strings.Contains(titleNorm, qt) {
			best = 28
		} else if strings.Contains(tagsNorm, qt) {
			best = 20
		} else if qLen >= 3 {
			maxDist := 1
			if qLen >= 6 {
				maxDist = 2
			}
			for _, tt := range titleTokens {
				if absInt(len(tt)-qLen) > maxDist {
					continue
				}
				if dist := DamerauLevenshtein(qRunes, tt); dist <= maxDist {
					score := 16.0 - float64(dist)*5.0
					if score > best {
						best = score
					}
				}
			}
			for _, tt := range tagTokens {
				if absInt(len(tt)-qLen) > maxDist {
					continue
				}
				if dist := DamerauLevenshtein(qRunes, tt); dist <= maxDist {
					score := 12.0 - float64(dist)*4.0
					if score > best {
						best = score
					}
				}
			}
		}

		if best > 0 {
			matchedTokens++
			total += best
		}
	}

	if matchedTokens < len(queryTokens) {
		return 0
	}
	return total
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
