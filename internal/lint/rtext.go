package lint

import (
	"regexp"
	"strings"
	"unicode"
)

// RText は文字列をルーン単位で扱うための入れ物。正規表現はバイト位置を返すので，
// ルーン位置との対応表を持っておく。
type RText struct {
	S   string
	R   []rune
	b2r []int
	r2b []int
}

func NewRText(rs []rune) *RText {
	x := &RText{R: rs}
	var sb strings.Builder
	x.r2b = make([]int, len(rs)+1)
	b := 0
	for i, r := range rs {
		x.r2b[i] = b
		sb.WriteRune(r)
		b += len(string(r))
	}
	x.r2b[len(rs)] = b
	x.S = sb.String()
	x.b2r = make([]int, b+1)
	for i := 0; i < len(rs); i++ {
		for k := x.r2b[i]; k < x.r2b[i+1]; k++ {
			x.b2r[k] = i
		}
	}
	x.b2r[b] = len(rs)
	return x
}

// Match はルーン位置での一致。G[2k], G[2k+1] が第k群（無ければ -1）。
type Match struct {
	G   []int
	txt *RText
}

func (m Match) Start() int { return m.G[0] }
func (m Match) End() int   { return m.G[1] }
func (m Match) Str(k int) string {
	if m.G[2*k] < 0 {
		return ""
	}
	return string(m.txt.R[m.G[2*k]:m.G[2*k+1]])
}

// Find は R[from:to] の範囲で re の一致をすべて返す（位置はルーン位置）。
func (x *RText) Find(re *regexp.Regexp, from, to int) []Match {
	if from < 0 {
		from = 0
	}
	if to > len(x.R) || to < 0 {
		to = len(x.R)
	}
	if from >= to {
		return nil
	}
	base := x.r2b[from]
	idx := re.FindAllStringSubmatchIndex(x.S[base:x.r2b[to]], -1)
	out := make([]Match, 0, len(idx))
	for _, g := range idx {
		rg := make([]int, len(g))
		for i, v := range g {
			if v < 0 {
				rg[i] = -1
			} else {
				rg[i] = x.b2r[base+v]
			}
		}
		out = append(out, Match{G: rg, txt: x})
	}
	return out
}

func (x *RText) FindAll(re *regexp.Regexp) []Match { return x.Find(re, 0, len(x.R)) }

func (x *RText) At(i int) rune {
	if i < 0 || i >= len(x.R) {
		return 0
	}
	return x.R[i]
}

func (x *RText) Sub(a, b int) string {
	if a < 0 {
		a = 0
	}
	if b > len(x.R) {
		b = len(x.R)
	}
	if a >= b {
		return ""
	}
	return string(x.R[a:b])
}

func (x *RText) HasPrefixAt(i int, s string) bool {
	rs := []rune(s)
	if i < 0 || i+len(rs) > len(x.R) {
		return false
	}
	for k, r := range rs {
		if x.R[i+k] != r {
			return false
		}
	}
	return true
}

func isCJK(r rune) bool {
	return (r >= 0x3000 && r <= 0x303f) || (r >= 0x3040 && r <= 0x309f) ||
		(r >= 0x30a0 && r <= 0x30ff) || (r >= 0x3400 && r <= 0x4dbf) ||
		(r >= 0x4e00 && r <= 0x9fff) || (r >= 0xf900 && r <= 0xfaff) ||
		(r >= 0xff00 && r <= 0xffef)
}

// isJA は日本語の文字（かな・漢字・長音）か。
func isJA(r rune) bool {
	return (r >= 'ぁ' && r <= 'ん') || (r >= 'ァ' && r <= 'ヴ') || r == 'ー' ||
		(r >= 0x4e00 && r <= 0x9fff) || r == '々' || r == '〆' || r == 'ヵ' || r == 'ヶ'
}

func isKata(r rune) bool { return (r >= 'ァ' && r <= 'ヴ') || r == 'ー' }
func isKanji(r rune) bool {
	return (r >= 0x4e00 && r <= 0x9fff) || r == '々'
}
func isHira(r rune) bool { return r >= 'ぁ' && r <= 'ん' }
func isASCIIAlnum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}
func isASCIIAlpha(r rune) bool { return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') }

func hasText(rs []rune) bool {
	for _, r := range rs {
		if isCJK(r) || unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

func hasHira(s string) bool {
	for _, r := range s {
		if isHira(r) {
			return true
		}
	}
	return false
}

func runeLen(s string) int { return len([]rune(s)) }

func countNonSpace(s string) int {
	n := 0
	for _, r := range s {
		if !unicode.IsSpace(r) {
			n++
		}
	}
	return n
}

func containsRune(set string, r rune) bool { return r != 0 && strings.ContainsRune(set, r) }
