package lint

import (
	"regexp"
	"sort"
	"strings"
)

type Severity int

const (
	Info Severity = iota
	Warning
	Error
)

func (s Severity) String() string {
	switch s {
	case Error:
		return "error"
	case Warning:
		return "warning"
	}
	return "info"
}

func (s Severity) Label() string {
	switch s {
	case Error:
		return "エラー"
	case Warning:
		return "警告"
	}
	return "参考"
}

func ParseSeverity(s string) (Severity, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "error", "e":
		return Error, true
	case "warning", "warn", "w":
		return Warning, true
	case "info", "i", "hint":
		return Info, true
	}
	return Info, false
}

// Rule はひとつのチェック。Kind は「機械」（確実に判定できる）か「推定」（目安）。
type Rule struct {
	ID       string
	Severity Severity
	Kind     string
	Source   string
	Desc     string
	Check    func(*Ctx)
}

type Finding struct {
	Rule     string   `json:"rule"`
	Severity Severity `json:"-"`
	Sev      string   `json:"severity"`
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Col      int      `json:"column"`
	Message  string   `json:"message"`
	Context  string   `json:"context,omitempty"`
	Fix      string   `json:"suggestion,omitempty"`
	Kind     string   `json:"kind"`
	Source   string   `json:"source"`
}

type Ctx struct {
	D        *Doc
	Cfg      *Config
	rule     *Rule
	sev      Severity
	findings *[]Finding
}

// Sev は設定で上書きされた重さを返す（ルールの中で重さを変えるときの基準）。
func (c *Ctx) Sev() Severity { return c.sev }

func (c *Ctx) Int(key string, def int) int           { return c.Cfg.Int(c.rule.ID, key, def) }
func (c *Ctx) Float(key string, def float64) float64 { return c.Cfg.Float(c.rule.ID, key, def) }
func (c *Ctx) Strings(key string, def []string) []string {
	return c.Cfg.Strings(c.rule.ID, key, def)
}
func (c *Ctx) Lists(key string) [][]string { return c.Cfg.Lists(c.rule.ID, key) }

// Add は文書全体のオフセットで指摘を足す。sev が負なら既定の重さ。
func (c *Ctx) Add(off int, msg, context, fix string, sev ...Severity) {
	s := c.sev
	if len(sev) > 0 {
		s = c.adjust(sev[0])
	}
	file, line, col := c.D.Loc(off)
	if c.D.IsSuppressed(c.rule.ID, file, line) {
		return
	}
	*c.findings = append(*c.findings, Finding{Rule: c.rule.ID, Severity: s, Sev: s.String(),
		File: file, Line: line, Col: col, Message: msg, Context: context, Fix: fix,
		Kind: c.rule.Kind, Source: c.rule.Source})
}

// adjust: ルール内で重さを下げる指定は，設定で重さが変えられていたら設定を優先する。
func (c *Ctx) adjust(s Severity) Severity {
	if _, ok := c.Cfg.param(c.rule.ID, "severity"); ok {
		return c.sev
	}
	return s
}

// AddU は Unit 内の平文位置 idx（rune）で指摘を足し，文脈として該当文を付ける。
func (c *Ctx) AddU(u *Unit, idx int, msg, fix string, sev ...Severity) {
	sent, _ := u.SentenceAt(idx)
	c.Add(u.Offset(idx), msg, clip(sent, 80), fix, sev...)
}

// AddMatch は正規表現の一致に指摘を付ける。
func (c *Ctx) AddMatch(u *Unit, m Match, msg, fix string, sev ...Severity) {
	c.AddU(u, m.Start(), msg, fix, sev...)
}

func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

var registry []*Rule

func register(r *Rule) { registry = append(registry, r) }

func AllRules() []*Rule {
	out := append([]*Rule{}, registry...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

type RunOptions struct {
	Only, Disable []string
}

func matchAny(id string, pats []string) bool {
	for _, p := range pats {
		if ruleMatches(id, strings.TrimSpace(p)) {
			return true
		}
	}
	return false
}

func Run(d *Doc, cfg *Config, opt RunOptions) []Finding {
	var fs []Finding
	for _, r := range registry {
		if !cfg.Enabled(r.ID, true) {
			continue
		}
		if len(opt.Only) > 0 && !matchAny(r.ID, opt.Only) {
			continue
		}
		if matchAny(r.ID, opt.Disable) {
			continue
		}
		ctx := &Ctx{D: d, Cfg: cfg, rule: r, sev: cfg.Severity(r.ID, r.Severity), findings: &fs}
		func() {
			defer func() {
				if e := recover(); e != nil {
					file, line, col := d.MainPath, 1, 1
					fs = append(fs, Finding{Rule: "internal.panic", Severity: Info, Sev: "info",
						File: file, Line: line, Col: col, Kind: "機械", Source: "thesis-lint",
						Message: "ルール " + r.ID + " の実行中に内部エラー: " + toString(e)})
				}
			}()
			r.Check(ctx)
		}()
	}
	// 重複を除いて並べる
	seen := map[string]bool{}
	var out []Finding
	for _, f := range fs {
		k := f.Rule + "\x00" + f.File + "\x00" + itoa(f.Line) + "\x00" + itoa(f.Col) + "\x00" + f.Message
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, f)
	}
	fileOrder := map[string]int{}
	for i, f := range d.Files {
		fileOrder[f] = i
	}
	for i, f := range d.BibFiles {
		fileOrder[f] = 1000 + i
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.File != b.File {
			oa, ok1 := fileOrder[a.File]
			ob, ok2 := fileOrder[b.File]
			if ok1 && ok2 {
				return oa < ob
			}
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Col != b.Col {
			return a.Col < b.Col
		}
		return a.Rule < b.Rule
	})
	return out
}

func toString(e any) string {
	switch v := e.(type) {
	case error:
		return v.Error()
	case string:
		return v
	}
	return "panic"
}

// ---- ルールを書くための小道具

func re(s string) *regexp.Regexp { return regexp.MustCompile(s) }

// eachMatch は対象の Unit すべてで正規表現を探す。
func (c *Ctx) eachMatch(units []*Unit, r *regexp.Regexp, fn func(u *Unit, m Match)) {
	for _, u := range units {
		for _, m := range u.P.FindAll(r) {
			fn(u, m)
		}
	}
}

// rawAt は平文位置 idx に対応するソースの文字（なければ 0）。
func (c *Ctx) rawAt(u *Unit, idx int) rune {
	off := u.Offset(idx)
	if off >= 0 && off < len(c.D.T.R) {
		return c.D.T.R[off]
	}
	return 0
}

func (c *Ctx) text() []*Unit {
	return c.D.TextUnits(nil, nil)
}

func (c *Ctx) textAndBib() []*Unit {
	return c.D.TextUnits(nil, append(append([]string{}, defaultRegions...), "bib"))
}

func (c *Ctx) body() []*Unit {
	var out []*Unit
	for _, u := range c.D.TextUnits([]string{"paragraph", "item", "footnote", "caption"}, nil) {
		if !c.D.IsExempt(u) {
			out = append(out, u)
		}
	}
	return out
}

// AddAt はファイル・行を直接指定して指摘を足す（.bib など本文以外）。
func (c *Ctx) AddAt(file string, line int, msg, context, fix string, sev ...Severity) {
	s := c.sev
	if len(sev) > 0 {
		s = c.adjust(sev[0])
	}
	*c.findings = append(*c.findings, Finding{Rule: c.rule.ID, Severity: s, Sev: s.String(),
		File: file, Line: line, Col: 1, Message: msg, Context: context, Fix: fix,
		Kind: c.rule.Kind, Source: c.rule.Source})
}
