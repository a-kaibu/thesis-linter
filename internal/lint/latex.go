package lint

import (
	"sort"
	"strings"
	"unicode"
)

// LaTeX ソースを「読める平文」に変換する。平文の各文字が元ソースのどの位置から
// 来たかを pos に持つので，平文で見つけた違反を file:line に戻せる。

type span struct{ A, B int }

type group struct{ CS, CE, Next int }

// readGroup は t[i:] の先頭（空白は読み飛ばす）にある {..} や [..] を読む。
func readGroup(t []rune, i int, open, close rune, end int, skipWS bool) (group, bool) {
	if end < 0 || end > len(t) {
		end = len(t)
	}
	j := i
	if skipWS {
		nl := 0
		for j < end && (t[j] == ' ' || t[j] == '\t' || t[j] == '\n') {
			if t[j] == '\n' {
				nl++
				if nl > 1 {
					return group{}, false
				}
			}
			j++
		}
	}
	if j >= end || t[j] != open {
		return group{}, false
	}
	depth := 0
	for k := j; k < end; k++ {
		c := t[k]
		if c == '\\' {
			k++
			continue
		}
		if c == open {
			depth++
		} else if c == close {
			depth--
			if depth == 0 {
				return group{j + 1, k, k + 1}, true
			}
		}
	}
	return group{j + 1, end, end}, true
}

type arg struct {
	Opt    bool
	CS, CE int
}

// readArgs は [..] と {..} を最大 maxOpt / maxReq 個読む。
func readArgs(t []rune, i, end, maxOpt, maxReq int) ([]arg, int) {
	var args []arg
	nopt, nreq := 0, 0
	k := i
	for {
		if nopt < maxOpt {
			if g, ok := readGroup(t, k, '[', ']', end, true); ok {
				args = append(args, arg{true, g.CS, g.CE})
				nopt++
				k = g.Next
				continue
			}
		}
		if nreq < maxReq {
			if g, ok := readGroup(t, k, '{', '}', end, true); ok {
				args = append(args, arg{false, g.CS, g.CE})
				nreq++
				k = g.Next
				continue
			}
		}
		break
	}
	return args, k
}

func reqArgs(args []arg) []arg {
	var out []arg
	for _, a := range args {
		if !a.Opt {
			out = append(out, a)
		}
	}
	return out
}

var symbols = map[string]string{
	"ldots": "…", "dots": "…", "textellipsis": "…", "textendash": "–", "textemdash": "—",
	"LaTeX": "LaTeX", "TeX": "TeX", "LaTeXe": "LaTeX2e", "pLaTeX": "pLaTeX", "upLaTeX": "upLaTeX",
	"BibTeX": "BibTeX", "times": "×", "texttimes": "×", "degree": "°", "textdegree": "°",
	"textasciitilde": "~", "textbackslash": "\\", "S": "§", "P": "¶", "textregistered": "®",
	"texttrademark": "™", "copyright": "©", "textcopyright": "©", "yen": "¥", "textyen": "¥",
	"euro": "€", "textbar": "|", "textless": "<", "textgreater": ">",
	"textunderscore": "_", "slash": "/", "textperiodcentered": "・", "checkmark": "✓",
	"quad": " ", "qquad": " ", "enspace": " ", "thinspace": " ", "space": " ", "hfill": " ",
}

var textWrappers = setOf("textbf", "textit", "emph", "underline", "textrm", "textsf", "texttt",
	"textmd", "textup", "textsl", "textsc", "textnormal", "mbox", "hbox", "text", "uline", "uwave",
	"sout", "hl", "textgt", "textmc", "kenten", "bou", "fbox", "framebox", "makebox", "tbox",
	"strong", "mathrm", "textsuperscript", "textsubscript", "enquote", "MakeUppercase",
	"MakeLowercase")

var refCmds = setOf("ref", "eqref", "autoref", "cref", "Cref", "pageref", "figref", "tabref",
	"subref", "nameref", "vref", "Vref", "secref", "chapref", "tblref", "algref", "Autoref")

// 出力しないコマンドと引数の数 [opt, req]
var dropCmds = map[string][2]int{
	"label": {0, 1}, "index": {0, 1}, "vspace": {0, 1}, "hspace": {0, 1},
	"includegraphics": {1, 1}, "footnote": {1, 1}, "footnotetext": {1, 1}, "footnotemark": {1, 0},
	"caption": {1, 1}, "captionof": {1, 2}, "bibliographystyle": {0, 1}, "bibliography": {0, 1},
	"addbibresource": {1, 1}, "input": {0, 1}, "include": {0, 1}, "usepackage": {1, 1},
	"newcommand": {2, 2}, "renewcommand": {2, 2}, "providecommand": {2, 2},
	"setlength": {0, 2}, "addtolength": {0, 2}, "addtocounter": {0, 2}, "setcounter": {0, 2},
	"pagestyle": {0, 1}, "thispagestyle": {0, 1}, "nocite": {0, 1}, "begin": {1, 1},
	"end": {0, 1}, "color": {1, 1}, "hyphenation": {0, 1}, "phantom": {0, 1}, "hphantom": {0, 1},
	"vphantom": {0, 1}, "linebreak": {1, 0}, "pagebreak": {1, 0}, "nopagebreak": {1, 0},
	"printbibliography": {1, 0}, "markboth": {0, 2}, "markright": {0, 1}, "rule": {1, 2},
	"raisebox": {0, 2}, "resizebox": {0, 3}, "scalebox": {0, 2}, "addcontentsline": {0, 3},
	"centering": {0, 0}, "raggedright": {0, 0}, "raggedleft": {0, 0}, "noindent": {0, 0},
	"indent": {0, 0}, "newpage": {0, 0}, "clearpage": {0, 0}, "cleardoublepage": {0, 0},
	"maketitle": {0, 0}, "tableofcontents": {0, 0}, "listoffigures": {0, 0},
	"listoftables": {0, 0}, "appendix": {0, 0}, "par": {0, 0}, "hline": {0, 0}, "toprule": {1, 0},
	"midrule": {1, 0}, "bottomrule": {1, 0}, "cline": {0, 1}, "cmidrule": {1, 1}, "vfill": {0, 0},
	"bigskip": {0, 0}, "medskip": {0, 0}, "smallskip": {0, 0}, "small": {0, 0}, "large": {0, 0},
	"Large": {0, 0}, "LARGE": {0, 0}, "huge": {0, 0}, "Huge": {0, 0}, "footnotesize": {0, 0},
	"scriptsize": {0, 0}, "tiny": {0, 0}, "normalsize": {0, 0}, "bfseries": {0, 0},
	"itshape": {0, 0}, "ttfamily": {0, 0}, "rmfamily": {0, 0}, "sffamily": {0, 0},
	"mdseries": {0, 0}, "upshape": {0, 0}, "gtfamily": {0, 0}, "mcfamily": {0, 0},
	"protect": {0, 0}, "relax": {0, 0}, "ignorespaces": {0, 0}, "unskip": {0, 0}, "null": {0, 0},
	"nobreak": {0, 0}, "allowbreak": {0, 0}, "makeatletter": {0, 0}, "makeatother": {0, 0},
	"frontmatter": {0, 0}, "mainmatter": {0, 0}, "backmatter": {0, 0}, "bf": {0, 0},
	"it": {0, 0}, "tt": {0, 0}, "rm": {0, 0}, "sf": {0, 0}, "em": {0, 0}, "sc": {0, 0},
	"leavevmode": {0, 0}, "smallbreak": {0, 0}, "medbreak": {0, 0}, "bigbreak": {0, 0},
	"newline": {0, 0}, "subcaption": {1, 1}, "sidecaption": {1, 1},
}

var citeExtra = setOf("parencite", "textcite", "autocite", "footcite", "Cite", "Parencite",
	"Textcite", "smartcite", "supercite")

func isCite(name string) bool { return strings.HasPrefix(name, "cite") || citeExtra[name] }

func setOf(xs ...string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

type plainOut struct {
	chars []rune
	pos   []int
}

func (o *plainOut) emit(s string, p int) {
	for _, c := range s {
		if c == ' ' && (len(o.chars) == 0 || o.chars[len(o.chars)-1] == ' ') {
			continue
		}
		o.chars = append(o.chars, c)
		o.pos = append(o.pos, p)
	}
}

func (o *plainOut) last() rune {
	if len(o.chars) == 0 {
		return 0
	}
	return o.chars[len(o.chars)-1]
}

// toPlain は t[start:end] を平文にする。skip は飛ばす範囲（ソート済み）。
func toPlain(t []rune, start, end int, skip []span) ([]rune, []int) {
	o := &plainOut{}
	conv(t, start, end, skip, o)
	n := len(o.chars)
	for n > 0 && unicode.IsSpace(o.chars[n-1]) {
		n--
	}
	return o.chars[:n], o.pos[:n]
}

func conv(t []rune, i, end int, skip []span, o *plainOut) {
	si := sort.Search(len(skip), func(k int) bool { return skip[k].B > i })
	for i < end {
		for si < len(skip) && skip[si].B <= i {
			si++
		}
		if si < len(skip) && skip[si].A <= i && i < skip[si].B {
			i = skip[si].B
			continue
		}
		c := t[i]
		switch {
		case c == '\\':
			i = command(t, i, end, skip, o)
		case c == '$':
			if i+1 < end && t[i+1] == '$' {
				j := indexOf(t, "$$", i+2, end)
				if j < 0 {
					j = end
				} else {
					j += 2
				}
				o.emit(" ", i)
				i = j
			} else {
				j := i + 1
				for j < end {
					if t[j] == '\\' {
						j += 2
						continue
					}
					if t[j] == '$' {
						break
					}
					j++
				}
				o.emit("M", i)
				i = min(j+1, end)
			}
		case c == '{' || c == '}':
			i++
		case c == '~':
			o.emit(" ", i)
			i++
		case c == '\n':
			prev := o.last()
			j := i + 1
			for j < end && (t[j] == ' ' || t[j] == '\t') {
				j++
			}
			var nxt rune
			if j < end {
				nxt = t[j]
			}
			if prev != 0 && !isCJK(prev) && nxt != 0 && !isCJK(nxt) && nxt != '\n' && nxt != '%' {
				o.emit(" ", i)
			}
			i = j
		case c == ' ' || c == '\t':
			o.emit(" ", i)
			i++
		case c == '`' && i+1 < end && t[i+1] == '`':
			o.emit("“", i)
			i += 2
		case c == '\'' && i+1 < end && t[i+1] == '\'':
			o.emit("”", i)
			i += 2
		case c == '-' && i+2 < end && t[i+1] == '-' && t[i+2] == '-':
			o.emit("—", i)
			i += 3
		case c == '-' && i+1 < end && t[i+1] == '-':
			o.emit("–", i)
			i += 2
		case c == '&':
			o.emit(" ", i)
			i++
		default:
			o.emit(string(c), i)
			i++
		}
	}
}

func indexOf(t []rune, s string, from, end int) int {
	rs := []rune(s)
	for i := from; i+len(rs) <= end; i++ {
		ok := true
		for k, r := range rs {
			if t[i+k] != r {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}

func skipSpaces(t []rune, k, end int) int {
	for k < end && (t[k] == ' ' || t[k] == '\t') {
		k++
	}
	return k
}

func convFixed(t []rune, a arg, o *plainOut, p int) {
	tmp := &plainOut{}
	conv(t, a.CS, a.CE, nil, tmp)
	o.emit(string(tmp.chars), p)
}

func command(t []rune, i, end int, skip []span, o *plainOut) int {
	j := i + 1
	if j >= end {
		return end
	}
	c := t[j]
	if !(isASCIIAlpha(c) || c == '@') {
		k := j + 1
		switch {
		case strings.ContainsRune("%&_#${}", c):
			o.emit(string(c), i)
			return k
		case c == ' ':
			o.emit(" ", i)
			return k
		case c == '\\':
			if k < end && t[k] == '*' {
				k++
			}
			if g, ok := readGroup(t, k, '[', ']', end, false); ok {
				return g.Next
			}
			return k
		case strings.ContainsRune(",;:!>", c):
			o.emit(" ", i)
			return k
		case c == '(':
			e := indexOf(t, "\\)", k, end)
			if e < 0 {
				e = end
			} else {
				e += 2
			}
			o.emit("M", i)
			return e
		case c == '[':
			e := indexOf(t, "\\]", k, end)
			if e < 0 {
				e = end
			} else {
				e += 2
			}
			o.emit(" ", i)
			return e
		}
		return k
	}
	k := j
	for k < end && (isASCIIAlpha(t[k]) || t[k] == '@') {
		k++
	}
	name := string(t[j:k])
	if k < end && t[k] == '*' {
		k++
	}
	if s, ok := symbols[name]; ok {
		o.emit(s, i)
		if k+1 < end && t[k] == '{' && t[k+1] == '}' {
			return k + 2
		}
		if s == " " {
			return skipSpaces(t, k, end)
		}
		return k
	}
	if name == "verb" {
		if k < end {
			d := t[k]
			e := k + 1
			for e < end && t[e] != d {
				e++
			}
			o.emit("V", i)
			return min(e+1, end)
		}
		return k
	}
	if isCite(name) {
		_, k3 := readArgs(t, k, end, 2, 1)
		o.emit("[1]", i)
		return k3
	}
	if refCmds[name] {
		_, k3 := readArgs(t, k, end, 1, 1)
		o.emit("1", i)
		return k3
	}
	switch name {
	case "url", "nolinkurl", "path":
		if g, ok := readGroup(t, k, '{', '}', end, true); ok {
			o.emit("URL", i)
			return g.Next
		}
		return k
	case "href", "textcolor", "colorbox":
		args, k3 := readArgs(t, k, end, 1, 2)
		req := reqArgs(args)
		if len(req) == 2 {
			conv(t, req[1].CS, req[1].CE, skip, o)
		}
		return k3
	case "ruby", "kana":
		args, k3 := readArgs(t, k, end, 1, 2)
		req := reqArgs(args)
		if len(req) > 0 {
			conv(t, req[0].CS, req[0].CE, skip, o)
		}
		return k3
	case "SI", "qty", "SIrange", "qtyrange", "num", "numrange", "ang", "unit", "si":
		nreq := map[string]int{"SI": 2, "qty": 2, "SIrange": 3, "qtyrange": 3, "num": 1,
			"numrange": 2, "ang": 1, "unit": 1, "si": 1}[name]
		args, k3 := readArgs(t, k, end, 1, nreq)
		req := reqArgs(args)
		var vals []string
		for _, a := range req {
			vals = append(vals, strings.TrimSpace(string(t[a.CS:a.CE])))
		}
		first := ""
		if len(vals) > 0 {
			first = vals[0]
		}
		var s string
		switch name {
		case "unit", "si":
			s = "U"
		case "SI", "qty":
			s = first + "U"
		case "SIrange", "qtyrange":
			if len(vals) >= 2 {
				s = vals[0] + "–" + vals[1] + "U"
			}
		case "numrange":
			if len(vals) >= 2 {
				s = vals[0] + "–" + vals[1]
			}
		case "ang":
			s = first + "°"
		default:
			s = first
		}
		o.emit(s, i)
		return k3
	case "item":
		if g, ok := readGroup(t, k, '[', ']', end, true); ok {
			conv(t, g.CS, g.CE, skip, o)
			o.emit(" ", i)
			return g.Next
		}
		return skipSpaces(t, k, end)
	}
	if textWrappers[name] {
		args, k3 := readArgs(t, k, end, 1, 1)
		for _, a := range args {
			if !a.Opt {
				conv(t, a.CS, a.CE, skip, o)
			}
		}
		return k3
	}
	if n, ok := dropCmds[name]; ok {
		if n[0] == 0 && n[1] == 0 {
			return skipSpaces(t, k, end)
		}
		_, k3 := readArgs(t, k, end, n[0], n[1])
		return k3
	}
	// 不明なコマンド: 引数に日本語が入っていれば中身を出す（\red{修正} など）
	args, k3 := readArgs(t, k, end, 2, 3)
	if len(args) == 0 {
		return skipSpaces(t, k, end)
	}
	for _, a := range args {
		if a.Opt {
			continue
		}
		for _, r := range t[a.CS:a.CE] {
			if isCJK(r) {
				conv(t, a.CS, a.CE, skip, o)
				break
			}
		}
	}
	return k3
}

// ---------------------------------------------------------------- 文の分割

var abbrevBeforeDot = setOf("al", "Fig", "fig", "Figs", "Eq", "eq", "Eqs", "pp", "p", "e.g",
	"i.e", "etc", "vs", "No", "Vol", "vol", "Proc", "Dr", "Mr", "Ms", "Inc", "Ltd", "cf", "Sec",
	"Ch", "Tab", "approx", "Jan", "Feb", "Mar", "Apr", "Jun", "Jul", "Aug", "Sep", "Sept", "Oct",
	"Nov", "Dec", "Univ", "Conf", "Int", "Trans", "ed", "eds", "Ref", "Refs")

const terminators = "．。！？!?"
const closers = "」』）)”’\"']】"

func periodEnds(p []rune, i int) bool {
	var prev, nxt rune
	if i > 0 {
		prev = p[i-1]
	}
	if i+1 < len(p) {
		nxt = p[i+1]
	}
	if isCJK(prev) {
		return true
	}
	if nxt != 0 && nxt != ' ' && nxt != '\n' && !isCJK(nxt) {
		return false
	}
	k := i
	for k > 0 && (isASCIIAlpha(p[k-1]) || p[k-1] == '.') {
		k--
	}
	w := string(p[k:i])
	if abbrevBeforeDot[w] || (len(w) == 1 && unicode.IsUpper([]rune(w)[0])) {
		return false
	}
	if nxt == ' ' {
		if i+2 >= len(p) {
			return true
		}
		nn := p[i+2]
		return unicode.IsUpper(nn) || isCJK(nn) || unicode.IsDigit(nn)
	}
	return true
}

// splitSentences は平文を文に分け，(start, end) の組を返す。
func splitSentences(p []rune) [][2]int {
	var out [][2]int
	push := func(s, e int) {
		for s < e && (p[s] == ' ' || p[s] == '\n') {
			s++
		}
		if s < e && hasText(p[s:e]) {
			out = append(out, [2]int{s, e})
		}
	}
	start := 0
	for i := 0; i < len(p); i++ {
		ch := p[i]
		if strings.ContainsRune(terminators, ch) || (ch == '.' && periodEnds(p, i)) {
			j := i + 1
			for j < len(p) && (strings.ContainsRune(closers, p[j]) ||
				strings.ContainsRune(terminators, p[j])) {
				j++
			}
			push(start, j)
			start = j
			i = j - 1
		}
	}
	push(start, len(p))
	return out
}
