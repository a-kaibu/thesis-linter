package lint

import (
	"os"
	"regexp"
	"strings"
)

// BibEntry は BibTeX の1項目。
type BibEntry struct {
	Type   string
	Key    string
	Fields map[string]string
	File   string
	Line   int
}

var bibAtRe = regexp.MustCompile(`@\s*([A-Za-z]+)\s*([{(])`)
var bibFieldRe = regexp.MustCompile(`^([A-Za-z_\-:.0-9]+)\s*=\s*`)

func parseBibFile(path, display string) (map[string]*BibEntry, []string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	m, order := parseBib(string(b), display)
	return m, order, nil
}

func parseBib(text, file string) (map[string]*BibEntry, []string) {
	entries := map[string]*BibEntry{}
	var order []string
	i := 0
	n := len(text)
	for i < n {
		loc := bibAtRe.FindStringSubmatchIndex(text[i:])
		if loc == nil {
			break
		}
		start := i + loc[0]
		typ := strings.ToLower(text[i+loc[2] : i+loc[3]])
		openCh := text[i+loc[4]]
		closeCh := byte('}')
		if openCh == '(' {
			closeCh = ')'
		}
		j := i + loc[1]
		if typ == "comment" || typ == "preamble" || typ == "string" {
			i = skipBalanced(text, j-1, openCh, closeCh)
			continue
		}
		k := strings.IndexByte(text[j:], ',')
		if k < 0 {
			break
		}
		key := strings.TrimSpace(text[j : j+k])
		ent := &BibEntry{Type: typ, Key: key, Fields: map[string]string{}, File: file,
			Line: strings.Count(text[:start], "\n") + 1}
		p := j + k + 1
		for p < n {
			for p < n && strings.IndexByte(" \t\r\n,", text[p]) >= 0 {
				p++
			}
			if p >= n || text[p] == closeCh {
				p++
				break
			}
			fm := bibFieldRe.FindStringSubmatchIndex(text[p:])
			if fm == nil {
				nx := strings.IndexByte(text[p:], ',')
				if nx < 0 {
					p = n
				} else {
					p += nx + 1
				}
				continue
			}
			name := strings.ToLower(text[p+fm[2] : p+fm[3]])
			p += fm[1]
			var val string
			val, p = readBibValue(text, p, closeCh)
			ent.Fields[name] = val
		}
		if _, dup := entries[key]; !dup {
			order = append(order, key)
		}
		entries[key] = ent
		i = p
	}
	return entries, order
}

func skipBalanced(text string, i int, open, close byte) int {
	depth := 0
	for ; i < len(text); i++ {
		if text[i] == open {
			depth++
		} else if text[i] == close {
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return len(text)
}

func readBibValue(text string, p int, close byte) (string, int) {
	var parts []string
	n := len(text)
	for p < n {
		for p < n && strings.IndexByte(" \t\r\n", text[p]) >= 0 {
			p++
		}
		if p >= n {
			break
		}
		switch text[p] {
		case '{':
			e := skipBalanced(text, p, '{', '}')
			parts = append(parts, text[p+1:e-1])
			p = e
		case '"':
			q := p + 1
			depth := 0
			for q < n {
				if text[q] == '{' {
					depth++
				} else if text[q] == '}' {
					depth--
				} else if text[q] == '"' && depth == 0 {
					break
				}
				q++
			}
			parts = append(parts, text[p+1:min(q, n)])
			p = q + 1
		default:
			q := p
			for q < n && strings.IndexByte(",# \t\r\n", text[q]) < 0 && text[q] != close {
				q++
			}
			if q == p {
				return strings.TrimSpace(strings.Join(parts, " ")), p
			}
			parts = append(parts, text[p:q])
			p = q
		}
		for p < n && strings.IndexByte(" \t\r\n", text[p]) >= 0 {
			p++
		}
		if p < n && text[p] == '#' {
			p++
			continue
		}
		break
	}
	return strings.TrimSpace(strings.Join(parts, " ")), p
}
