package lint

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// 論文ソース（\input 展開済み）を読み込み，構造・段落・文・図表・引用を取り出す。

var levels = map[string]int{"part": 0, "chapter": 1, "section": 2, "subsection": 3,
	"subsubsection": 4}

var (
	headRe     = regexp.MustCompile(`\\(part|chapter|section|subsection|subsubsection)(\*?)`)
	inputRe    = regexp.MustCompile(`\\(input|include|subfile|subfileinclude)\s*\{\s*([^}]+?)\s*\}`)
	envRe      = regexp.MustCompile(`\\(begin|end)\s*\{([^{}]+)\}`)
	labelRe    = regexp.MustCompile(`\\label\s*\{([^}]*)\}`)
	citeRe     = regexp.MustCompile(`\\(cite[A-Za-z]*|parencite|textcite|autocite|footcite|Cite|Parencite|Textcite|smartcite|supercite)\*?`)
	footnoteRe = regexp.MustCompile(`\\footnote`)
	captionRe  = regexp.MustCompile(`\\(caption|subcaption|captionof)\*?`)
	pkgRe      = regexp.MustCompile(`\\(?:usepackage|RequirePackage)\s*(?:\[([^\]]*)\])?\s*\{([^}]*)\}`)
	bibitemRe  = regexp.MustCompile(`\\bibitem\s*(?:\[[^\]]*\])?\s*\{([^}]*)\}`)
	suppressRe = regexp.MustCompile(`thesislint-(disable-next-line|disable-line|disable|enable)\b[ \t]*([\w.\-*, \t]*)`)
	parRe      = regexp.MustCompile(`\\par\b`)
	itemRe     = regexp.MustCompile(`\\item\b`)
	graphicsRe = regexp.MustCompile(`\\includegraphics\*?`)
	refRe      *regexp.Regexp
)

func init() {
	var names []string
	for k := range refCmds {
		names = append(names, k)
	}
	sort.Strings(names)
	refRe = regexp.MustCompile(`\\(` + strings.Join(names, "|") + `)\*?\s*\{([^}]*)\}`)
}

var floatEnvs = map[string]string{"figure": "figure", "figure*": "figure", "table": "table",
	"table*": "table", "wrapfigure": "figure", "wraptable": "table", "SCfigure": "figure",
	"sidewaysfigure": "figure", "sidewaystable": "table"}

var mathEnvs = setOf("equation", "equation*", "align", "align*", "gather", "gather*", "multline",
	"multline*", "eqnarray", "eqnarray*", "displaymath", "math", "flalign", "flalign*", "alignat",
	"alignat*", "split", "cases", "dmath", "dmath*")

var nonparaBase = setOf("subfigure", "subtable", "minipage", "tabular", "tabular*", "tabularx",
	"longtable", "algorithm", "algorithmic", "algorithm2e", "lstlisting", "verbatim", "Verbatim",
	"minted", "tikzpicture", "thebibliography", "titlepage", "center", "quote", "quotation",
	"comment", "picture", "landscape")

var tabularEnvs = setOf("tabular", "tabular*", "tabularx", "longtable", "tabulary", "array")

type Line struct {
	File   string
	Lineno int
	Text   string
	Raw    string
	Blank  bool
}

type Env struct {
	Name                     string
	Begin, CStart, CEnd, End int
	Parent                   *Env
	Children                 []*Env
}

type Heading struct {
	Cmd          string
	Level        int
	Starred      bool
	Start, End   int
	TStart, TEnd int
	Title        string
	Parent       *Heading
	Children     []*Heading
	Units        []*Unit
	Floats       []*Float
}

func (h *Heading) Walk(fn func(*Heading)) {
	fn(h)
	for _, c := range h.Children {
		c.Walk(fn)
	}
}

func (h *Heading) AllParagraphs() []*Unit {
	var out []*Unit
	h.Walk(func(x *Heading) { out = append(out, x.Units...) })
	return out
}

func (h *Heading) AllFloats() []*Float {
	var out []*Float
	h.Walk(func(x *Heading) { out = append(out, x.Floats...) })
	return out
}

// Unit は文章のひとかたまり（段落・キャプション・箇条書き・見出し・脚注など）。
type Unit struct {
	Kind, Region string
	Start, End   int
	P            *RText
	Pos          []int
	Node         *Heading
	HasList      bool
	sents        [][2]int
}

func (u *Unit) Plain() string { return u.P.S }

func (u *Unit) Sentences() [][2]int {
	if u.sents == nil {
		u.sents = splitSentences(u.P.R)
		if u.sents == nil {
			u.sents = [][2]int{}
		}
	}
	return u.sents
}

func (u *Unit) Sent(i int) string { s := u.Sentences()[i]; return u.P.Sub(s[0], s[1]) }

func (u *Unit) Offset(idx int) int {
	if len(u.Pos) == 0 {
		return u.Start
	}
	if idx < 0 {
		idx = 0
	}
	if idx >= len(u.Pos) {
		idx = len(u.Pos) - 1
	}
	return u.Pos[idx]
}

func (u *Unit) SentenceAt(idx int) (string, int) {
	for _, s := range u.Sentences() {
		if s[0] <= idx && idx < s[1] {
			return u.P.Sub(s[0], s[1]), idx - s[0]
		}
	}
	return u.P.Sub(idx-20, idx+30), min(idx, 20)
}

type Graphic struct {
	Off       int
	Opt, File string
}

type Float struct {
	Env       *Env
	Kind      string
	Placement *string
	Captions  []*Unit
	CapOffs   []int
	Labels    []struct {
		Off int
		Key string
	}
	Graphics []Graphic
	Tabulars []*Env
	Node     *Heading
}

type Cite struct {
	Start, End int
	Keys       []string
}

type BibItem struct {
	Key  string
	Off  int
	Unit *Unit
}

type Doc struct {
	Cfg       *Config
	MainPath  string
	Root      string
	Files     []string
	Lines     []Line
	Missing   []string
	T         *RText
	lineStart []int

	suppressLine  map[string]map[string]bool
	suppressBlock map[string]map[string]bool

	abstractEnvs, listEnvs, nonparaEnvs map[string]bool
	Envs                                []*Env
	HasPreamble                         bool
	BodyStart, BodyEnd                  int
	AppendixStart, BibStart             int // -1 if none
	AbstractRanges                      []span
	Packages                            map[string]string
	DocClass, BibStyle                  string
	RootNode                            *Heading
	Headings                            []*Heading
	headStarts                          []int
	TopLevel                            int
	nonpara                             []span
	footnotes                           [][3]int
	Units                               []*Unit
	TitleUnits                          []*Unit
	BibItems                            []BibItem
	Floats                              []*Float
	Labels                              map[string]int
	Refs                                map[string][]int
	Cites                               []Cite
	CitedKeys                           []string
	BibFiles, BibMissing                []string
	Bib                                 map[string]*BibEntry
	BibOrder                            []string
}

func LoadDoc(mainPath string, cfg *Config) (*Doc, error) {
	abs, err := filepath.Abs(mainPath)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, err
	}
	d := &Doc{Cfg: cfg, MainPath: mainPath, Root: filepath.Dir(abs), AppendixStart: -1, BibStart: -1}
	d.load(abs, nil)
	var sb strings.Builder
	for i, l := range d.Lines {
		if i > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(l.Text)
	}
	rs := []rune(sb.String())
	d.lineStart = make([]int, len(d.Lines))
	off := 0
	for i, l := range d.Lines {
		d.lineStart[i] = off
		off += runeLen(l.Text) + 1
	}
	d.blankUnparsed(rs)
	d.T = NewRText(rs)
	d.parseSuppressions()
	g := cfg.General
	d.abstractEnvs = setOf(g.AbstractEnvs...)
	d.listEnvs = setOf(g.ListEnvs...)
	d.nonparaEnvs = map[string]bool{}
	for _, m := range []map[string]bool{nonparaBase, mathEnvs, d.listEnvs, d.abstractEnvs,
		setOf(g.NonparaEnvsExtra...)} {
		for k := range m {
			d.nonparaEnvs[k] = true
		}
	}
	for k := range floatEnvs {
		d.nonparaEnvs[k] = true
	}
	d.parseEnvs()
	d.findRegions()
	d.findPackages()
	d.findHeadings()
	d.computeNonpara()
	d.buildUnits()
	d.findFloats()
	d.findRefsCites()
	d.loadBib()
	d.assignNodes()
	return d, nil
}

// ---------------------------------------------------------------- 読み込み

func stripComment(s string) string {
	i := 0
	for {
		j := strings.IndexByte(s[i:], '%')
		if j < 0 {
			return s
		}
		j += i
		n := 0
		for k := j - 1; k >= 0 && s[k] == '\\'; k-- {
			n++
		}
		if n%2 == 0 {
			return s[:j]
		}
		i = j + 1
	}
}

func (d *Doc) rel(p string) string {
	if r, err := filepath.Rel(".", p); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	return p
}

func (d *Doc) load(path string, stack []string) {
	for _, s := range stack {
		if s == path {
			return
		}
	}
	if len(stack) > 20 {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	rel := d.rel(path)
	found := false
	for _, f := range d.Files {
		if f == rel {
			found = true
		}
	}
	if !found {
		d.Files = append(d.Files, rel)
	}
	content := strings.ReplaceAll(string(b), "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")
	content = strings.TrimPrefix(content, "\ufeff")
	for i, raw := range strings.Split(content, "\n") {
		lineno := i + 1
		text := stripComment(raw)
		blank := strings.TrimSpace(raw) == ""
		pos := 0
		matched := false
		for _, m := range inputRe.FindAllStringSubmatchIndex(text, -1) {
			target := d.resolve(text[m[4]:m[5]], filepath.Dir(path))
			if target == "" {
				d.Missing = append(d.Missing, rel+": "+text[m[4]:m[5]])
				continue
			}
			matched = true
			if pre := text[pos:m[0]]; strings.TrimSpace(pre) != "" {
				d.Lines = append(d.Lines, Line{rel, lineno, pre, raw, false})
			}
			d.load(target, append(stack, path))
			pos = m[1]
		}
		if !matched {
			d.Lines = append(d.Lines, Line{rel, lineno, text, raw, blank})
		} else if rest := text[pos:]; strings.TrimSpace(rest) != "" {
			d.Lines = append(d.Lines, Line{rel, lineno, rest, raw, false})
		}
	}
}

func (d *Doc) resolve(name, curDir string) string {
	name = strings.TrimSpace(name)
	for _, base := range []string{d.Root, curDir} {
		for _, c := range []string{name, name + ".tex"} {
			p := filepath.Join(base, c)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return ""
}

func blankRange(rs []rune, a, b int) {
	for k := a; k < b && k < len(rs); k++ {
		if rs[k] != '\n' {
			rs[k] = ' '
		}
	}
}

// verbatim 系・\iffalse…\fi・\verb の中身は空白にしてルールの対象から外す。
func (d *Doc) blankUnparsed(rs []rune) {
	s := string(rs)
	x := NewRText(rs)
	_ = s
	for _, name := range []string{"verbatim", "verbatim*", "Verbatim", "lstlisting", "minted", "comment"} {
		open := "\\begin{" + name + "}"
		close := "\\end{" + name + "}"
		i := 0
		for {
			a := indexOf(rs, open, i, len(rs))
			if a < 0 {
				break
			}
			b := indexOf(rs, close, a+len([]rune(open)), len(rs))
			if b < 0 {
				b = len(rs)
			}
			blankRange(rs, a+len([]rune(open)), b)
			i = b + 1
		}
	}
	for _, m := range x.FindAll(regexp.MustCompile(`(?s)\\iffalse\b(.*?)\\fi\b`)) {
		blankRange(rs, m.G[2], m.G[3])
	}
	for i := 0; i < len(rs); i++ {
		if rs[i] == '\\' && i+5 < len(rs) && string(rs[i+1:i+5]) == "verb" && !isASCIIAlpha(rs[i+5]) {
			k := i + 5
			if rs[k] == '*' {
				k++
			}
			if k >= len(rs) {
				break
			}
			dch := rs[k]
			e := k + 1
			for e < len(rs) && rs[e] != dch && rs[e] != '\n' {
				e++
			}
			blankRange(rs, k+1, e)
			i = e
		}
	}
}

// ---------------------------------------------------------------- 位置

func (d *Doc) LineIndex(off int) int {
	i := sort.Search(len(d.lineStart), func(k int) bool { return d.lineStart[k] > off }) - 1
	if i < 0 {
		return 0
	}
	return i
}

func (d *Doc) Loc(off int) (string, int, int) {
	if len(d.Lines) == 0 {
		return d.MainPath, 1, 1
	}
	li := d.LineIndex(off)
	l := d.Lines[li]
	return l.File, l.Lineno, off - d.lineStart[li] + 1
}

func (d *Doc) SourceLine(off int) string {
	if len(d.Lines) == 0 {
		return ""
	}
	return d.Lines[d.LineIndex(off)].Text
}

// ---------------------------------------------------------------- 抑制コメント

func (d *Doc) parseSuppressions() {
	d.suppressLine = map[string]map[string]bool{}
	d.suppressBlock = map[string]map[string]bool{}
	state := map[string]map[string]bool{}
	pending := map[string]map[string]bool{}
	seen := map[string]bool{}
	key := func(f string, n int) string { return f + "\x00" + itoa(n) }
	add := func(m map[string]map[string]bool, k string, rules map[string]bool) {
		if m[k] == nil {
			m[k] = map[string]bool{}
		}
		for r := range rules {
			m[k][r] = true
		}
	}
	for _, l := range d.Lines {
		k := key(l.File, l.Lineno)
		if seen[k] {
			continue
		}
		seen[k] = true
		if state[l.File] == nil {
			state[l.File] = map[string]bool{}
		}
		cur := state[l.File]
		if p, ok := pending[l.File]; ok {
			add(d.suppressLine, k, p)
			delete(pending, l.File)
		}
		for _, m := range suppressRe.FindAllStringSubmatch(l.Raw, -1) {
			rules := map[string]bool{}
			for _, r := range regexp.MustCompile(`[,\s]+`).Split(strings.TrimSpace(m[2]), -1) {
				if r != "" {
					rules[r] = true
				}
			}
			if len(rules) == 0 {
				rules["*"] = true
			}
			switch m[1] {
			case "disable-line":
				add(d.suppressLine, k, rules)
			case "disable-next-line":
				if pending[l.File] == nil {
					pending[l.File] = map[string]bool{}
				}
				for r := range rules {
					pending[l.File][r] = true
				}
			case "disable":
				for r := range rules {
					cur[r] = true
				}
			case "enable":
				if rules["*"] {
					for r := range cur {
						delete(cur, r)
					}
				} else {
					for r := range rules {
						delete(cur, r)
					}
				}
			}
		}
		if len(cur) > 0 {
			add(d.suppressBlock, k, cur)
		}
	}
}

func ruleMatches(id, pat string) bool {
	if pat == "*" || pat == id {
		return true
	}
	p := strings.TrimSuffix(strings.TrimSuffix(pat, "*"), ".")
	return strings.HasPrefix(id, p+".")
}

func (d *Doc) IsSuppressed(rule, file string, line int) bool {
	k := file + "\x00" + itoa(line)
	for _, m := range []map[string]map[string]bool{d.suppressLine, d.suppressBlock} {
		for r := range m[k] {
			if ruleMatches(rule, r) {
				return true
			}
		}
	}
	return false
}

// ---------------------------------------------------------------- 環境と領域

func (d *Doc) parseEnvs() {
	var stack []*Env
	for _, m := range d.T.FindAll(envRe) {
		kind, name := m.Str(1), strings.TrimSpace(m.Str(2))
		if kind == "begin" {
			e := &Env{Name: name, Begin: m.Start(), CStart: m.End(), CEnd: -1, End: -1}
			if len(stack) > 0 {
				e.Parent = stack[len(stack)-1]
				e.Parent.Children = append(e.Parent.Children, e)
			}
			stack = append(stack, e)
			d.Envs = append(d.Envs, e)
			continue
		}
		for k := len(stack) - 1; k >= 0; k-- {
			if stack[k].Name == name {
				for _, e := range stack[k+1:] {
					e.CEnd, e.End = m.Start(), m.Start()
				}
				stack[k].CEnd, stack[k].End = m.Start(), m.End()
				stack = stack[:k]
				break
			}
		}
	}
	for _, e := range stack {
		e.CEnd, e.End = len(d.T.R), len(d.T.R)
	}
}

func (d *Doc) findRegions() {
	n := len(d.T.R)
	d.BodyStart, d.BodyEnd = 0, n
	if ms := d.T.FindAll(regexp.MustCompile(`\\begin\s*\{document\}`)); len(ms) > 0 {
		d.HasPreamble = true
		d.BodyStart = ms[0].End()
	}
	if ms := d.T.FindAll(regexp.MustCompile(`\\end\s*\{document\}`)); len(ms) > 0 {
		d.BodyEnd = ms[0].Start()
	}
	for _, m := range d.T.Find(regexp.MustCompile(`\\appendix\b`), d.BodyStart, d.BodyEnd) {
		d.AppendixStart = m.Start()
		break
	}
	for _, m := range d.T.Find(regexp.MustCompile(`\\bibliography\s*\{|\\begin\s*\{thebibliography\}|\\printbibliography`), d.BodyStart, d.BodyEnd) {
		d.BibStart = m.Start()
		break
	}
	for _, e := range d.Envs {
		if d.abstractEnvs[e.Name] {
			d.AbstractRanges = append(d.AbstractRanges, span{e.Begin, e.End})
		}
	}
}

func (d *Doc) RegionOf(off int) string {
	if off < d.BodyStart {
		return "preamble"
	}
	for _, r := range d.AbstractRanges {
		if r.A <= off && off < r.B {
			return "abstract"
		}
	}
	ap, bs := d.AppendixStart, d.BibStart
	if ap >= 0 && off >= ap && (bs < 0 || bs < ap || off < bs) {
		return "appendix"
	}
	if bs >= 0 && off >= bs {
		return "bib"
	}
	return "main"
}

func (d *Doc) findPackages() {
	d.Packages = map[string]string{}
	end := len(d.T.R)
	if d.HasPreamble {
		end = d.BodyStart
	}
	for _, m := range d.T.Find(pkgRe, 0, end) {
		for _, name := range strings.Split(m.Str(2), ",") {
			d.Packages[strings.TrimSpace(name)] = m.Str(1)
		}
	}
	if ms := d.T.Find(regexp.MustCompile(`\\documentclass\s*(?:\[[^\]]*\])?\s*\{([^}]*)\}`), 0, end); len(ms) > 0 {
		d.DocClass = strings.TrimSpace(ms[0].Str(1))
	}
	if ms := d.T.FindAll(regexp.MustCompile(`\\bibliographystyle\s*\{([^}]*)\}`)); len(ms) > 0 {
		d.BibStyle = strings.TrimSpace(ms[0].Str(1))
	}
}

func (d *Doc) findHeadings() {
	t := d.T.R
	d.RootNode = &Heading{Cmd: "root", Level: -1, Title: "(文書)"}
	stack := []*Heading{d.RootNode}
	for _, m := range d.T.Find(headRe, d.BodyStart, d.BodyEnd) {
		k := m.End()
		if k < len(t) && (isASCIIAlpha(t[k]) || t[k] == '@') {
			continue
		}
		if g, ok := readGroup(t, k, '[', ']', -1, true); ok {
			k = g.Next
		}
		g, ok := readGroup(t, k, '{', '}', -1, true)
		if !ok {
			continue
		}
		h := &Heading{Cmd: m.Str(1), Level: levels[m.Str(1)], Starred: m.Str(2) == "*",
			Start: m.Start(), End: g.Next, TStart: g.CS, TEnd: g.CE}
		p, _ := toPlain(t, g.CS, g.CE, nil)
		h.Title = strings.TrimSpace(string(p))
		for stack[len(stack)-1].Level >= h.Level {
			stack = stack[:len(stack)-1]
		}
		h.Parent = stack[len(stack)-1]
		h.Parent.Children = append(h.Parent.Children, h)
		stack = append(stack, h)
		d.Headings = append(d.Headings, h)
		d.headStarts = append(d.headStarts, h.Start)
	}
	d.TopLevel = 99
	for _, h := range d.Headings {
		if h.Level > 0 && h.Level < d.TopLevel {
			d.TopLevel = h.Level
		}
	}
	if d.TopLevel == 99 {
		d.TopLevel = 1
	}
}

func (d *Doc) NodeAt(off int) *Heading {
	i := sort.Search(len(d.headStarts), func(k int) bool { return d.headStarts[k] > off }) - 1
	if i < 0 {
		return d.RootNode
	}
	return d.Headings[i]
}

func (d *Doc) TopNode(h *Heading) *Heading {
	for h != nil && h.Parent != nil && h.Parent.Level >= 0 {
		h = h.Parent
	}
	if h == nil || h.Level < 0 {
		return nil
	}
	return h
}

// ---------------------------------------------------------------- 段落など

func mergeSpans(in []span) []span {
	sort.Slice(in, func(i, j int) bool { return in[i].A < in[j].A })
	var out []span
	for _, s := range in {
		if len(out) > 0 && s.A <= out[len(out)-1].B {
			if s.B > out[len(out)-1].B {
				out[len(out)-1].B = s.B
			}
		} else {
			out = append(out, s)
		}
	}
	return out
}

func inSpans(off int, sp []span) bool {
	i := sort.Search(len(sp), func(k int) bool { return sp[k].B > off })
	return i < len(sp) && sp[i].A <= off
}

func (d *Doc) computeNonpara() {
	var rng []span
	for _, e := range d.Envs {
		if d.nonparaEnvs[e.Name] {
			rng = append(rng, span{e.Begin, e.End})
		}
	}
	for _, h := range d.Headings {
		rng = append(rng, span{h.Start, h.End})
	}
	for _, m := range d.T.Find(footnoteRe, d.BodyStart, d.BodyEnd) {
		if m.End() < len(d.T.R) && isASCIIAlpha(d.T.R[m.End()]) {
			continue
		}
		args, k := readArgs(d.T.R, m.End(), d.BodyEnd, 1, 1)
		if req := reqArgs(args); len(req) > 0 {
			rng = append(rng, span{m.Start(), k})
			d.footnotes = append(d.footnotes, [3]int{m.Start(), req[0].CS, req[0].CE})
		}
	}
	d.nonpara = mergeSpans(rng)
}

func (d *Doc) chunks(start, end int, skip []span, extra []int) []span {
	br := map[int]bool{}
	for _, b := range extra {
		if start < b && b < end {
			br[b] = true
		}
	}
	first, last := d.LineIndex(start), d.LineIndex(end)
	for li := first; li <= last && li < len(d.Lines); li++ {
		off := d.lineStart[li]
		if d.Lines[li].Blank && start < off && off < end && !inSpans(off, skip) {
			br[off] = true
		}
	}
	for _, m := range d.T.Find(parRe, start, end) {
		br[m.Start()] = true
	}
	var pts []int
	for b := range br {
		pts = append(pts, b)
	}
	sort.Ints(pts)
	var segs []span
	prev := start
	for _, b := range pts {
		segs = append(segs, span{prev, b})
		prev = b
	}
	return append(segs, span{prev, end})
}

func trimLeft(p []rune, pos []int) ([]rune, []int) {
	k := 0
	for k < len(p) && (p[k] == ' ' || p[k] == '\n') {
		k++
	}
	return p[k:], pos[k:]
}

func (d *Doc) newUnit(kind, region string, a, b int, p []rune, pos []int) *Unit {
	p, pos = trimLeft(p, pos)
	return &Unit{Kind: kind, Region: region, Start: a, End: b, P: NewRText(p), Pos: pos}
}

func (d *Doc) mkUnits(kind string, start, end int, skip []span, region string, extra []int) []*Unit {
	var out []*Unit
	for _, c := range d.chunks(start, end, skip, extra) {
		p, pos := toPlain(d.T.R, c.A, c.B, skip)
		if !hasText(p) {
			continue
		}
		reg := region
		if reg == "" {
			reg = d.RegionOf(c.A)
		}
		u := d.newUnit(kind, reg, c.A, c.B, p, pos)
		for _, e := range d.Envs {
			if d.listEnvs[e.Name] && c.A <= e.Begin && e.Begin < c.B {
				u.HasList = true
				break
			}
		}
		out = append(out, u)
	}
	return out
}

func (d *Doc) buildUnits() {
	t := d.T.R
	var breaks []int
	for _, h := range d.Headings {
		breaks = append(breaks, h.Start, h.End)
	}
	for _, r := range d.AbstractRanges {
		breaks = append(breaks, r.A, r.B)
	}
	for _, m := range d.T.Find(regexp.MustCompile(`\\(appendix|maketitle|tableofcontents|bibliography|printbibliography)\b`), d.BodyStart, d.BodyEnd) {
		breaks = append(breaks, m.Start())
	}
	if d.BibStart >= 0 {
		breaks = append(breaks, d.BibStart)
	}
	for _, u := range d.mkUnits("paragraph", d.BodyStart, d.BodyEnd, d.nonpara, "", breaks) {
		if u.Region != "bib" && u.Region != "preamble" {
			d.Units = append(d.Units, u)
		}
	}
	// abstract 環境の段落
	for _, e := range d.Envs {
		if !d.abstractEnvs[e.Name] {
			continue
		}
		var skip []span
		for _, c := range e.Children {
			if d.nonparaEnvs[c.Name] {
				skip = append(skip, span{c.Begin, c.End})
			}
		}
		d.Units = append(d.Units, d.mkUnits("paragraph", e.CStart, e.CEnd, mergeSpans(skip), "abstract", nil)...)
	}
	// 箇条書きの項目
	for _, e := range d.Envs {
		if !d.listEnvs[e.Name] || e.Begin < d.BodyStart {
			continue
		}
		var kids []span
		for _, c := range e.Children {
			kids = append(kids, span{c.Begin, c.End})
		}
		kids = mergeSpans(kids)
		skip := append([]span{}, kids...)
		for _, s := range d.nonpara {
			if e.CStart <= s.A && s.B <= e.CEnd {
				skip = append(skip, s)
			}
		}
		skip = mergeSpans(skip)
		var items []int
		for _, m := range d.T.Find(itemRe, e.CStart, e.CEnd) {
			if !inSpans(m.Start(), kids) {
				items = append(items, m.Start())
			}
		}
		for i, s := range items {
			b := e.CEnd
			if i+1 < len(items) {
				b = items[i+1]
			}
			p, pos := toPlain(t, s, b, skip)
			if hasText(p) {
				d.Units = append(d.Units, d.newUnit("item", d.RegionOf(s), s, b, p, pos))
			}
		}
	}
	// 見出し
	for _, h := range d.Headings {
		p, pos := toPlain(t, h.TStart, h.TEnd, nil)
		u := d.newUnit("heading", d.RegionOf(h.Start), h.TStart, h.TEnd, p, pos)
		u.Node = h
		d.Units = append(d.Units, u)
	}
	// 表題
	var cmds []string
	for _, c := range d.Cfg.General.TitleCommands {
		cmds = append(cmds, regexp.QuoteMeta(c))
	}
	if len(cmds) > 0 {
		re := regexp.MustCompile(`\\(` + strings.Join(cmds, "|") + `)\b`)
		for _, m := range d.T.FindAll(re) {
			args, _ := readArgs(t, m.End(), len(t), 1, 1)
			if req := reqArgs(args); len(req) > 0 {
				p, pos := toPlain(t, req[0].CS, req[0].CE, nil)
				if strings.TrimSpace(string(p)) != "" {
					u := d.newUnit("title", "title", req[0].CS, req[0].CE, p, pos)
					d.TitleUnits = append(d.TitleUnits, u)
					d.Units = append(d.Units, u)
				}
			}
		}
	}
	// 脚注
	for _, f := range d.footnotes {
		p, pos := toPlain(t, f[1], f[2], nil)
		if hasText(p) {
			d.Units = append(d.Units, d.newUnit("footnote", d.RegionOf(f[0]), f[1], f[2], p, pos))
		}
	}
	// thebibliography の項目
	for _, e := range d.Envs {
		if e.Name != "thebibliography" {
			continue
		}
		ms := d.T.Find(bibitemRe, e.CStart, e.CEnd)
		for i, m := range ms {
			b := e.CEnd
			if i+1 < len(ms) {
				b = ms[i+1].Start()
			}
			p, pos := toPlain(t, m.End(), b, nil)
			u := d.newUnit("bibitem", "bib", m.End(), b, p, pos)
			d.BibItems = append(d.BibItems, BibItem{strings.TrimSpace(m.Str(1)), m.Start(), u})
			d.Units = append(d.Units, u)
		}
	}
}

func (d *Doc) findFloats() {
	t := d.T.R
	for _, e := range d.Envs {
		kind, ok := floatEnvs[e.Name]
		if !ok || e.Begin < d.BodyStart {
			continue
		}
		f := &Float{Env: e, Kind: kind}
		if e.Name != "wrapfigure" && e.Name != "wraptable" {
			if g, ok := readGroup(t, e.CStart, '[', ']', e.CEnd, false); ok {
				s := strings.TrimSpace(string(t[g.CS:g.CE]))
				f.Placement = &s
			}
		}
		for _, m := range d.T.Find(captionRe, e.CStart, e.CEnd) {
			if m.End() < len(t) && isASCIIAlpha(t[m.End()]) {
				continue
			}
			nreq := 1
			if m.Str(1) == "captionof" {
				nreq = 2
			}
			args, _ := readArgs(t, m.End(), e.CEnd, 1, nreq)
			req := reqArgs(args)
			if len(req) == 0 {
				continue
			}
			r := req[len(req)-1]
			p, pos := toPlain(t, r.CS, r.CE, nil)
			u := d.newUnit("caption", d.RegionOf(m.Start()), r.CS, r.CE, p, pos)
			f.Captions = append(f.Captions, u)
			f.CapOffs = append(f.CapOffs, m.Start())
			d.Units = append(d.Units, u)
		}
		for _, m := range d.T.Find(labelRe, e.CStart, e.CEnd) {
			f.Labels = append(f.Labels, struct {
				Off int
				Key string
			}{m.Start(), strings.TrimSpace(m.Str(1))})
		}
		for _, m := range d.T.Find(graphicsRe, e.CStart, e.CEnd) {
			args, _ := readArgs(t, m.End(), e.CEnd, 1, 1)
			g := Graphic{Off: m.Start()}
			for _, a := range args {
				if a.Opt {
					g.Opt = string(t[a.CS:a.CE])
				} else {
					g.File = strings.TrimSpace(string(t[a.CS:a.CE]))
				}
			}
			f.Graphics = append(f.Graphics, g)
		}
		for _, c := range d.Envs {
			if tabularEnvs[c.Name] && e.CStart <= c.Begin && c.Begin < e.CEnd {
				f.Tabulars = append(f.Tabulars, c)
			}
		}
		d.Floats = append(d.Floats, f)
	}
}

func (d *Doc) findRefsCites() {
	d.Labels = map[string]int{}
	for _, m := range d.T.Find(labelRe, d.BodyStart, d.BodyEnd) {
		k := strings.TrimSpace(m.Str(1))
		if _, ok := d.Labels[k]; !ok {
			d.Labels[k] = m.Start()
		}
	}
	d.Refs = map[string][]int{}
	for _, m := range d.T.Find(refRe, d.BodyStart, d.BodyEnd) {
		for _, k := range strings.Split(m.Str(2), ",") {
			k = strings.TrimSpace(k)
			d.Refs[k] = append(d.Refs[k], m.Start())
		}
	}
	seen := map[string]bool{}
	for _, m := range d.T.Find(citeRe, d.BodyStart, d.BodyEnd) {
		if m.End() < len(d.T.R) && isASCIIAlpha(d.T.R[m.End()]) {
			continue
		}
		args, k := readArgs(d.T.R, m.End(), d.BodyEnd, 2, 1)
		req := reqArgs(args)
		if len(req) == 0 {
			continue
		}
		var keys []string
		for _, x := range strings.Split(string(d.T.R[req[0].CS:req[0].CE]), ",") {
			if x = strings.TrimSpace(x); x != "" {
				keys = append(keys, x)
				if !seen[x] && x != "*" {
					seen[x] = true
					d.CitedKeys = append(d.CitedKeys, x)
				}
			}
		}
		d.Cites = append(d.Cites, Cite{m.Start(), k, keys})
	}
}

func (d *Doc) loadBib() {
	var files []string
	for _, m := range d.T.FindAll(regexp.MustCompile(`\\bibliography\s*\{([^}]*)\}`)) {
		for _, f := range strings.Split(m.Str(1), ",") {
			if f = strings.TrimSpace(f); f != "" {
				files = append(files, f)
			}
		}
	}
	for _, m := range d.T.FindAll(regexp.MustCompile(`\\addbibresource\s*(?:\[[^\]]*\])?\s*\{([^}]*)\}`)) {
		files = append(files, strings.TrimSpace(m.Str(1)))
	}
	d.Bib = map[string]*BibEntry{}
	for _, f := range files {
		path := ""
		for _, c := range []string{f, f + ".bib"} {
			p := filepath.Join(d.Root, c)
			if st, err := os.Stat(p); err == nil && !st.IsDir() && strings.HasSuffix(p, ".bib") {
				path = p
				break
			}
		}
		if path == "" {
			d.BibMissing = append(d.BibMissing, f)
			continue
		}
		rel := d.rel(path)
		d.BibFiles = append(d.BibFiles, rel)
		ents, order, err := parseBibFile(path, rel)
		if err != nil {
			continue
		}
		for _, k := range order {
			if _, ok := d.Bib[k]; !ok {
				d.Bib[k] = ents[k]
				d.BibOrder = append(d.BibOrder, k)
			}
		}
	}
}

func (d *Doc) assignNodes() {
	for _, u := range d.Units {
		if u.Node == nil && u.Kind != "title" {
			u.Node = d.NodeAt(u.Start)
		}
	}
	sort.SliceStable(d.Units, func(i, j int) bool { return d.Units[i].Start < d.Units[j].Start })
	for _, u := range d.Units {
		if u.Kind == "paragraph" && u.Node != nil {
			u.Node.Units = append(u.Node.Units, u)
		}
	}
	for _, f := range d.Floats {
		f.Node = d.NodeAt(f.Env.Begin)
		f.Node.Floats = append(f.Node.Floats, f)
	}
}

// ---------------------------------------------------------------- 便利関数

func (d *Doc) Paragraphs(regions ...string) []*Unit {
	if len(regions) == 0 {
		regions = []string{"main", "abstract", "appendix"}
	}
	rs := setOf(regions...)
	var out []*Unit
	for _, u := range d.Units {
		if u.Kind == "paragraph" && rs[u.Region] {
			out = append(out, u)
		}
	}
	return out
}

var defaultKinds = []string{"paragraph", "caption", "item", "footnote", "heading", "title"}
var defaultRegions = []string{"main", "abstract", "appendix", "title"}

func (d *Doc) TextUnits(kinds, regions []string) []*Unit {
	if kinds == nil {
		kinds = defaultKinds
	}
	if regions == nil {
		regions = defaultRegions
	}
	ks, rs := setOf(kinds...), setOf(regions...)
	var out []*Unit
	for _, u := range d.Units {
		if ks[u.Kind] && rs[u.Region] {
			out = append(out, u)
		}
	}
	return out
}

func (d *Doc) IsExempt(u *Unit) bool {
	for h := u.Node; h != nil && h.Level >= 0; h = h.Parent {
		for _, x := range d.Cfg.General.ExemptHeadings {
			if strings.Contains(h.Title, x) {
				return true
			}
		}
	}
	return false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

// LoadDocString は文字列から読み込む（テスト用）。一時ファイルに書いてから読む。
func LoadDocString(src string, cfg *Config) (*Doc, error) {
	dir, err := os.MkdirTemp("", "thesislint")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	p := filepath.Join(dir, "main.tex")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		return nil, err
	}
	return LoadDoc(p, cfg)
}
