package session

import (
	"encoding/json"
	"sort"
	"strings"
	"unicode"
)

type SearchHit struct {
	SessionID string   `json:"sessionId"`
	Title     string   `json:"title"`
	Tags      []string `json:"tags"`
	UpdatedAt string   `json:"updatedAt"`
	Score     int      `json:"score"`
	MatchedIn []string `json:"matchedIn"`
	Snippet   string   `json:"snippet"`
}

// latinFold covers common Latin-1 and Latin Extended-A letters without the
// substantial Unicode normalization tables in x/text. The input is lowercase.
func latinFold(r rune) string {
	switch r {
	case 'à', 'á', 'â', 'ã', 'ä', 'å', 'ā', 'ă', 'ą':
		return "a"
	case 'æ':
		return "ae"
	case 'ç', 'ć', 'ĉ', 'ċ', 'č':
		return "c"
	case 'ð', 'ď', 'đ':
		return "d"
	case 'è', 'é', 'ê', 'ë', 'ē', 'ĕ', 'ė', 'ę', 'ě':
		return "e"
	case 'ĝ', 'ğ', 'ġ', 'ģ':
		return "g"
	case 'ĥ', 'ħ':
		return "h"
	case 'ì', 'í', 'î', 'ï', 'ĩ', 'ī', 'ĭ', 'į', 'ı':
		return "i"
	case 'ĳ':
		return "ij"
	case 'ĵ':
		return "j"
	case 'ķ', 'ĸ':
		return "k"
	case 'ĺ', 'ļ', 'ľ', 'ŀ', 'ł':
		return "l"
	case 'ñ', 'ń', 'ņ', 'ň', 'ŉ', 'ŋ':
		return "n"
	case 'ò', 'ó', 'ô', 'õ', 'ö', 'ø', 'ō', 'ŏ', 'ő':
		return "o"
	case 'œ':
		return "oe"
	case 'ŕ', 'ŗ', 'ř':
		return "r"
	case 'ś', 'ŝ', 'ş', 'š', 'ſ':
		return "s"
	case 'ß':
		return "ss"
	case 'ţ', 'ť', 'ŧ':
		return "t"
	case 'þ':
		return "th"
	case 'ù', 'ú', 'û', 'ü', 'ũ', 'ū', 'ŭ', 'ů', 'ű', 'ų':
		return "u"
	case 'ŵ':
		return "w"
	case 'ý', 'ÿ', 'ŷ':
		return "y"
	case 'ź', 'ż', 'ž':
		return "z"
	default:
		return string(r)
	}
}

// foldWithOffsets maps folded bytes back to the original rune positions.
func foldWithOffsets(s string, offsets bool) (string, []int) {
	var b strings.Builder
	var positions []int
	i := 0
	for _, r := range strings.ToLower(s) {
		if r >= '\u0300' && r <= '\u036f' && unicode.Is(unicode.Mn, r) {
			i++
			continue
		}
		start := b.Len()
		b.WriteString(latinFold(r))
		if offsets {
			for j := start; j < b.Len(); j++ {
				positions = append(positions, i)
			}
		}
		i++
	}
	return b.String(), positions
}

func folded(s string) string { v, _ := foldWithOffsets(s, false); return v }

func matchSnippet(text, query string) (string, bool) {
	if query == "" {
		return "", false
	}
	n, offsets := foldWithOffsets(text, true)
	i := strings.Index(n, query)
	if i < 0 {
		return "", false
	}
	runes := []rune(text)
	startMatch, endMatch := offsets[i], offsets[i+len(query)-1]+1
	start := startMatch - 45
	if start < 0 {
		start = 0
	}
	end := start + 120
	if end < endMatch {
		end = endMatch
		start = end - 120
		if start < 0 {
			start = 0
		}
	}
	if end > len(runes) {
		end = len(runes)
	}
	out := string(runes[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(runes) {
		out += "…"
	}
	return out, true
}

func (m *Manager) Search(query string) ([]SearchHit, error) {
	query = folded(strings.TrimSpace(query))
	out := []SearchHit{}
	if query == "" {
		return out, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.index()
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		hit := SearchHit{SessionID: item.ID, Title: item.Title, Tags: item.Tags, UpdatedAt: item.UpdatedAt, MatchedIn: []string{}}
		if strings.Contains(folded(item.Title), query) {
			hit.Score += 100
			hit.MatchedIn = append(hit.MatchedIn, "title")
		}
		for _, tag := range item.Tags {
			if strings.Contains(folded(tag), query) {
				hit.Score += 10
				hit.MatchedIn = append(hit.MatchedIn, "tags")
				break
			}
		}
		scene, err := m.blobs.Get(blobKey(item.ID))
		if err != nil {
			return nil, err
		}
		var doc struct {
			Elements []struct {
				Type         string `json:"type"`
				Text         string `json:"text"`
				OriginalText string `json:"originalText"`
				IsDeleted    bool   `json:"isDeleted"`
			} `json:"elements"`
		}
		if json.Unmarshal([]byte(scene), &doc) == nil {
			for _, element := range doc.Elements {
				if element.Type != "text" || element.IsDeleted {
					continue
				}
				for _, text := range []string{element.Text, element.OriginalText} {
					if snippet, ok := matchSnippet(text, query); ok {
						hit.Snippet = snippet
						hit.Score++
						hit.MatchedIn = append(hit.MatchedIn, "text")
						break
					}
				}
				if hit.Snippet != "" {
					break
				}
			}
		}
		if hit.Score > 0 {
			out = append(out, hit)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
		}
		return out[i].SessionID < out[j].SessionID
	})
	if len(out) > 50 {
		out = out[:50]
	}
	return out, nil
}
