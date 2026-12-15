package lint

import (
	"regexp"
	"strings"
)

// 文のつながり・文末・文体のルール。

var connRe = regexp.MustCompile(`^\s*(また|さらに|加えて|しかし|しかしながら|そして|一方で|一方|特に|なお|そのため|このため|つまり|したがって|すなわち|ただし|まず|次に|最後に|以上より|以上から|これにより|ここで|例えば|たとえば|具体的には|そこで|だが|ところが|もしくは|あるいは|または|同様に|結果として|その結果)(?:[，,、 ]|$)`)

func sentenceConn(s string) string {
	m := connRe.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	return m[1]
}

// 文末の形（である／した／する など）を取り出す。
var endingRe = regexp.MustCompile(`(である|であった|ではない|でない|と考えられる|と考える|が示唆された|が示された|を示す|を示した|ている|ていた|ていない|られる|られた|させた|させる|した|する|しない|できる|できた|ない|た|る|い|だ|う)[)）」』]*[．。.]?\s*$`)

func ending(s string) string {
	m := endingRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return ""
	}
	return m[1]
}

func init() {
	register(&Rule{ID: "style.connective-repeat", Severity: Warning, Kind: kMech, Source: srcBun,
		Desc: "続く文の文頭で同じ接続詞（また・さらに・しかし など）を繰り返さない",
		Check: func(c *Ctx) {
			for _, h := range append([]*Heading{c.D.RootNode}, c.D.Headings...) {
				prev := ""
				for _, u := range h.Units {
					for k := range u.Sentences() {
						cn := sentenceConn(u.Sent(k))
						if cn != "" && cn == prev {
							c.AddU(u, u.Sentences()[k][0], "文頭の「"+cn+"」が続いている", "別の言い方にするか，つなぎ方を見直す")
						}
						prev = cn
					}
				}
			}
		}})

	register(&Rule{ID: "style.connective-overuse", Severity: Info, Kind: kMech, Source: srcBun,
		Desc: "また・さらに・しかし を章の中で使いすぎない",
		Check: func(c *Ctx) {
			max := c.Int("max_per_chapter", 6)
			for _, top := range c.D.topNodes() {
				count := map[string][]struct {
					u *Unit
					i int
				}{}
				for _, u := range top.AllParagraphs() {
					for k, s := range u.Sentences() {
						cn := sentenceConn(u.Sent(k))
						if cn == "また" || cn == "さらに" || cn == "しかし" || cn == "このため" || cn == "そのため" || cn == "つまり" {
							count[cn] = append(count[cn], struct {
								u *Unit
								i int
							}{u, s[0]})
						}
					}
				}
				for cn, xs := range count {
					if len(xs) > max {
						c.AddU(xs[max].u, xs[max].i, "「"+top.Title+"」で文頭の「"+cn+"」が"+itoa(len(xs))+"回ある", "")
					}
				}
			}
		}})

	register(&Rule{ID: "style.shikashi", Severity: Warning, Kind: kMech, Source: srcBun,
		Desc: "ひとつの段落で「しかし」を繰り返さない",
		Check: func(c *Ctx) {
			for _, u := range c.D.Paragraphs() {
				ms := u.P.FindAll(re(`しかし`))
				if len(ms) >= 2 {
					c.AddMatch(u, ms[1], "この段落に「しかし」が"+itoa(len(ms))+"回ある", "段落を分けるか言い換える")
				}
			}
		}})

	register(&Rule{ID: "style.soshite-ippou", Severity: Warning, Kind: kMech, Source: src13("6"),
		Desc: "文頭の「そして」「一方で」を多用しない",
		Check: func(c *Ctx) {
			max := c.Int("max_per_chapter", 2)
			for _, top := range c.D.topNodes() {
				var xs []struct {
					u *Unit
					i int
				}
				for _, u := range top.AllParagraphs() {
					for k, s := range u.Sentences() {
						cn := sentenceConn(u.Sent(k))
						if cn == "そして" || cn == "一方で" || cn == "一方" {
							xs = append(xs, struct {
								u *Unit
								i int
							}{u, s[0]})
						}
					}
				}
				if len(xs) > max {
					for _, x := range xs[max:] {
						c.AddU(x.u, x.i, "「"+top.Title+"」で文頭の「そして／一方で」が"+itoa(len(xs))+"回ある", "")
					}
				}
			}
		}})

	register(&Rule{ID: "style.connective-density", Severity: Info, Kind: kHeur, Source: srcBun,
		Desc: "段落の大半の文が接続詞で始まっていないか",
		Check: func(c *Ctx) {
			ratio := c.Float("ratio", 0.6)
			for _, u := range c.D.Paragraphs() {
				n := len(u.Sentences())
				if n < 3 {
					continue
				}
				k := 0
				for i := range u.Sentences() {
					if sentenceConn(u.Sent(i)) != "" {
						k++
					}
				}
				if float64(k)/float64(n) >= ratio {
					c.AddU(u, 0, itoa(n)+"文中"+itoa(k)+"文が接続詞で始まっている", "")
				}
			}
		}})

	register(&Rule{ID: "style.kotode", Severity: Warning, Kind: kMech, Source: srcBun,
		Desc: "ひとつの文で「ことで」を繰り返さない",
		Check: func(c *Ctx) {
			for _, u := range c.body() {
				for k, s := range u.Sentences() {
					if strings.Count(u.Sent(k), "ことで") >= 2 {
						c.AddU(u, s[0], "ひとつの文に「ことで」が"+itoa(strings.Count(u.Sent(k), "ことで"))+"回ある", "文を分ける")
					}
				}
			}
		}})

	register(&Rule{ID: "style.sentence-length", Severity: Warning, Kind: kMech, Source: src13("2,5"),
		Desc: "一文一義：長すぎる文を分ける",
		Check: func(c *Ctx) {
			max := c.Int("max_chars", 100)
			for _, u := range c.body() {
				for k, s := range u.Sentences() {
					sent := u.Sent(k)
					if hasHira(sent) && countNonSpace(sent) > max {
						c.AddU(u, s[0], "文が長い（"+itoa(countNonSpace(sent))+"字）", "一文一義で分ける")
					}
				}
			}
		}})

	register(&Rule{ID: "style.ga-conj", Severity: Info, Kind: kHeur, Source: srcGen,
		Desc: "逆接でない「〜が，」でつなげない（一文一義）",
		Check: func(c *Ctx) {
			for _, u := range c.body() {
				for k, s := range u.Sentences() {
					sent := u.Sent(k)
					n := len(re(`[るたいだ]が[，、,]`).FindAllString(sent, -1))
					if n >= 2 {
						c.AddU(u, s[0], "「〜が，」で何度もつないでいる", "文を分ける")
					}
				}
			}
		}})

	register(&Rule{ID: "style.desumasu", Severity: Error, Kind: kMech, Source: srcGen,
		Desc: "論文本文は「である」調で書き，です・ます調を混ぜない",
		Check: func(c *Ctx) {
			r := re(`(?:です|ます|でした|ました|ません|でしょう|ましょう)[)）」]*[．。.]?$`)
			for _, u := range c.body() {
				if u.Kind == "caption" {
					continue
				}
				for k, s := range u.Sentences() {
					sent := strings.TrimSpace(u.Sent(k))
					if r.MatchString(sent) {
						c.AddU(u, s[0], "です・ます調の文", "である調にする")
					}
				}
			}
		}})

	register(&Rule{ID: "style.same-ending", Severity: Info, Kind: kMech, Source: srcGen,
		Desc: "同じ文末（〜である。〜である。〜である。）を続けない",
		Check: func(c *Ctx) {
			run := c.Int("run", 3)
			for _, u := range c.D.Paragraphs() {
				prev, n := "", 0
				for k, s := range u.Sentences() {
					e := ending(u.Sent(k))
					if e != "" && e == prev && len([]rune(e)) >= 2 {
						n++
					} else {
						n = 1
					}
					prev = e
					if n == run {
						c.AddU(u, s[0], "文末「〜"+e+"」が"+itoa(run)+"文続いている", "")
					}
				}
			}
		}})

	register(&Rule{ID: "style.taigen-dome", Severity: Info, Kind: kHeur, Source: srcGen,
		Desc: "本文の段落で体言止めを使わない",
		Check: func(c *Ctx) {
			for _, u := range c.D.Paragraphs("main", "appendix", "abstract") {
				for k, s := range u.Sentences() {
					sent := strings.TrimSpace(u.Sent(k))
					rs := []rune(strings.TrimRight(sent, "．。.)）」』 "))
					if len(rs) < 8 || !strings.ContainsAny(sent, "．。") {
						continue
					}
					last := rs[len(rs)-1]
					if isKanji(last) || isKata(last) {
						// 「〜について検討。」「〜を提案。」など
						c.AddU(u, s[0], "体言止めの文", "「〜する／である」で言い切る")
					}
				}
			}
		}})

	register(&Rule{ID: "style.toiu", Severity: Info, Kind: kMech, Source: srcGen,
		Desc: "「という」を多用しない",
		Check: func(c *Ctx) {
			max := c.Int("max_per_paragraph", 2)
			for _, u := range c.D.Paragraphs() {
				ms := u.P.FindAll(re(`という|といった`))
				if len(ms) > max {
					c.AddMatch(u, ms[max], "この段落に「という」が"+itoa(len(ms))+"回ある", "削れるものを削る")
				}
			}
		}})

	register(&Rule{ID: "style.niokeru", Severity: Info, Kind: kMech, Source: srcGen,
		Desc: "「における」「において」「に関する」「に対して」を多用しない",
		Check: func(c *Ctx) {
			max := c.Int("max_per_paragraph", 2)
			for _, u := range c.D.Paragraphs() {
				ms := u.P.FindAll(re(`における|において|に関する|に関して|に対する|に対して`))
				if len(ms) > max {
					c.AddMatch(u, ms[max], "この段落に「における／において／に関する」などが"+itoa(len(ms))+"回ある", "「の」「で」で足りないか確認")
				}
			}
		}})

	register(&Rule{ID: "style.no-chain", Severity: Info, Kind: kMech, Source: srcGen,
		Desc: "「の」を3回以上続けない（AのBのCのD）",
		Check: func(c *Ctx) {
			r := re(`[^，、,．。\s]{1,12}の[^，、,．。\s]{1,12}の[^，、,．。\s]{1,12}の[^，、,．。\s]{1,12}の`)
			c.eachMatch(c.body(), r, func(u *Unit, m Match) {
				c.AddMatch(u, m, "「の」が4回以上続いている", "")
			})
		}})

	register(&Rule{ID: "style.double-negative", Severity: Info, Kind: kMech, Source: srcGen,
		Desc: "二重否定（〜ないわけではない など）を避ける",
		Check: func(c *Ctx) {
			c.eachMatch(c.body(), re(`ない(?:わけ|訳)では(?:ない|なく)|なくはない|ないことはない|ざるを得ない|ないとは(?:言|い)えない`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "二重否定「"+m.Str(0)+"」", "肯定で言い切る")
			})
		}})

	register(&Rule{ID: "style.tense-abstract", Severity: Info, Kind: kHeur, Source: src13("2"),
		Desc: "アブストラクトの時制：目的は現在形，やったことと結果は過去形で統一する",
		Check: func(c *Ctx) {
			for _, u := range c.D.Paragraphs("abstract") {
				for k, s := range u.Sentences() {
					sent := u.Sent(k)
					if strings.Contains(sent, "目的") && re(`(とした|であった)[．。]?\s*$`).MatchString(sent) {
						c.AddU(u, s[0], "目的の文が過去形", "〜を目的とする／目的である")
					}
				}
			}
		}})
}

func (d *Doc) topNodes() []*Heading {
	var out []*Heading
	for _, h := range d.Headings {
		if h.Level == d.TopLevel {
			out = append(out, h)
		}
	}
	return out
}
