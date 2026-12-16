package search

import (
	"math"
	"sort"
	"strings"
	"sync"

	"github.com/nimazerobit/pixelmemebot/internal/models"
)

type Entry struct {
	UUID        string
	FileID      string
	Title       string
	Tags        string
	Type        string
	CreatedAt   int64
	UsageCount  int
	TitleNorm   string
	TagsNorm    string
	TitleTokens [][]rune
	TagTokens   [][]rune
}

type Index struct {
	mu      sync.RWMutex
	entries []Entry
	byUUID  map[string]int
}

func NewIndex() *Index {
	return &Index{
		byUUID: make(map[string]int),
	}
}

func (idx *Index) Rebuild(items []models.InlineMeme) {
	entries := make([]Entry, len(items))
	byUUID := make(map[string]int, len(items))
	for i, m := range items {
		tNorm := NormalizeText(m.Title)
		gNorm := NormalizeText(m.Tags)
		entries[i] = Entry{
			UUID:        m.UUID,
			FileID:      m.FileID,
			Title:       m.Title,
			Tags:        m.Tags,
			Type:        m.Type,
			CreatedAt:   m.CreatedAt,
			UsageCount:  m.UsageCount,
			TitleNorm:   tNorm,
			TagsNorm:    gNorm,
			TitleTokens: toRuneSlices(strings.Fields(tNorm)),
			TagTokens:   toRuneSlices(strings.Fields(gNorm)),
		}
		byUUID[m.UUID] = i
	}

	idx.mu.Lock()
	idx.entries = entries
	idx.byUUID = byUUID
	idx.mu.Unlock()
}

func (idx *Index) IncrementUsage(uuid string) {
	idx.mu.Lock()
	if i, ok := idx.byUUID[uuid]; ok {
		idx.entries[i].UsageCount++
	}
	idx.mu.Unlock()
}

func toRuneSlices(tokens []string) [][]rune {
	out := make([][]rune, len(tokens))
	for i, t := range tokens {
		out[i] = []rune(t)
	}
	return out
}

type scoredEntry struct {
	entry    Entry
	lastUsed int64
	score    float64
}

// Search performs in-memory normalized + fuzzy search with hybrid relevance ranking:
// user recency + match quality + global popularity + creation recency.
func (idx *Index) Search(query, mediaTypeFilter string, userRecent map[string]int64, limit, offset int) []models.InlineMeme {
	idx.mu.RLock()
	entries := idx.entries
	idx.mu.RUnlock()

	if len(entries) == 0 || limit <= 0 {
		return nil
	}

	qNorm := NormalizeText(query)
	qTokens := strings.Fields(qNorm)

	var matches []scoredEntry

	if len(qTokens) == 0 {
		matches = make([]scoredEntry, 0, len(entries))
		for _, e := range entries {
			if mediaTypeFilter != "" && e.Type != mediaTypeFilter {
				continue
			}
			lu := userRecent[e.UUID]
			matches = append(matches, scoredEntry{
				entry:    e,
				lastUsed: lu,
				score:    math.Log1p(float64(e.UsageCount)),
			})
		}
		sort.Slice(matches, func(i, j int) bool {
			if matches[i].lastUsed != matches[j].lastUsed {
				return matches[i].lastUsed > matches[j].lastUsed
			}
			if matches[i].entry.UsageCount != matches[j].entry.UsageCount {
				return matches[i].entry.UsageCount > matches[j].entry.UsageCount
			}
			return matches[i].entry.CreatedAt > matches[j].entry.CreatedAt
		})
	} else {
		matches = make([]scoredEntry, 0, 64)
		for _, e := range entries {
			if mediaTypeFilter != "" && e.Type != mediaTypeFilter {
				continue
			}
			mScore := ScoreMatch(qTokens, qNorm, e.TitleNorm, e.TagsNorm, e.TitleTokens, e.TagTokens)
			if mScore <= 0 {
				continue
			}
			lu := userRecent[e.UUID]
			recencyBoost := 0.0
			if lu > 0 {
				recencyBoost = 35.0
			}
			totalScore := mScore + recencyBoost + math.Log1p(float64(e.UsageCount))*3.0
			matches = append(matches, scoredEntry{
				entry:    e,
				lastUsed: lu,
				score:    totalScore,
			})
		}

		// Relaxed fuzzy fallback if strict multi-token match returned nothing
		if len(matches) == 0 && len(qTokens) > 1 {
			for _, e := range entries {
				if mediaTypeFilter != "" && e.Type != mediaTypeFilter {
					continue
				}
				var bestSingle float64
				for _, qt := range qTokens {
					s := ScoreMatch([]string{qt}, qt, e.TitleNorm, e.TagsNorm, e.TitleTokens, e.TagTokens)
					if s > bestSingle {
						bestSingle = s
					}
				}
				if bestSingle > 0 {
					lu := userRecent[e.UUID]
					matches = append(matches, scoredEntry{
						entry:    e,
						lastUsed: lu,
						score:    bestSingle + math.Log1p(float64(e.UsageCount)),
					})
				}
			}
		}

		sort.Slice(matches, func(i, j int) bool {
			if matches[i].score != matches[j].score {
				return matches[i].score > matches[j].score
			}
			if matches[i].lastUsed != matches[j].lastUsed {
				return matches[i].lastUsed > matches[j].lastUsed
			}
			return matches[i].entry.CreatedAt > matches[j].entry.CreatedAt
		})
	}

	if offset >= len(matches) {
		return nil
	}
	end := offset + limit
	if end > len(matches) {
		end = len(matches)
	}

	out := make([]models.InlineMeme, 0, end-offset)
	for _, m := range matches[offset:end] {
		var luPtr *int64
		if m.lastUsed > 0 {
			v := m.lastUsed
			luPtr = &v
		}
		out = append(out, models.InlineMeme{
			UUID:       m.entry.UUID,
			FileID:     m.entry.FileID,
			Title:      m.entry.Title,
			Type:       m.entry.Type,
			CreatedAt:  m.entry.CreatedAt,
			UsageCount: m.entry.UsageCount,
			LastUsedTS: luPtr,
			Tags:       m.entry.Tags,
		})
	}
	return out
}
