package lint

import (
	"strconv"
	"strings"
)

// 段落・章立て・見出し・内容の構成ルール。

func (c *Ctx) paraUnits() []*Unit {
	var out []*Unit
	for _, u := range c.D.Paragraphs("main", "appendix", "abstract") {
		if !c.D.IsExempt(u) {
			out = append(out, u)
		}
	}
	return out
}

func (d *Doc) nonExemptHeadings() []*Heading {
	var out []*Heading
	for _, h := range d.Headings {
		ex := false
		for x := h; x != nil && x.Level >= 0; x = x.Parent {
			for _, e := range d.Cfg.General.ExemptHeadings {
				if strings.Contains(x.Title, e) {
					ex = true
				}
			}
		}
		if !ex && (d.AppendixStart < 0 || h.Start < d.AppendixStart) && (d.BibStart < 0 || h.Start < d.BibStart) {
			out = append(out, h)
		}
	}
	return out
}

func (d *Doc) findChapter(words ...string) *Heading {
	for _, h := range d.topNodes() {
		for _, w := range words {
			if strings.Contains(h.Title, w) {
				return h
			}
		}
	}
	return nil
}

func (c *Ctx) addH(h *Heading, msg, fix string, sev ...Severity) {
	c.Add(h.Start, msg, h.Title, fix, sev...)
}

func init() {
	register(&Rule{ID: "paragraph.one-sentence", Severity: Error, Kind: kMech, Source: src13("5"),
		Desc: "1文だけの段落を作らない（3〜4文以上で主張・根拠・まとめ）",
		Check: func(c *Ctx) {
			for _, u := range c.paraUnits() {
				if len(u.Sentences()) == 1 {
					sev := c.Sev()
					msg := "1文だけの段落"
					if u.HasList {
						sev = Info
						msg = "1文だけの段落（箇条書きの導入なら許容）"
					}
					c.AddU(u, 0, msg, "前後の段落とまとめるか，根拠とまとめの文を足す", sev)
				}
			}
		}})

	register(&Rule{ID: "paragraph.few-sentences", Severity: Warning, Kind: kMech, Source: src13("5"),
		Desc: "段落は3〜4文以上にする",
		Check: func(c *Ctx) {
			for _, u := range c.paraUnits() {
				if len(u.Sentences()) == 2 && !u.HasList {
					c.AddU(u, 0, "2文だけの段落", "主張→根拠→まとめ の形にする")
				}
			}
		}})

	register(&Rule{ID: "paragraph.length", Severity: Info, Kind: kHeur, Source: srcPara,
		Desc: "段落の長さが極端に短い・長いものがないか",
		Check: func(c *Ctx) {
			lo, hi := c.Int("min_chars", 150), c.Int("max_chars", 600)
			for _, u := range c.paraUnits() {
				n := countNonSpace(u.Plain())
				if len(u.Sentences()) >= 3 && n < lo {
					c.AddU(u, 0, "段落が短い（"+itoa(n)+"字）", "")
				} else if n > hi {
					c.AddU(u, 0, "段落が長い（"+itoa(n)+"字）．主張がひとつか確認", "")
				}
			}
		}})

	register(&Rule{ID: "paragraph.balance", Severity: Info, Kind: kHeur, Source: srcPara,
		Desc: "同じ節の中で段落の長さが大きくばらついていないか",
		Check: func(c *Ctx) {
			ratio := c.Float("ratio", 4)
			for _, h := range c.D.nonExemptHeadings() {
				if len(h.Units) < 3 {
					continue
				}
				mn, mx := 1<<30, 0
				var mu *Unit
				for _, u := range h.Units {
					n := countNonSpace(u.Plain())
					if n < mn {
						mn, mu = n, u
					}
					if n > mx {
						mx = n
					}
				}
				if mn > 0 && float64(mx)/float64(mn) >= ratio {
					c.AddU(mu, 0, "「"+h.Title+"」の段落の長さの差が大きい（"+itoa(mn)+"字〜"+itoa(mx)+"字）", "")
				}
			}
		}})

	register(&Rule{ID: "paragraph.topic-sentence", Severity: Info, Kind: kHeur, Source: src13("6"),
		Desc: "段落の1文目は主張（トピックセンテンス）にする：付け足しの接続詞だけで始めない",
		Check: func(c *Ctx) {
			for _, u := range c.D.Paragraphs("main") {
				if c.D.IsExempt(u) || len(u.Sentences()) < 3 {
					continue
				}
				if re(`^\s*(また|さらに|そして|加えて)[，、,]`).MatchString(u.Sent(0)) {
					c.AddU(u, 0, "段落が付け足しの接続詞で始まっている", "段落の主張を1文目に置く")
				}
			}
		}})

	register(&Rule{ID: "paragraph.figure-opening", Severity: Warning, Kind: kHeur, Source: srcPara,
		Desc: "段落を図表の紹介（「結果を表1に示す」など）で始めない",
		Check: func(c *Ctx) {
			lead := re(`^\s*(図|表)\s*[0-9A-Z][0-9.\-]*\s*(に|は|が|を|で)`)
			// 「〜を表1に示す．」のように，紹介だけで終わる文
			only := re(`を[，、,]?\s*(図|表)\s*[0-9A-Z][0-9.\-]*\s*(に|で)[^，、,]{0,12}(示す|示した|まとめる|まとめた|掲げる|掲載する)[．。.]?\s*$`)
			for _, u := range c.D.Paragraphs("main") {
				if c.D.IsExempt(u) || len(u.Sentences()) < 2 {
					continue
				}
				if s := u.Sent(0); lead.MatchString(s) || only.MatchString(s) {
					c.AddU(u, 0, "段落が図表の紹介で始まっている", "図表から何がいえるかを1文目に書き，図表の紹介は2文目以降に回す")
				}
			}
		}})

	register(&Rule{ID: "paragraph.split-enumeration", Severity: Warning, Kind: kHeur, Source: srcPara,
		Desc: "列挙（第1に・第2に…）を，まとめる項目と分ける項目が混ざった形で段落をまたがせない",
		Check: func(c *Ctx) {
			for _, h := range c.D.nonExemptHeadings() {
				var prev []ordinal
				for _, u := range h.Units {
					if u.Kind != "paragraph" {
						continue
					}
					cur := ordinals(u)
					// 前の段落に項目が2つ以上あり，その続きの番号がこの段落にある。
					// または，前の段落の1つの項目に続けて，この段落に2つ以上の項目がある。
					if len(prev) > 0 && len(cur) > 0 && len(prev)+len(cur) >= 3 &&
						cur[0].form == prev[len(prev)-1].form && cur[0].n == prev[len(prev)-1].n+1 &&
						// 同じ数ずつに分け，段落の頭にまとめの文を置いたものは，意図した組分けとみなす。
						(len(prev) != len(cur) || cur[0].idx == u.Sentences()[0][0]) {
						c.AddU(u, cur[0].idx, "列挙の途中で段落が変わっている（前の段落に"+itoa(len(prev))+"項目，この段落に"+itoa(len(cur))+"項目）",
							"1項目を1段落にするか，全項目を1段落にまとめる")
					}
					prev = cur
				}
			}
		}})

	register(&Rule{ID: "paragraph.short-topic", Severity: Warning, Kind: kHeur, Source: srcPara,
		Desc: "段落の1文目が短すぎて主張になっていないものがないか",
		Check: func(c *Ctx) {
			lo := c.Int("min_chars", 14)
			for _, u := range c.D.Paragraphs("main") {
				if c.D.IsExempt(u) || len(u.Sentences()) < 3 {
					continue
				}
				s := strings.TrimRight(strings.TrimSpace(u.Sent(0)), "．。.")
				if n := countNonSpace(s); n < lo {
					c.AddU(u, 0, "段落の1文目が短い（"+itoa(n)+"字）", "この段落でいいたいことを1文目で言い切る")
				}
			}
		}})

	register(&Rule{ID: "structure.single-child", Severity: Error, Kind: kMech, Source: src13("4"),
		Desc: "子見出しがひとつだけの見出しを作らない",
		Check: func(c *Ctx) {
			for _, h := range append([]*Heading{c.D.RootNode}, c.D.nonExemptHeadings()...) {
				var kids []*Heading
				for _, k := range h.Children {
					if !k.Starred {
						kids = append(kids, k)
					}
				}
				if len(kids) == 1 {
					c.addH(kids[0], "「"+h.Title+"」の子見出しがこれひとつだけ", "親にまとめるか，もうひとつ節を立てる")
				}
			}
		}})

	register(&Rule{ID: "structure.leaf-one-paragraph", Severity: Warning, Kind: kMech, Source: src13("5"),
		Desc: "節（subsection 以下）は複数の段落で書く",
		Check: func(c *Ctx) {
			for _, h := range c.D.nonExemptHeadings() {
				if len(h.Children) > 0 || h.Level <= c.D.TopLevel || len(h.Floats) > 0 && len(h.Units) == 0 {
					continue
				}
				if len(h.Units) == 1 {
					sev := c.Sev()
					if h.Level == c.D.TopLevel+1 {
						sev = Info
					}
					c.addH(h, "「"+h.Title+"」の本文が1段落だけ", "複数の段落にするか，親の節にまとめる", sev)
				}
			}
		}})

	register(&Rule{ID: "structure.empty-heading", Severity: Warning, Kind: kMech, Source: src13("4"),
		Desc: "見出しの直後にすぐ子見出しを置かず，導入の段落を書く",
		Check: func(c *Ctx) {
			for _, h := range c.D.nonExemptHeadings() {
				if len(h.Children) > 0 && len(h.Units) == 0 && h.Level >= c.D.TopLevel {
					c.addH(h, "「"+h.Title+"」の直下に導入の文がない", "この章（節）で何を述べるかを1段落書く", Info)
				}
			}
		}})

	register(&Rule{ID: "heading.paren", Severity: Error, Kind: kMech, Source: src13("1,7"),
		Desc: "表題・見出しに括弧を使わない",
		Check: func(c *Ctx) {
			for _, u := range c.D.TextUnits([]string{"heading", "title"}, []string{"main", "appendix", "abstract", "title", "bib"}) {
				if i := strings.IndexAny(u.Plain(), "()（）[]「」【】"); i >= 0 {
					c.AddU(u, len([]rune(u.Plain()[:i])), "見出し・表題に括弧がある「"+u.Plain()+"」", "括弧を外して言い換える")
				}
			}
		}})

	register(&Rule{ID: "heading.banned-word", Severity: Warning, Kind: kMech, Source: src13("7"),
		Desc: "見出しに自明な語（研究動向・従来・の提案・の選定・内容 など）を入れない",
		Check: func(c *Ctx) {
			words := c.Strings("words", []string{"研究動向", "従来", "の提案", "の選定", "内容", "について", "に関して", "その他"})
			for _, h := range c.D.nonExemptHeadings() {
				for _, w := range words {
					if strings.Contains(h.Title, w) {
						fix := "役割がわかる語にする"
						if w == "内容" {
							fix = "手順・機器構成・条件 など役割を表す語にする"
						}
						c.addH(h, "見出し「"+h.Title+"」に「"+w+"」", fix)
					}
				}
			}
		}})

	register(&Rule{ID: "heading.chapter-gaiyou", Severity: Error, Kind: kMech, Source: src13("4"),
		Desc: "章の見出しに「概要」を使わない",
		Check: func(c *Ctx) {
			for _, h := range c.D.topNodes() {
				if strings.Contains(h.Title, "概要") {
					c.addH(h, "章の見出しに「概要」", "章の役割を表す見出しにする")
				}
			}
		}})

	register(&Rule{ID: "heading.gaiyou-detail", Severity: Warning, Kind: kHeur, Source: src13("4"),
		Desc: "「概要」の節には，対応する詳細の節がある",
		Check: func(c *Ctx) {
			for _, h := range c.D.nonExemptHeadings() {
				if !strings.Contains(h.Title, "概要") || h.Level == c.D.TopLevel || h.Parent == nil {
					continue
				}
				if len(h.Parent.Children) < 2 {
					c.addH(h, "「概要」の節があるが，詳細を書く兄弟の節がない", "")
				}
			}
		}})

	register(&Rule{ID: "heading.repeat-word", Severity: Warning, Kind: kHeur, Source: src13("7"),
		Desc: "親と子の見出しで同じ語を繰り返さない",
		Check: func(c *Ctx) {
			for _, h := range c.D.nonExemptHeadings() {
				p := h.Parent
				if p == nil || p.Level < 0 {
					continue
				}
				for w := range headingWords(p.Title) {
					if strings.Contains(h.Title, w) {
						c.addH(h, "見出し「"+h.Title+"」が親「"+p.Title+"」と同じ語「"+w+"」を含む", "親で言ったことは子で繰り返さない")
						break
					}
				}
			}
		}})

	register(&Rule{ID: "heading.parallel", Severity: Info, Kind: kHeur, Source: src13("7"),
		Desc: "同じ階層の見出しは形をそろえる（「〜の設計」「〜の実装」と体言で並べる など）",
		Check: func(c *Ctx) {
			for _, h := range append([]*Heading{c.D.RootNode}, c.D.nonExemptHeadings()...) {
				if len(h.Children) < 3 {
					continue
				}
				verb, noun := 0, 0
				var odd []*Heading
				for _, k := range h.Children {
					if re(`(する|した|される|させる|できる|ている|ない|には|とは|か)$`).MatchString(k.Title) {
						verb++
						odd = append(odd, k)
					} else {
						noun++
					}
				}
				if verb > 0 && noun > verb {
					for _, k := range odd {
						c.addH(k, "同じ階層の見出しの形がそろっていない（他は体言止め）", "")
					}
				}
			}
		}})

	register(&Rule{ID: "heading.abbrev", Severity: Warning, Kind: kMech, Source: srcYou + "," + src13("1"),
		Desc: "表題と章見出しに略語を使わない",
		Check: func(c *Ctx) {
			acr := re(`(?:^|[^A-Za-z])([A-Z][A-Z0-9]{1,}[a-z]?s?)(?:[^A-Za-z]|$)`)
			units := append([]*Unit{}, c.D.TitleUnits...)
			for _, u := range c.D.TextUnits([]string{"heading"}, nil) {
				if u.Node != nil && u.Node.Level == c.D.TopLevel {
					units = append(units, u)
				}
			}
			for _, u := range units {
				for _, m := range u.P.FindAll(acr) {
					c.AddU(u, m.G[2], "表題・章見出しに略語「"+m.Str(1)+"」", "正式名称で書く")
				}
			}
		}})

	register(&Rule{ID: "title.linebreak", Severity: Info, Kind: kHeur, Source: src13("1"),
		Desc: "表題の改行は単語の切れ目で入れる",
		Check: func(c *Ctx) {
			t := c.D.T.R
			for _, u := range c.D.TitleUnits {
				for _, m := range c.D.T.Find(re(`\\\\|\\newline`), u.Start, u.End) {
					a, b := prevRune(t, m.Start()), nextRune(t, m.End())
					if (isKata(a) && isKata(b)) || (isKanji(a) && isKanji(b)) || (isHira(b) && isKanji(a)) {
						c.Add(m.Start(), "表題の改行が語の途中に見える", clip(u.Plain(), 80), "語の切れ目で改行する")
					}
				}
			}
		}})

	register(&Rule{ID: "title.cover-subadvisor", Severity: Info, Kind: kHeur, Source: src13("1"),
		Desc: "表紙に副指導教員が書かれている",
		Check: func(c *Ctx) {
			if !c.D.HasPreamble {
				return
			}
			for _, cmd := range c.D.Cfg.General.CoverCommands {
				if len(c.D.T.FindAll(re(`\\`+cmd+`\b`))) > 0 {
					return
				}
			}
			if len(c.D.T.FindAll(re(`副指導`))) > 0 {
				return
			}
			c.Add(0, "表紙に副指導教員の記述が見つからない（クラスのコマンド名が違う場合は設定の cover_commands に追加）", "", "")
		}})

	register(&Rule{ID: "heading.intro-conclusion", Severity: Warning, Kind: kMech, Source: srcYou,
		Desc: "はじめに↔おわりに，緒言↔結言，序論↔結論 を対にする",
		Check: func(c *Ctx) {
			pairs := [][2]string{{"はじめに", "おわりに"}, {"緒言", "結言"}, {"序論", "結論"}, {"まえがき", "あとがき"}, {"序章", "終章"}}
			tops := c.D.topNodes()
			if len(tops) < 2 {
				return
			}
			first, last := tops[0], tops[len(tops)-1]
			for _, h := range tops {
				if !c.D.IsExempt(&Unit{Node: h}) {
					last = h
				}
			}
			for _, p := range pairs {
				if strings.Contains(first.Title, p[0]) && !strings.Contains(last.Title, p[1]) {
					c.addH(last, "最初の章が「"+first.Title+"」なので最後の章は「"+p[1]+"」にする", p[1])
				}
				if strings.Contains(last.Title, p[1]) && !strings.Contains(first.Title, p[0]) {
					c.addH(first, "最後の章が「"+last.Title+"」なので最初の章は「"+p[0]+"」にする", p[0])
				}
			}
		}})

	register(&Rule{ID: "heading.vague", Severity: Info, Kind: kHeur, Source: srcYou,
		Desc: "「評価実験」「実験」「考察」だけの章見出しより，内容がわかる見出しにする",
		Check: func(c *Ctx) {
			vague := setOf("評価実験", "実験", "評価", "考察", "実装", "提案手法", "提案システム", "システム", "結果", "議論", "検証", "予備実験")
			for _, h := range c.D.topNodes() {
				if vague[strings.TrimSpace(h.Title)] {
					c.addH(h, "章見出し「"+h.Title+"」だけでは何の章かわからない", "「〇〇による△△の評価」のように具体的にする")
				}
			}
		}})

	// ---- 内容

	register(&Rule{ID: "content.intro-first-paragraph", Severity: Warning, Kind: kHeur, Source: src13("3"),
		Desc: "はじめにの第1段落では問題や提案から入らず，社会背景・全体像から書く",
		Check: func(c *Ctx) {
			ch := c.D.findChapter("はじめに", "序論", "緒言", "序章", "Introduction")
			if ch == nil {
				return
			}
			ps := ch.AllParagraphs()
			if len(ps) == 0 {
				return
			}
			u := ps[0]
			if m := u.P.FindAll(re(`本研究|本論文|本稿|提案(?:する|手法|システム)|課題|問題(?:点|がある)`)); len(m) > 0 {
				sev := c.Sev()
				if len(ps) < 5 {
					sev = Info
				}
				c.AddMatch(u, m[0], "はじめにの第1段落に「"+m[0].Str(0)+"」がある", "社会背景→従来研究→問題点→提案 の順に書く", sev)
			}
		}})

	register(&Rule{ID: "content.intro-length", Severity: Warning, Kind: kHeur, Source: src13("3"),
		Desc: "はじめにが短すぎない（何が未解明で，なぜ重要かまで書く）",
		Check: func(c *Ctx) {
			ch := c.D.findChapter("はじめに", "序論", "緒言", "序章", "Introduction")
			if ch == nil {
				return
			}
			ps := ch.AllParagraphs()
			n := 0
			for _, u := range ps {
				n += countNonSpace(u.Plain())
			}
			if len(ps) < c.Int("min_paragraphs", 6) || n < c.Int("min_chars", 2500) {
				c.addH(ch, "はじめにが短い（"+itoa(len(ps))+"段落，"+itoa(n)+"字）", "背景・未解明の点・重要性・目的・貢献・構成まで書く")
			}
		}})

	register(&Rule{ID: "content.intro-motive", Severity: Warning, Kind: kHeur, Source: src13("3"),
		Desc: "「実装が容易」のような都合による動機を書かない",
		Check: func(c *Ctx) {
			ch := c.D.findChapter("はじめに", "序論", "緒言", "序章")
			units := c.D.Paragraphs("main", "abstract")
			if ch != nil {
				units = append(ch.AllParagraphs(), c.D.Paragraphs("abstract")...)
			}
			c.eachMatch(units, re(`(?:実装|開発|構築|導入|実現)が(?:容易|簡単|簡便)|手軽に(?:作|実装)|(?:安価|低コスト)に(?:作|実装)でき`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "都合による動機「"+m.Str(0)+"」", "何が未解明で，なぜ重要かで動機づける")
			})
			c.eachMatch(units, re(`(?:研究|検討|議論)(?:されて|が(?:され|行われ)て)?(?:いない|こなかった)|例がない|前例がない`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "「研究されていない」だけでは動機にならない", "なぜそれを明らかにすると重要かを書く", Info)
			})
		}})

	register(&Rule{ID: "content.purpose-system", Severity: Warning, Kind: kHeur, Source: src13("3"),
		Desc: "目的を「システムの構築」で終わらせない（何を明らかにするか）",
		Check: func(c *Ctx) {
			units := append(c.D.Paragraphs("abstract"), c.D.Paragraphs("main")...)
			for _, u := range units {
				for k, s := range u.Sentences() {
					sent := u.Sent(k)
					if strings.Contains(sent, "目的") && re(`(?:構築|開発|実装|作成|制作)(?:すること)?(?:である|とする|を目指す|を目的とする)`).MatchString(sent) && !strings.Contains(sent, "明らか") {
						c.AddU(u, s[0], "目的が「作ること」で終わっている", "作ったもので何を明らかにするかを目的にする")
					}
				}
			}
		}})

	register(&Rule{ID: "content.proposal-name", Severity: Warning, Kind: kHeur, Source: src13("3"),
		Desc: "提案の名前（手法名・システム名）は，はじめにで定義する",
		Check: func(c *Ctx) {
			ch := c.D.findChapter("はじめに", "序論", "緒言", "序章", "Introduction")
			if ch == nil {
				return
			}
			intro := ""
			for _, u := range ch.AllParagraphs() {
				intro += u.Plain()
			}
			// 「〇〇（以下，XXX）」「XXX と呼ぶ」「XXX を提案する」で導入された名前を探す
			names := map[string]*Unit{}
			nameRe := re(`([A-Z][A-Za-z0-9\-]{2,}|「[^」]{2,20}」)\s*(?:と呼ぶ|と名付け|と称する|を提案する|を提案し)`)
			for _, u := range c.D.Paragraphs("main") {
				for _, m := range u.P.FindAll(nameRe) {
					n := strings.Trim(m.Str(1), "「」")
					if _, ok := names[n]; !ok {
						names[n] = u
						if !strings.Contains(intro, n) {
							c.AddMatch(u, m, "提案の名前「"+n+"」がはじめにで出てこない", "はじめにで名前と概要を定義する")
						}
					}
				}
			}
		}})

	register(&Rule{ID: "content.related-mixed", Severity: Warning, Kind: kHeur, Source: src13("4"),
		Desc: "関連研究の章に提案や予備実験を混ぜない",
		Check: func(c *Ctx) {
			ch := c.D.findChapter("関連研究", "関連", "従来研究", "先行研究", "Related")
			if ch == nil {
				return
			}
			c.eachMatch(ch.AllParagraphs(), re(`提案手法|提案システム|本研究で提案する|予備実験|初期検討|予備検討|試作した`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "関連研究の章に「"+m.Str(0)+"」", "提案や予備実験は別の章に移す")
			})
		}})

	register(&Rule{ID: "content.related-link", Severity: Warning, Kind: kHeur, Source: src13("4"),
		Desc: "関連研究の各節は，冒頭で本研究との関係を述べる",
		Check: func(c *Ctx) {
			ch := c.D.findChapter("関連研究", "関連", "従来研究", "先行研究", "Related")
			if ch == nil {
				return
			}
			for _, h := range ch.Children {
				ps := h.AllParagraphs()
				if len(ps) == 0 {
					continue
				}
				if !re(`本研究|本論文|本稿|筆者ら`).MatchString(ps[0].Plain()) {
					c.addH(h, "「"+h.Title+"」の最初の段落で本研究との関係が述べられていない", "なぜこの研究群を紹介するのかを冒頭で書く")
				}
			}
		}})

	register(&Rule{ID: "content.related-cite", Severity: Warning, Kind: kMech, Source: src13("4"),
		Desc: "関連研究の段落には引用がある",
		Check: func(c *Ctx) {
			ch := c.D.findChapter("関連研究", "関連", "従来研究", "先行研究", "Related")
			if ch == nil {
				return
			}
			for _, u := range ch.AllParagraphs() {
				if !strings.Contains(u.Plain(), "[1]") && len(u.Sentences()) >= 2 {
					c.AddU(u, 0, "関連研究の段落に引用がない", "\\cite で出典を示す")
				}
			}
		}})

	register(&Rule{ID: "content.research-questions", Severity: Info, Kind: kHeur, Source: src13("4"),
		Desc: "関連研究の後に「本研究で明らかにしたいこと」を置く",
		Check: func(c *Ctx) {
			for _, h := range c.D.Headings {
				if re(`明らかにしたいこと|研究課題|リサーチクエスチョン|本研究の目的|研究目的|本研究の位置(?:づけ|付け)|仮説|本研究のアプローチ`).MatchString(h.Title) {
					return
				}
			}
			if len(c.D.Headings) == 0 {
				return
			}
			c.Add(c.D.Headings[0].Start, "「本研究で明らかにしたいこと」にあたる節が見つからない", "", "関連研究の後に置く")
		}})

	register(&Rule{ID: "content.system-figure", Severity: Warning, Kind: kHeur, Source: src13("4"),
		Desc: "システム・提案の章はブロック図（構成図）から始める",
		Check: func(c *Ctx) {
			for _, h := range c.D.topNodes() {
				if !re(`システム|提案|実装|設計|構成`).MatchString(h.Title) || strings.Contains(h.Title, "関連") {
					continue
				}
				hasFig := false
				for _, f := range h.AllFloats() {
					if f.Kind == "figure" {
						hasFig = true
					}
				}
				if !hasFig {
					c.addH(h, "「"+h.Title+"」に図がない", "冒頭にシステム全体のブロック図を置く")
				}
			}
		}})

	register(&Rule{ID: "content.experiment-settings", Severity: Info, Kind: kHeur, Source: src13("4"),
		Desc: "実験の設定（参加者・条件・手順）は実験の章に書く",
		Check: func(c *Ctx) {
			for _, h := range c.D.topNodes() {
				if re(`実験|評価`).MatchString(h.Title) {
					continue
				}
				if re(`システム|提案|実装|設計`).MatchString(h.Title) {
					c.eachMatch(h.AllParagraphs(), re(`(?:実験|被験者|参加者)(?:は|を)[0-9M]+名|実験参加者|被験者は|試行回数|実験手順`), func(u *Unit, m Match) {
						c.AddMatch(u, m, "「"+h.Title+"」に実験設定らしい記述「"+m.Str(0)+"」", "実験の章に移す")
					})
				}
			}
		}})

	register(&Rule{ID: "content.hypothesis-basis", Severity: Info, Kind: kHeur, Source: src13("4"),
		Desc: "仮説には根拠（先行研究や予備実験）を添える",
		Check: func(c *Ctx) {
			for _, u := range c.D.Paragraphs("main") {
				for k, s := range u.Sentences() {
					sent := u.Sent(k)
					if re(`仮説|H[0-9]`).MatchString(sent) && re(`と(?:予想|予測|仮定)|を立て|仮説[0-9H]*[：:は]`).MatchString(sent) {
						if !strings.Contains(u.Plain(), "[1]") && !re(`ため|から|より|に基づ|によると`).MatchString(u.Plain()) {
							c.AddU(u, s[0], "仮説の根拠がこの段落に見当たらない", "根拠となる研究や観察を書く")
						}
					}
				}
			}
		}})

	register(&Rule{ID: "content.result-summary", Severity: Info, Kind: kHeur, Source: src13("4"),
		Desc: "結果の節は「つまり何がいえるか」の段落で締める",
		Check: func(c *Ctx) {
			for _, h := range c.D.nonExemptHeadings() {
				if !strings.Contains(h.Title, "結果") || len(h.Children) > 0 {
					continue
				}
				ps := h.Units
				if len(ps) == 0 {
					continue
				}
				last := ps[len(ps)-1].Plain()
				if !re(`つまり|以上より|以上から|以上の結果|これらの結果|まとめると|このことから|示唆され|といえる|と言える|ことがわかった|ことが分かった|明らかになった`).MatchString(last) {
					c.addH(h, "「"+h.Title+"」の最後の段落に，結果から何がいえるかのまとめがない", "最後に「つまり何がいえるか」を1段落書く")
				}
			}
		}})

	register(&Rule{ID: "content.result-discussion-mixed", Severity: Info, Kind: kHeur, Source: src13("4"),
		Desc: "結果（事実）と考察（解釈）を分けて書く",
		Check: func(c *Ctx) {
			for _, h := range c.D.nonExemptHeadings() {
				if !strings.Contains(h.Title, "結果") || strings.Contains(h.Title, "考察") {
					continue
				}
				n := 0
				var first *Unit
				for _, u := range h.Units {
					if re(`と考えられる|ためだと|ためであろう|と推察|と推測`).MatchString(u.Plain()) {
						n++
						if first == nil {
							first = u
						}
					}
				}
				if n >= 3 {
					c.AddU(first, 0, "「"+h.Title+"」に解釈の文が多い", "解釈は考察の節に移す")
				}
			}
		}})

	register(&Rule{ID: "content.own-vs-others", Severity: Info, Kind: kHeur, Source: src13("4") + "," + srcBun,
		Desc: "自分たちの過去の研究は「筆者らは〜」と書き，他者の研究と区別する",
		Check: func(c *Ctx) {
			c.eachMatch(c.D.Paragraphs("main"), re(`(?:我々|われわれ|私たち|筆者)の(?:先行|過去|以前|これまで)の(?:研究|取り組み)`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "自分たちの過去の研究への言及", "「筆者らは文献[x]で〜」と出典付きで書く")
			})
		}})

	register(&Rule{ID: "content.abstract", Severity: Warning, Kind: kHeur, Source: src13("2") + "," + srcBun,
		Desc: "アブストラクト（内容梗概）に結果を含め，段落は少なくする",
		Check: func(c *Ctx) {
			for _, r := range c.D.AbstractRanges {
				var ps []*Unit
				for _, u := range c.D.Paragraphs("abstract") {
					if r.A <= u.Start && u.Start < r.B {
						ps = append(ps, u)
					}
				}
				if len(ps) == 0 {
					continue
				}
				all := ""
				for _, u := range ps {
					all += u.Plain()
				}
				if !re(`結果|明らかになった|示され|示唆され|ことがわかった|ことが分かった|確認された|向上|改善|有意|[0-9]+(?:\.[0-9]+)?\s*[%％]`).MatchString(all) && re(`[ぁ-ん]`).MatchString(all) {
					c.AddU(ps[0], 0, "アブストラクトに結果が書かれていない", "得られた結果を数値付きで書く")
				}
				if len(ps) > 3 {
					c.AddU(ps[3], 0, "アブストラクトの段落が"+itoa(len(ps))+"つある", "少ない段落にまとめる", Info)
				}
			}
		}})
}

func headingWords(s string) map[string]bool {
	out := map[string]bool{}
	rs := []rune(s)
	generic := map[string]bool{"研究": true, "手法": true, "評価": true, "実験": true, "結果": true, "提案": true}
	for i := 0; i < len(rs); {
		if !isKanji(rs[i]) {
			i++
			continue
		}
		j := i
		for j < len(rs) && isKanji(rs[j]) {
			j++
		}
		if w := string(rs[i:j]); j-i >= 2 && !generic[w] {
			out[w] = true
		}
		i = j
	}
	for _, rn := range kataRuns(rs) {
		if rn[1]-rn[0] >= 3 {
			out[string(rs[rn[0]:rn[1]])] = true
		}
	}
	for _, w := range re(`[A-Za-z]{3,}`).FindAllString(s, -1) {
		out[w] = true
	}
	return out
}

func prevRune(t []rune, i int) rune {
	for i--; i >= 0; i-- {
		if t[i] != ' ' && t[i] != '\n' && t[i] != '\t' {
			return t[i]
		}
	}
	return 0
}

func nextRune(t []rune, i int) rune {
	for ; i < len(t); i++ {
		if t[i] != ' ' && t[i] != '\n' && t[i] != '\t' {
			return t[i]
		}
	}
	return 0
}

// ordinal は文頭にある列挙の番号（「第2に」「2つ目は」など）。
type ordinal struct {
	n, idx int
	form   string
}

var ordinalRe = re(`^\s*(?:(第)\s*([0-9]+|[一二三四五六七八九])|([0-9]+|[一二三四五六七八九])(つ目|点目|番目))\s*(\S)`)

// ordinals は段落の中で，文頭に列挙の番号を持つ文を順に返す。
// 「第3章」「第2世代」のように番号が名前の一部になる語は数えない。
func ordinals(u *Unit) []ordinal {
	var out []ordinal
	for i, r := range u.Sentences() {
		m := ordinalRe.FindStringSubmatch(u.Sent(i))
		if m == nil || strings.ContainsAny(m[5], "章節項部図表式版巻号条期世次回") {
			continue
		}
		num, form := m[2], "第"
		if m[1] == "" {
			num, form = m[3], m[4]
		}
		n, err := strconv.Atoi(num)
		if err != nil {
			n = strings.Index("一二三四五六七八九", num)/len("一") + 1
		}
		out = append(out, ordinal{n: n, idx: r[0], form: form})
	}
	return out
}
