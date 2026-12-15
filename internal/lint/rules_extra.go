package lint

import (
	"regexp"
	"strconv"
	"strings"
)

// 追加ルール：表題・概要・はじめにの書き方，構成の粒度，段落の重複，用語の定義順，
// 主語と述語，図表（グラフの軸・配色・縮小），文献の版，重言・「〜を行う」など．

func bigrams(s string) map[string]bool {
	rs := []rune(re(`[\s，．、。,.「」（）()]`).ReplaceAllString(s, ""))
	out := map[string]bool{}
	for i := 0; i+1 < len(rs); i++ {
		out[string(rs[i:i+2])] = true
	}
	return out
}

func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	for k := range a {
		if b[k] {
			inter++
		}
	}
	return float64(inter) / float64(len(a)+len(b)-inter)
}

func surname(a string) string {
	a = strings.TrimSpace(a)
	if i := strings.Index(a, ","); i > 0 {
		return a[:i]
	}
	f := strings.Fields(a)
	if len(f) == 0 {
		return ""
	}
	for _, r := range a {
		if isJA(r) {
			return f[0]
		}
	}
	return f[len(f)-1]
}

func headingChars(h *Heading) int {
	n := 0
	for _, u := range h.AllParagraphs() {
		n += runeLen(u.Plain())
	}
	return n
}

func (d *Doc) introChapter() *Heading {
	return d.findChapter("はじめに", "序論", "緒言", "序章", "Introduction")
}

var stageRe = regexp.MustCompile(`第[0-9０-９一二三四五]+(?:段階|実験|フェーズ)|予備実験|本実験|実験[0-9０-９一二三四五]|Study\s*[0-9]`)

func init() {
	register(&Rule{ID: "title.length", Severity: Info, Kind: kHeur, Source: src13("1"),
		Desc: "表題はキーワードを過不足なく入れ，長すぎ・短すぎ（範囲が広すぎ）にしない",
		Check: func(c *Ctx) {
			maxc, minc := c.Int("max_chars", 45), c.Int("min_chars", 10)
			for _, u := range c.D.TitleUnits {
				n := runeLen(strings.TrimSpace(u.Plain()))
				if n == 0 || !re(`[ぁ-んァ-ヴ一-龥]`).MatchString(u.Plain()) {
					continue
				}
				if n > maxc {
					c.AddU(u, 0, "表題が"+itoa(n)+"字と長い", "キーワードを残して削る")
				} else if n < minc {
					c.AddU(u, 0, "表題が"+itoa(n)+"字と短い．範囲が広すぎないか", "対象・手法・目的のキーワードを入れる")
				}
			}
		}})

	register(&Rule{ID: "abstract.one-idea", Severity: Warning, Kind: kHeur, Source: src13("2"),
		Desc: "アブストラクトは一文一義で書き，長い文は分ける",
		Check: func(c *Ctx) {
			maxc, maxComma := c.Int("max_chars", 80), c.Int("max_commas", 3)
			for _, u := range c.D.Paragraphs("abstract") {
				for i, s := range u.Sentences() {
					txt := u.P.Sub(s[0], s[1])
					if !re(`[ぁ-ん]`).MatchString(txt) {
						continue
					}
					n, k := runeLen(txt), strings.Count(txt, "，")+strings.Count(txt, "、")
					if n > maxc || k > maxComma {
						c.AddU(u, s[0], "アブストラクトの"+itoa(i+1)+"文目が長い（"+itoa(n)+"字，読点"+itoa(k)+"個）", "一文に一つのことだけ書き，分ける")
					}
				}
			}
		}})

	register(&Rule{ID: "abstract.verb-list", Severity: Info, Kind: kHeur, Source: src13("2"),
		Desc: "「〜を研究し，実験し，明らかにする」と動作を並べるだけにしない",
		Check: func(c *Ctx) {
			verb := re(`(?:研究|実験|調査|検証|評価|分析|実装|開発|構築|提案|明らかに)(?:し|を行い|を行っ)[，、て]`)
			for _, u := range c.D.Paragraphs("abstract") {
				for _, s := range u.Sentences() {
					txt := u.P.Sub(s[0], s[1])
					if len(verb.FindAllString(txt, -1)) >= 3 {
						c.AddU(u, s[0], "動作を並べるだけの文になっている", "何が未解明で，何がわかったかを書く")
					}
				}
			}
		}})

	register(&Rule{ID: "content.intro-problem-run", Severity: Info, Kind: kHeur, Source: src13("3"),
		Desc: "はじめにで課題の段落を続けて並べず，俯瞰的な課題から具体的な課題へまとめる",
		Check: func(c *Ctx) {
			ch := c.D.introChapter()
			if ch == nil {
				return
			}
			run := 0
			for _, u := range ch.AllParagraphs() {
				if u.Kind != "paragraph" || len(u.Sentences()) == 0 {
					continue
				}
				if re(`課題|問題|欠点|限界`).MatchString(u.Sent(0)) {
					run++
					if run == 3 {
						c.AddU(u, 0, "課題を述べる段落が3つ続いている", "俯瞰的な課題を先に，具体的な課題を後にして一つにまとめる")
					}
				} else {
					run = 0
				}
			}
		}})

	register(&Rule{ID: "content.intro-contribution", Severity: Warning, Kind: kHeur, Source: src13("3"),
		Desc: "はじめにで研究課題・仮説・成果（貢献）を具体的に書く",
		Check: func(c *Ctx) {
			ch := c.D.introChapter()
			if ch == nil {
				return
			}
			all := ""
			for _, u := range ch.AllParagraphs() {
				all += u.Plain()
			}
			if runeLen(all) < 200 {
				return
			}
			if !re(`仮説|貢献|明らかに(?:する|した|なった)|示(?:す|した)|わかった|分かった|得られた|研究課題|リサーチクエスチョン`).MatchString(all) {
				c.addH(ch, "はじめにに研究課題・仮説・成果が見当たらない", "何を明らかにし，何がわかったかを書く")
			}
		}})

	register(&Rule{ID: "content.background-repeat", Severity: Warning, Kind: kHeur, Source: src13("4"),
		Desc: "後ろの章で研究背景を書き直さない",
		Check: func(c *Ctx) {
			intro := c.D.introChapter()
			for _, h := range c.D.nonExemptHeadings() {
				if intro != nil && c.D.TopNode(h) == intro {
					continue
				}
				if h.Parent == nil || h.Parent.Level < 0 {
					continue // 章そのもの
				}
				if re(`^(?:研究)?背景$|研究背景|^はじめに$`).MatchString(h.Title) {
					c.addH(h, "後ろの章に「"+h.Title+"」がある", "背景ははじめにで述べ，ここでは参照する")
				}
			}
		}})

	register(&Rule{ID: "structure.sibling-balance", Severity: Info, Kind: kHeur, Source: src13("4"),
		Desc: "同じ階層の節・項の分量（章立ての粒度）をそろえる",
		Check: func(c *Ctx) {
			ratio := c.Float("ratio", 6)
			ex := map[*Heading]bool{}
			for _, h := range c.D.Headings {
				ex[h] = true
			}
			ok := map[*Heading]bool{}
			for _, h := range c.D.nonExemptHeadings() {
				ok[h] = true
			}
			for _, p := range append([]*Heading{c.D.RootNode}, c.D.nonExemptHeadings()...) {
				if p == c.D.RootNode {
					continue // 章どうしは比べない
				}
				var kids []*Heading
				for _, k := range p.Children {
					if ok[k] {
						kids = append(kids, k)
					}
				}
				if len(kids) < 2 {
					continue
				}
				var mx, mn *Heading
				for _, k := range kids {
					if mx == nil || headingChars(k) > headingChars(mx) {
						mx = k
					}
					if mn == nil || headingChars(k) < headingChars(mn) {
						mn = k
					}
				}
				a, b := headingChars(mx), headingChars(mn)
				if b > 0 && a >= 300 && float64(a) > ratio*float64(b) {
					c.addH(mn, "「"+mn.Title+"」（"+itoa(b)+"字）と「"+mx.Title+"」（"+itoa(a)+"字）で分量の差が大きい", "粒度をそろえる（まとめる・分ける）")
				}
			}
		}})

	register(&Rule{ID: "structure.stage-parallel", Severity: Info, Kind: kHeur, Source: src13("4"),
		Desc: "段階ごとの章（第1段階・第2段階，実験1・実験2 など）は構成をそろえる",
		Check: func(c *Ctx) {
			var stages []*Heading
			for _, h := range c.D.nonExemptHeadings() {
				if stageRe.MatchString(h.Title) && len(h.Children) > 0 {
					stages = append(stages, h)
				}
			}
			if len(stages) < 2 {
				return
			}
			norm := func(t string) string {
				t = re(`[0-9０-９一二三四五]`).ReplaceAllString(t, "")
				return strings.TrimSpace(t)
			}
			base := stages[0]
			bset := map[string]bool{}
			for _, k := range base.Children {
				bset[norm(k.Title)] = true
			}
			for _, s := range stages[1:] {
				if s.Level != base.Level {
					continue
				}
				var missing []string
				sset := map[string]bool{}
				for _, k := range s.Children {
					sset[norm(k.Title)] = true
				}
				for t := range bset {
					if !sset[t] {
						missing = append(missing, t)
					}
				}
				if len(s.Children) != len(base.Children) || len(missing) > 0 {
					msg := "「" + s.Title + "」の構成が「" + base.Title + "」とそろっていない（節" + itoa(len(s.Children)) + "個 / " + itoa(len(base.Children)) + "個）"
					c.addH(s, msg, "同じ見出し・同じ順番にそろえる")
				}
			}
		}})

	register(&Rule{ID: "paragraph.duplicate", Severity: Info, Kind: kHeur, Source: src13("5"),
		Desc: "近い段落で重複する内容はまとめる",
		Check: func(c *Ctx) {
			th := c.Float("threshold", 0.45)
			ps := c.D.Paragraphs("main")
			for i := range ps {
				if runeLen(ps[i].Plain()) < 80 {
					continue
				}
				bi := bigrams(ps[i].Plain())
				for j := i + 1; j < len(ps) && j <= i+3; j++ {
					if runeLen(ps[j].Plain()) < 80 {
						continue
					}
					if s := jaccard(bi, bigrams(ps[j].Plain())); s >= th {
						_, l1, _ := c.D.Loc(ps[i].Start)
						c.AddU(ps[j], 0, "近くの段落（"+itoa(l1)+"行目）と内容が重なっている（類似度 "+strconv.FormatFloat(s, 'f', 2, 64)+"）", "まとめるか，切り口の違いをはっきりさせる")
						break
					}
				}
			}
		}})

	register(&Rule{ID: "notation.term-first-use", Severity: Warning, Kind: kHeur, Source: src13("6"),
		Desc: "新しい用語は使う前に導入する（定義より前に使わない）",
		Check: func(c *Ctx) {
			units := c.D.Paragraphs("main")
			def := re(`「([^」]{2,20})」(?:と呼ぶ|と呼び|と呼ぶこととする|と定義|と名付け|と称す|とする[．。])`)
			for i, u := range units {
				for _, m := range u.P.FindAll(def) {
					term := m.Str(1)
					if !re(`[ぁ-んァ-ヴ一-龥A-Za-z]`).MatchString(term) {
						continue
					}
					earlier := u.P.Sub(0, m.Start())
					found := strings.Contains(earlier, term)
					for _, v := range units[:i] {
						if found {
							break
						}
						found = strings.Contains(v.Plain(), term)
					}
					if found {
						c.AddMatch(u, m, "「"+term+"」が定義より前で使われている", "初出の場所で定義する")
					}
				}
			}
		}})

	register(&Rule{ID: "style.subject-predicate", Severity: Warning, Kind: kHeur, Source: srcBun,
		Desc: "主語と述語を対応させる（「目的は〜することである」など）",
		Check: func(c *Ctx) {
			subj := re(`^(?:本研究|本論文|本章|本節|本手法|提案手法|この研究)?の?(目的|目標|狙い|特徴|課題|問題点|貢献|活動内容|内容|利点|欠点)は[，、]`)
			okEnd := re(`(?:こと|点|もの|ため|にある|である|だ|です|ことが挙げられる|挙げられる|[0-9]つある|つある|以下の(?:通り|とおり)である)[．。]?$|\[[0-9,\s]+\][．。]?$`)
			for _, u := range c.text() {
				for _, s := range u.Sentences() {
					txt := strings.TrimSpace(u.P.Sub(s[0], s[1]))
					m := subj.FindStringSubmatch(txt)
					if m == nil {
						continue
					}
					if okEnd.MatchString(txt) {
						continue
					}
					c.AddU(u, s[0], "「"+m[1]+"は」に対して述語が対応していない", "「"+m[1]+"は，〜ことである」の形にする")
				}
			}
		}})

	register(&Rule{ID: "float.scale-small", Severity: Info, Kind: kHeur, Source: srcFig + "," + srcYou,
		Desc: "図を小さく縮めすぎない（図中の文字が本文の最小の文字より小さくならないように）",
		Check: func(c *Ctx) {
			minw, mins := c.Float("min_width", 0.35), c.Float("min_scale", 0.4)
			widthRe := re(`width\s*=\s*([0-9.]*)\s*\\(?:linewidth|textwidth|columnwidth|hsize)`)
			for _, f := range c.D.Floats {
				if hasSubfloats(c.D, f) || len(f.Graphics) > 1 {
					continue
				}
				for _, g := range f.Graphics {
					if m := widthRe.FindStringSubmatch(g.Opt); m != nil && m[1] != "" {
						if v, _ := strconv.ParseFloat(m[1], 64); v > 0 && v < minw {
							c.Add(g.Off, "図の幅が本文の幅の"+m[1]+"倍．図中の文字が小さすぎないか", c.floatCtx(f), "図中の文字が本文の最小の文字以上になる大きさにする")
						}
					}
					if m := re(`scale\s*=\s*([0-9.]+)`).FindStringSubmatch(g.Opt); m != nil {
						if v, _ := strconv.ParseFloat(m[1], 64); v > 0 && v < mins {
							c.Add(g.Off, "図を "+m[1]+" 倍に縮めている．図中の文字が小さすぎないか", c.floatCtx(f), "元の図の文字を大きくする")
						}
					}
				}
			}
		}})

	register(&Rule{ID: "float.axis-label", Severity: Warning, Kind: kMech, Source: srcFig,
		Desc: "グラフ（pgfplots）の縦軸・横軸にタイトルと単位を入れる",
		Check: func(c *Ctx) {
			axisRe := re(`\\begin\s*\{(?:axis|semilogxaxis|semilogyaxis|loglogaxis)\}\s*\[`)
			for _, m := range c.D.T.FindAll(axisRe) {
				g, ok := readGroup(c.D.T.R, m.End()-1, '[', ']', len(c.D.T.R), false)
				if !ok {
					continue
				}
				opt := string(c.D.T.R[g.CS:g.CE])
				var miss []string
				if !re(`\bxlabel\s*=`).MatchString(opt) && !re(`xticklabels`).MatchString(opt) {
					miss = append(miss, "横軸")
				}
				if !re(`\bylabel\s*=`).MatchString(opt) {
					miss = append(miss, "縦軸")
				}
				if len(miss) > 0 {
					c.Add(m.Start(), "グラフの"+strings.Join(miss, "・")+"にタイトルがない", c.D.SourceLine(m.Start()), "xlabel={時間 [s]} のように単位も入れる")
					continue
				}
				for _, lm := range re(`([xy])label\s*=\s*\{?([^,}\]]*)`).FindAllStringSubmatch(opt, -1) {
					lab := lm[2]
					if !re(`[\[(（]|\\si|\\SI|\\unit|%|％|回|人|個|件|点|数|率|割合|順位|条件|手法`).MatchString(lab) {
						ax := map[string]string{"x": "横軸", "y": "縦軸"}[lm[1]]
						c.Add(m.Start(), ax+"「"+strings.TrimSpace(lab)+"」に単位がない", c.D.SourceLine(m.Start()), "「時間 [s]」のように単位を書く", Info)
					}
				}
			}
		}})

	register(&Rule{ID: "float.color-only", Severity: Info, Kind: kHeur, Source: srcYou,
		Desc: "グラフの系列を色だけで区別しない（白黒印刷でも読めるようにマーカーや線種を変える）",
		Check: func(c *Ctx) {
			for _, e := range c.D.Envs {
				if !re(`^(?:axis|semilogxaxis|semilogyaxis|loglogaxis)$`).MatchString(e.Name) {
					continue
				}
				body := c.D.T.Sub(e.CStart, e.CEnd)
				plots := re(`\\addplot\+?\s*(?:\[([^\]]*)\])?`).FindAllStringSubmatch(body, -1)
				if len(plots) < 2 {
					continue
				}
				colorOnly := 0
				for _, p := range plots {
					o := p[1]
					if re(`mark\s*=|dashed|dotted|dashdotted|pattern|only marks|ybar`).MatchString(o) {
						continue
					}
					if re(`color\s*=|draw\s*=|fill\s*=|\b(?:red|blue|green|orange|purple|cyan|magenta|black|gray|brown|teal|violet)\b`).MatchString(o) {
						colorOnly++
					}
				}
				if colorOnly >= 2 {
					c.Add(e.Begin, "グラフの系列を色だけで区別している", c.D.SourceLine(e.Begin), "mark=… や dashed などで白黒でも区別できるようにする")
				}
			}
		}})

	register(&Rule{ID: "table.width", Severity: Info, Kind: kHeur, Source: srcTab,
		Desc: "表が本文の幅からはみ出さないようにする（列が多すぎないか）",
		Check: func(c *Ctx) {
			maxCols := c.Int("max_columns", 8)
			for _, f := range c.D.Floats {
				for _, t := range f.Tabulars {
					if t.Name != "tabular" {
						continue
					}
					rs := c.D.T.R
					i := t.Begin
					for i < len(rs) && rs[i] != '}' {
						i++
					}
					g, ok := readGroup(rs, i+1, '{', '}', t.CEnd, true)
					if !ok {
						continue
					}
					spec := string(rs[g.CS:g.CE])
					spec = re(`\{[^{}]*\}`).ReplaceAllString(spec, "")
					n := len(re(`[lcrpmbXSL]`).FindAllString(spec, -1))
					wrapped := len(c.D.T.Find(re(`\\resizebox|\\scalebox|\\small|\\footnotesize|\\scriptsize|adjustbox`), f.Env.CStart, t.Begin)) > 0
					if n > maxCols && !wrapped {
						c.Add(t.Begin, "表の列が"+itoa(n)+"列ある．本文の幅からはみ出さないか", c.floatCtx(f), "列を減らすか，表を縦向きにする")
					}
				}
			}
		}})

	register(&Rule{ID: "bibitem.venue-italic", Severity: Info, Kind: kHeur, Source: srcRef,
		Desc: "手書きの文献リストで，会議名・雑誌名を斜体にする",
		Check: func(c *Ctx) {
			items := c.D.BibItems
			if len(items) < 3 {
				return
			}
			it := re(`\\textit|\\emph|\\it\b|\\itshape|\\textsl`)
			var lacking []BibItem
			for _, b := range items {
				if !it.MatchString(c.D.T.Sub(b.Unit.Start, b.Unit.End)) {
					lacking = append(lacking, b)
				}
			}
			if len(lacking) == 0 || len(lacking) == len(items) && len(items) > 0 {
				if len(lacking) == len(items) {
					c.AddU(items[0].Unit, 0, "文献リストで会議名・雑誌名が斜体になっていない", `\textit{Proc. of …} のように斜体にする`)
				}
				return
			}
			for _, b := range lacking {
				c.AddU(b.Unit, 0, "この文献だけ会議名・雑誌名が斜体になっていない", `\textit{…}`)
			}
		}})

	register(&Rule{ID: "bib.newer-version", Severity: Info, Kind: kHeur, Source: srcRef,
		Desc: "同じ著者の似た内容の文献は，新しく，よりまとまった版を引用する",
		Check: func(c *Ctx) {
			type ent struct {
				e     *BibEntry
				first string
				year  int
				bi    map[string]bool
			}
			var es []ent
			for _, k := range c.D.BibOrder {
				e := c.D.Bib[k]
				as := splitAuthors(e.Fields["author"])
				if len(as) == 0 {
					continue
				}
				first := strings.ToLower(re(`[^A-Za-zぁ-んァ-ヴ一-龥]`).ReplaceAllString(surname(as[0]), ""))
				y, _ := strconv.Atoi(re(`[0-9]{4}`).FindString(e.Fields["year"]))
				es = append(es, ent{e, first, y, bigrams(strings.ToLower(cleanBib(e.Fields["title"])))})
			}
			for i := range es {
				for j := range es {
					if i == j || es[i].first == "" || es[i].first != es[j].first || es[i].year == 0 || es[i].year >= es[j].year {
						continue
					}
					s := jaccard(es[i].bi, es[j].bi)
					if s >= 0.55 && s < 0.98 {
						c.bibAdd(es[i].e, "同じ著者の似た題目の新しい文献「"+es[j].e.Key+"」（"+itoa(es[j].year)+"）がある", "新しい版だけを引用する")
					}
				}
			}
		}})

	register(&Rule{ID: "bib.minor-venue", Severity: Info, Kind: kHeur, Source: srcRef,
		Desc: "全国大会・研究会の予稿より，査読付きの国際会議や論文誌の版を参照する",
		Check: func(c *Ctx) {
			minor := re(`全国大会|研究会|研究報告|技術報告|技術研究報告|講演論文集|講演予稿|予稿集|シンポジウム論文集|Technical Report|Tech\. Rep|IEICE Tech`)
			for _, k := range c.D.BibOrder {
				e := c.D.Bib[k]
				v := cleanBib(e.Fields["booktitle"] + " " + e.Fields["journal"] + " " + e.Fields["institution"])
				if m := minor.FindString(v); m != "" {
					c.bibAdd(e, "「"+m+"」の文献．国際会議や論文誌の版がないか", "よりまとまった版があればそちらを引用する")
				}
			}
		}})

	register(&Rule{ID: "wording.juugen", Severity: Warning, Kind: kMech, Source: srcYou,
		Desc: "重言（アプリケーションへの応用，まず最初に，違和感を感じる など）を避ける",
		Check: func(c *Ctx) {
			for _, w := range c.Lists("words") {
				if len(w) < 2 {
					continue
				}
				r, err := regexp.Compile(w[0])
				if err != nil {
					continue
				}
				c.eachMatch(c.text(), r, func(u *Unit, m Match) {
					c.AddMatch(u, m, "重言「"+m.Str(0)+"」", w[1])
				})
			}
		}})

	register(&Rule{ID: "wording.wo-okonau", Severity: Info, Kind: kMech, Source: srcYou,
		Desc: "「〜を行う」「〜の確認を行った」は「〜する」「〜した」で十分なことが多い",
		Check: func(c *Ctx) {
			r := re(`([一-龥]{2,})(?:を|の)(?:行う|行い|行った|行って|行なう|行なった|行なっ|おこなう|おこなった)`)
			skip := map[string]bool{"研究": true, "実験": true, "議論": true, "操作": true, "作業": true, "処理": true}
			c.eachMatch(c.text(), r, func(u *Unit, m Match) {
				noun := m.Str(1)
				if skip[noun] {
					return
				}
				fix := noun + "する"
				if re(`った|って|なっ`).MatchString(m.Str(0)) {
					fix = noun + "した"
				}
				c.AddMatch(u, m, "「"+m.Str(0)+"」", fix)
			})
		}})
}
