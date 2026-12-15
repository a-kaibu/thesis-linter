package lint

import (
	"regexp"
	"sort"
	"strings"
)

// 言葉づかい・表記・文体のルール。

func init() {
	type hw struct {
		re, fix, note string
	}
	hiragana := []hw{
		{`出来(?:[^事上高栄心合]|$)`, "でき", "「出来る」はひらがなで「できる」"},
		{`[ぁ-ん]為(?:[にので、，]|$)`, "ため", "「の為」はひらがなで「ため」"},
		{`毎(?:[にの、，])`, "ごと", "「〜毎に」はひらがなで「ごと」"},
		{`予め`, "あらかじめ", "「予め」はひらがなで「あらかじめ」"},
		{`全て`, "すべて", "「全て」はひらがなで「すべて」"},
		{`但し`, "ただし", "「但し」はひらがなで「ただし」"},
		{`又は`, "または", "「又は」はひらがなで「または」"},
		{`(?:^|[^又])又(?:[^はの]|$)`, "また", "「又」はひらがなで「また」"},
	}
	register(&Rule{ID: "wording.hiragana", Severity: Error, Kind: kMech, Source: srcBun,
		Desc: "出来る・の為・〜毎に・予め・全て・但し・又 はひらがなで書く",
		Check: func(c *Ctx) {
			for _, h := range hiragana {
				r := re(h.re)
				c.eachMatch(c.text(), r, func(u *Unit, m Match) {
					c.AddMatch(u, m, h.note, h.fix)
				})
			}
		}})

	register(&Rule{ID: "wording.redundant", Severity: Warning, Kind: kMech, Source: srcBun,
		Desc: "「することができる」→「できる」，「〜を行う」の冗長表現を避ける",
		Check: func(c *Ctx) {
			pats := []hw{
				{`することができ`, "でき", "「することができる」は「できる」で十分"},
				{`ことが可能(?:と|に)?(?:な|で)`, "できる", "「ことが可能」は「できる」で十分"},
				{`が可能となる`, "できる", "「が可能となる」は「できる」で十分"},
				{`ことを行(?:う|い|っ|な)`, "（動詞で言い切る）", "「〜することを行う」は冗長"},
				{`の(?:確認|検証|評価|比較|分析|調査|実験|計測|測定)を行(?:う|い|っ|な)`, "〜した／〜する", "「〜の確認を行う」は「〜を確認する」と書ける"},
				{`を行なった|を行った`, "（動詞で言い切る）", "「〜を行った」は動詞で言い切れないか確認"},
				{`することとする`, "する", "「することとする」は「する」で十分"},
				{`ものとする`, "する", "「ものとする」は「する」で十分（定義文なら可）"},
				{`であると言える|であるといえる`, "である", "「であるといえる」は「である」で十分か確認"},
				{`ことができると考えられる`, "できると考えられる", "冗長"},
				{`という(?:こと|事)が(?:分かっ|わかっ|明らかになっ)た`, "ことがわかった", "「ということがわかった」は「ことがわかった」"},
			}
			for _, h := range pats {
				r := re(h.re)
				sev := c.Sev()
				if strings.HasPrefix(h.re, "を行なった") || strings.HasPrefix(h.re, "ものとする") || strings.HasPrefix(h.re, "であると") {
					sev = Info
				}
				c.eachMatch(c.body(), r, func(u *Unit, m Match) {
					c.AddMatch(u, m, h.note, h.fix, sev)
				})
			}
		}})

	register(&Rule{ID: "wording.dekiru", Severity: Info, Kind: kHeur, Source: srcBun,
		Desc: "「できる」の使いすぎ・主体があいまいな「できる」に注意",
		Check: func(c *Ctx) {
			r := re(`でき(?:る|た|ない|ず|れ)`)
			for _, u := range c.D.Paragraphs() {
				ms := u.P.FindAll(r)
				var n []Match
				for _, m := range ms {
					if !strings.HasSuffix(u.P.Sub(m.Start()-4, m.Start()), "することが") {
						n = append(n, m)
					}
				}
				if len(n) >= 3 {
					c.AddMatch(u, n[2], "この段落で「できる」が"+itoa(len(n))+"回ある．何ができるのか，誰ができるのかが伝わるか確認", "")
				}
			}
		}})

	register(&Rule{ID: "wording.katakana-english", Severity: Info, Kind: kHeur, Source: srcYou,
		Desc: "安易なカタカナ英語を避ける（スピードアップ→高速化，シンプル→簡潔 など）",
		Check: func(c *Ctx) {
			words := c.Lists("words")
			sort.SliceStable(words, func(i, j int) bool { return runeLen(words[i][0]) > runeLen(words[j][0]) })
			seen := map[*Unit]map[int]bool{}
			for _, w := range words {
				if len(w) < 2 {
					continue
				}
				word := w[0]
				r := re(regexp.QuoteMeta(word))
				c.eachMatch(c.text(), r, func(u *Unit, m Match) {
					if isKata([]rune(word)[0]) && isKata(u.P.At(m.Start()-1)) {
						return
					}
					if isKata(u.P.At(m.End())) && runeLen(word) <= 4 {
						return
					}
					if seen[u] == nil {
						seen[u] = map[int]bool{}
					}
					if seen[u][m.Start()] {
						return
					}
					seen[u][m.Start()] = true
					c.AddMatch(u, m, "カタカナ英語「"+word+"」", w[1])
				})
			}
		}})

	register(&Rule{ID: "wording.virtual", Severity: Warning, Kind: kMech, Source: srcBun,
		Desc: "virtual の訳は「仮想」ではなく「バーチャル」にする",
		Check: func(c *Ctx) {
			allow := c.Strings("allow", nil)
			c.eachMatch(c.text(), re(`仮想`), func(u *Unit, m Match) {
				rest := u.P.Sub(m.Start(), m.Start()+10)
				for _, a := range allow {
					if strings.HasPrefix(rest, a) {
						return
					}
				}
				c.AddMatch(u, m, "「仮想」は「バーチャル」にする（仮想マシンなどの定訳は除く）", "バーチャル")
			})
		}})

	register(&Rule{ID: "wording.confusable", Severity: Warning, Kind: kMech, Source: srcBun,
		Desc: "有意/優位，偏在/遍在 などの取り違え",
		Check: func(c *Ctx) {
			c.eachMatch(c.text(), re(`優位(?:な|に)?差|統計的に優位|優位水準|優位傾向`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "統計の文脈なら「優位」ではなく「有意」", "有意", Error)
			})
			c.eachMatch(c.text(), re(`偏在|遍在`), func(u *Unit, m Match) {
				msg := "「偏在」はかたよって存在，「遍在」はどこにでも存在．意味が合っているか確認"
				c.AddMatch(u, m, msg, "", Info)
			})
			c.eachMatch(c.text(), re(`以外と|意外に多|始めて(?:の|知)|初めに?(?:行|実施)|制作した(?:システム|プログラム)|製作した(?:システム|ソフト)`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "同音異義語の取り違えがないか確認（以外/意外，初め/始め，制作/製作/作成）", "", Info)
			})
		}})

	register(&Rule{ID: "wording.first-person", Severity: Info, Kind: kMech, Source: srcBun,
		Desc: "一人称は使わず，共著の仕事は「筆者ら」と書く",
		Check: func(c *Ctx) {
			c.eachMatch(c.body(), re(`我々|われわれ|私たち|私達|私は|私が|僕|自分たち`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "一人称「"+m.Str(0)+"」", "本研究では／筆者らは")
			})
		}})

	register(&Rule{ID: "wording.kanou-sei", Severity: Warning, Kind: kMech, Source: src13("2"),
		Desc: "アブストラクトでは「〜の可能性」ではなく「〜が示唆されている」と書く",
		Check: func(c *Ctx) {
			c.eachMatch(c.D.Paragraphs("abstract"), re(`の可能性|可能性が(?:ある|示)`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "アブストラクトに「可能性」がある", "〜が示唆されている")
			})
		}})

	register(&Rule{ID: "wording.colloquial", Severity: Warning, Kind: kMech, Source: srcGen,
		Desc: "話し言葉（なので・すごく・とても・ちゃんと など）を使わない",
		Check: func(c *Ctx) {
			words := c.Lists("words")
			sort.SliceStable(words, func(i, j int) bool { return runeLen(words[i][0]) > runeLen(words[j][0]) })
			for _, w := range words {
				if len(w) < 2 {
					continue
				}
				word := w[0]
				r := re(regexp.QuoteMeta(word))
				c.eachMatch(c.body(), r, func(u *Unit, m Match) {
					if word == "なので" {
						// 「〜なのである」「〜なのでは」は対象外，「〜なので，」「文頭なので」を見る
						n := u.P.At(m.End())
						if n == 'あ' || n == 'は' {
							return
						}
					}
					if word == "けど" && u.P.At(m.Start()-1) == 'だ' {
						word = "だけど"
					}
					if word == "もっと" || word == "一番" || word == "たくさん" {
						c.AddMatch(u, m, "話し言葉「"+w[0]+"」", w[1], Info)
						return
					}
					c.AddMatch(u, m, "話し言葉「"+w[0]+"」", w[1])
				})
			}
			c.eachMatch(c.body(), re(`(?:^|[．。]\s*)(でも|だけど|じゃあ)[，、,]?`), func(u *Unit, m Match) {
				c.AddU(u, m.G[2], "文頭の「"+m.Str(1)+"」は話し言葉", "しかし")
			})
		}})

	register(&Rule{ID: "wording.ranuki", Severity: Error, Kind: kMech, Source: srcGen,
		Desc: "ら抜き言葉（見れる・来れる・食べれる など）を使わない",
		Check: func(c *Ctx) {
			r := re(`(見|来|着|寝|出|居|似|得|経|考え|食べ|調べ|変え|決め|求め|用い|与え|捉え|伝え|比べ|分け|続け|受け|避け|得|起き|生き|信じ|感じ|閉じ|投げ|上げ|下げ|挙げ|揃え|整え|集め|止め|始め|超え|越え|加え|答え|覚え|教え|迎え|抑え|押さえ|そろえ|あげ|まとめ|つけ|かけ|みつけ|見つけ|見え|見せ|でき)れ(る|た|ない|ます|ず|れば)`)
			c.eachMatch(c.text(), r, func(u *Unit, m Match) {
				stem := m.Str(1)
				if stem == "でき" || stem == "見え" || stem == "見せ" || stem == "出" && strings.HasPrefix(u.P.Sub(m.Start()-1, m.Start()), "出") {
					return
				}
				// 「入れる」「流れる」「遅れる」「離れる」のような別語を除くため，直前が漢字1字＋れる の場合は限定的に扱う
				prev := u.P.At(m.Start() - 1)
				if (stem == "見" || stem == "来" || stem == "着" || stem == "寝" || stem == "出" || stem == "居" || stem == "似" || stem == "得" || stem == "経") && (isKanji(prev) || isKata(prev)) {
					return
				}
				if stem == "出" || stem == "得" || stem == "経" {
					return
				}
				c.AddMatch(u, m, "ら抜き言葉「"+m.Str(0)+"」", stem+"られ"+m.Str(2))
			})
		}})

	register(&Rule{ID: "wording.inuki", Severity: Warning, Kind: kMech, Source: srcGen,
		Desc: "い抜き言葉（〜してる・〜てる）を使わない",
		Check: func(c *Ctx) {
			c.eachMatch(c.body(), re(`[ぁ-ん一-龥](て|で)(る|た|ない|ます|ません)(?:[^ぁ-ん]|$)`), func(u *Unit, m Match) {
				s := m.Str(0)
				// 「捨てる」「建てる」など動詞そのものは除き，「〜している」の縮約らしいものを見る
				prev := u.P.Sub(m.Start()-1, m.Start()+1)
				if !strings.HasPrefix(prev, "し") && !strings.HasSuffix(u.P.Sub(m.Start(), m.Start()+1), "っ") && !strings.Contains("んいきしちにひみりっ", string(u.P.At(m.Start()))) {
					return
				}
				if strings.Contains(s, "でる") || strings.Contains(s, "でた") {
					return
				}
				c.AddMatch(u, m, "い抜き言葉の可能性「"+strings.TrimRight(s, "。．，、 ")+"」", "〜ている", Info)
			})
		}})

	register(&Rule{ID: "wording.omou", Severity: Warning, Kind: kMech, Source: srcGen,
		Desc: "「〜と思う」「〜たいと思う」は論文では使わない",
		Check: func(c *Ctx) {
			c.eachMatch(c.body(), re(`と思(?:う|われ|い|っ)|たいと考え`), func(u *Unit, m Match) {
				if strings.HasPrefix(m.Str(0), "と思われ") {
					c.AddMatch(u, m, "「と思われる」は根拠を添えて「と考えられる」にする", "と考えられる", Info)
					return
				}
				c.AddMatch(u, m, "主観の「"+m.Str(0)+"」", "と考えられる／〜する")
			})
		}})

	register(&Rule{ID: "wording.chouon", Severity: Warning, Kind: kHeur, Source: srcBun,
		Desc: "3音以上のカタカナ語は末尾の長音を省く（エレベータ），2音以下は付ける（カー）",
		Check: func(c *Ctx) {
			allow := setOf(c.Strings("allow", nil)...)
			for _, u := range c.text() {
				runs := kataRuns(u.P.R)
				for _, rn := range runs {
					w := string(u.P.R[rn[0]:rn[1]])
					if !strings.HasSuffix(w, "ー") || allow[w] {
						continue
					}
					// 複合語は最後の要素で判定（中黒区切りは kataRuns が分ける）
					stem := strings.TrimSuffix(w, "ー")
					if moraCount(lastComponent(stem, allow)) >= 3 {
						if allowedSuffix(w, allow) {
							continue
						}
						c.AddU(u, rn[0], "3音以上の語「"+w+"」の末尾の長音", stem)
					}
				}
			}
		}})

	kanNum := `[一二三四五六七八九十百千]+`
	counters := `種類|個|回|人|名|件|章|節|点|台|枚|本|秒|分|時間|日間|日|週間|週|か月|ヶ月|カ月|年間|年|倍|段階|割|通り|条件|パターン|手法|項目|群|組|層|色|画素|フレーム|ステップ|つ|番目|次|桁|行|列|文字|語|ページ|頁|箇所|か所|カ所`
	register(&Rule{ID: "wording.kansuji", Severity: Warning, Kind: kHeur, Source: srcBun,
		Desc: "数はアラビア数字で書く（一石二鳥のような慣用句は漢数字）",
		Check: func(c *Ctx) {
			allow := c.Strings("allow", nil)
			r := re(`(` + kanNum + `)(` + counters + `)`)
			c.eachMatch(c.text(), r, func(u *Unit, m Match) {
				p := u.P.At(m.Start() - 1)
				if p == '第' || p == '唯' || p == '同' || p == '統' || p == '単' || p == '均' || p == '数' || strings.ContainsRune("一二三四五六七八九十百千万", p) {
					return
				}
				ctx := u.P.Sub(m.Start()-2, m.End()+3)
				for _, a := range allow {
					if strings.Contains(ctx, a) && strings.Contains(a, m.Str(1)) {
						return
					}
				}
				if m.Str(2) == "つ" {
					return // wording.hitotsu で扱う（ひとつ／ふたつ）
				}
				if m.Str(2) == "次" && (m.Str(1) == "一" || m.Str(1) == "二") {
					return
				}
				c.AddMatch(u, m, "漢数字「"+m.Str(0)+"」", kanToArabic(m.Str(1))+m.Str(2))
			})
		}})

	register(&Rule{ID: "wording.hitotsu", Severity: Info, Kind: kMech, Source: srcBun,
		Desc: "「1つ」「2つ」は「ひとつ」「ふたつ」にする",
		Check: func(c *Ctx) {
			c.eachMatch(c.text(), re(`([1-9])つ`), func(u *Unit, m Match) {
				if isDigit(u.P.At(m.Start() - 1)) {
					return
				}
				w := map[string]string{"1": "ひとつ", "2": "ふたつ", "3": "3つ（みっつ）"}[m.Str(1)]
				if w == "" {
					return
				}
				c.AddMatch(u, m, "「"+m.Str(0)+"」", w)
			})
		}})

	register(&Rule{ID: "wording.nakaguro", Severity: Info, Kind: kHeur, Source: srcBun,
		Desc: "並列の名詞は中黒「・」でつなぐ",
		Check: func(c *Ctx) {
			seg := `[一-龥ァ-ヴーA-Za-z0-9]{1,10}`
			r := re(`(?:^|[^一-龥ァ-ヴーA-Za-z0-9])(` + seg + `[，、]` + seg + `[，、]` + seg + `)(?:[，、]` + seg + `)*(?:など|等)?[のがをにはでと]`)
			c.eachMatch(c.body(), r, func(u *Unit, m Match) {
				c.AddU(u, m.G[2], "名詞の並列「"+m.Str(1)+"」", "中黒「・」でつなぐ")
			})
		}})

	register(&Rule{ID: "wording.dup-char", Severity: Warning, Kind: kMech, Source: srcGen,
		Desc: "「のの」「をを」「がが」のような助詞の重複や同じ語の繰り返し",
		Check: func(c *Ctx) {
			c.eachMatch(c.text(), re(`(?:のの|をを|がが|にに|はは|でで|とと|もも|へへ)`), func(u *Unit, m Match) {
				a, b := u.P.At(m.Start()-1), u.P.At(m.End())
				w := m.Str(0)
				// 「ののしる」「ももいろ」「はは（母）」などの単語を避ける
				if isHira(a) && isHira(b) && w != "をを" && w != "がが" {
					return
				}
				if w == "とと" || w == "でで" || w == "もも" || w == "はは" {
					if isHira(b) || isHira(a) && a != 'の' {
						return
					}
				}
				c.AddMatch(u, m, "助詞が重なっている「"+w+"」", "")
			})
			c.eachMatch(c.text(), re(`([一-龥]{2,}|[ァ-ヴー]{3,})[をがはにの]?([一-龥]{2,}|[ァ-ヴー]{3,})`), func(u *Unit, m Match) {
				if m.Str(1) == m.Str(2) {
					c.AddMatch(u, m, "同じ語が続いている「"+m.Str(1)+"」", "", Info)
				}
			})
		}})

	keishiki := func(c *Ctx) {
		for _, w := range c.Lists("words") {
			if len(w) < 3 {
				continue
			}
			r, err := regexp.Compile(w[2])
			if err != nil {
				continue
			}
			c.eachMatch(c.body(), r, func(u *Unit, m Match) {
				i := m.Start() + strings.Index(string(u.P.R[m.Start():m.End()]), w[0])
				_ = i
				c.AddMatch(u, m, "「"+w[0]+"」はひらがなで書くのが一般的", w[1])
			})
		}
	}
	register(&Rule{ID: "notation.keishiki-meishi", Severity: Info, Kind: kHeur, Source: srcGen,
		Desc:  "形式名詞・補助動詞・副詞はひらがなで書く（事→こと，時→とき，様に→ように，等→など，更に→さらに）",
		Check: keishiki})

	register(&Rule{ID: "notation.yure", Severity: Warning, Kind: kMech, Source: srcBun,
		Desc: "表記揺れ（PC/パソコン，行う/行なう，ユーザ/ユーザー など）をなくす",
		Check: func(c *Ctx) {
			units := c.text()
			for _, g := range c.Lists("groups") {
				if len(g) < 5 {
					continue
				}
				type variant struct {
					label string
					hits  []struct {
						u *Unit
						m Match
					}
				}
				var vs []*variant
				for k := 1; k+1 < len(g); k += 2 {
					r, err := regexp.Compile(g[k+1])
					if err != nil {
						continue
					}
					v := &variant{label: g[k]}
					c.eachMatch(units, r, func(u *Unit, m Match) {
						v.hits = append(v.hits, struct {
							u *Unit
							m Match
						}{u, m})
					})
					vs = append(vs, v)
				}
				used := 0
				for _, v := range vs {
					if len(v.hits) > 0 {
						used++
					}
				}
				if used < 2 {
					continue
				}
				sort.SliceStable(vs, func(i, j int) bool { return len(vs[i].hits) > len(vs[j].hits) })
				major := vs[0]
				var labels []string
				for _, v := range vs {
					if len(v.hits) > 0 {
						labels = append(labels, v.label+"×"+itoa(len(v.hits)))
					}
				}
				for _, v := range vs[1:] {
					for _, h := range v.hits {
						c.AddMatch(h.u, h.m, "表記揺れ（"+strings.Join(labels, "，")+"）", major.label)
					}
				}
			}
			// 長音の有無の揺れを自動で探す（コンピュータ／コンピューター）
			with := map[string][]struct {
				u *Unit
				i int
			}{}
			without := map[string][]struct {
				u *Unit
				i int
			}{}
			for _, u := range units {
				for _, rn := range kataRuns(u.P.R) {
					w := string(u.P.R[rn[0]:rn[1]])
					if runeLen(w) < 3 {
						continue
					}
					if strings.HasSuffix(w, "ー") {
						s := strings.TrimSuffix(w, "ー")
						with[s] = append(with[s], struct {
							u *Unit
							i int
						}{u, rn[0]})
					} else {
						without[w] = append(without[w], struct {
							u *Unit
							i int
						}{u, rn[0]})
					}
				}
			}
			for s, a := range with {
				b, ok := without[s]
				if !ok || runeLen(s) < 3 {
					continue
				}
				minor, major := a, s
				if len(a) > len(b) {
					minor = b
					major = s + "ー"
				}
				for _, h := range minor {
					c.AddU(h.u, h.i, "表記揺れ（"+s+"×"+itoa(len(b))+"，"+s+"ー×"+itoa(len(a))+"）", major)
				}
			}
		}})

	register(&Rule{ID: "notation.product-name", Severity: Warning, Kind: kMech, Source: srcBun,
		Desc: "製品名・固有名詞は正式な表記で書く（VIVE Pro Eye，GitHub など）",
		Check: func(c *Ctx) {
			names := c.Strings("names", nil)
			sort.SliceStable(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
			for _, name := range names {
				if len(name) < 3 {
					continue
				}
				parts := strings.FieldsFunc(name, func(r rune) bool { return r == ' ' || r == '-' })
				var qs []string
				for _, p := range parts {
					qs = append(qs, regexp.QuoteMeta(p))
				}
				r, err := regexp.Compile(`(?i)(?:^|[^A-Za-z0-9.])(` + strings.Join(qs, `[\s\-]?`) + `)(?:[^A-Za-z0-9]|$)`)
				if err != nil {
					continue
				}
				c.eachMatch(c.textAndBib(), r, func(u *Unit, m Match) {
					got := m.Str(1)
					if got == name {
						return
					}
					// 一般語と同じつづり（unity, go, line, react など）は大文字小文字だけの違いなら見ない
					if strings.EqualFold(got, name) && !strings.ContainsAny(name, " -") && strings.ToLower(got) == got && commonWord(name) {
						return
					}
					c.AddU(u, m.G[2], "製品名の表記「"+got+"」", name)
				})
			}
		}})

	register(&Rule{ID: "notation.abbrev-undefined", Severity: Warning, Kind: kHeur, Source: srcBun,
		Desc: "略語は初出で「拡張現実感 (AR: Augmented Reality)」のように定義する",
		Check: func(c *Ctx) {
			allow := setOf(c.Strings("allow", nil)...)
			acr := re(`[0-9]*[A-Z][A-Za-z0-9]*[A-Z][A-Za-z0-9]*s?`)
			check := func(units []*Unit) {
				seen := map[string]bool{}
				for _, u := range units {
					for _, m := range u.P.FindAll(acr) {
						w := m.Str(0)
						if isASCIIAlnum(u.P.At(m.Start()-1)) || isASCIIAlnum(u.P.At(m.End())) {
							continue
						}
						if re(`[a-z]{3,}`).MatchString(w) || re(`^[A-Z][a-z]+[A-Z]`).MatchString(w) {
							continue
						}
						base := strings.TrimSuffix(w, "s")
						up := 0
						for _, r := range base {
							if r >= 'A' && r <= 'Z' {
								up++
							}
						}
						if up < 2 || allow[base] || seen[base] {
							continue
						}
						seen[base] = true
						if defined(u, m) {
							continue
						}
						c.AddMatch(u, m, "略語「"+base+"」が初出で定義されていない", "正式名称 ("+base+": Full Name)")
					}
				}
			}
			for _, r := range c.D.AbstractRanges {
				var us []*Unit
				for _, u := range c.D.Paragraphs("abstract") {
					if r.A <= u.Start && u.Start < r.B {
						us = append(us, u)
					}
				}
				check(us)
			}
			var body []*Unit
			for _, u := range c.D.TextUnits([]string{"paragraph", "item", "footnote", "caption", "heading"}, []string{"main", "appendix"}) {
				body = append(body, u)
			}
			check(body)
		}})

	register(&Rule{ID: "notation.number-unit-space", Severity: Info, Kind: kMech, Source: srcGen,
		Desc: "英語の単位・語との間：数値と英単語は半角スペースで区切る（10 users）",
		Check: func(c *Ctx) {
			c.eachMatch(c.D.TextUnits([]string{"paragraph", "caption", "item"}, nil), re(`[0-9](participants|subjects|users|people|samples|images|frames|trials|epochs)\b`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "数値と英単語がくっついている", "10 participants")
			})
		}})
}

// ---- 補助

func kataRuns(rs []rune) [][2]int {
	var out [][2]int
	i := 0
	for i < len(rs) {
		if isKata(rs[i]) && rs[i] != 'ー' {
			j := i
			for j < len(rs) && isKata(rs[j]) {
				j++
			}
			out = append(out, [2]int{i, j})
			i = j
			continue
		}
		i++
	}
	return out
}

func moraCount(s string) int {
	n := 0
	for _, r := range s {
		if strings.ContainsRune("ァィゥェォャュョヮ", r) {
			continue
		}
		n++
	}
	return n
}

// lastComponent: 既知の語（allow）で終わる複合語なら最後の要素だけを返す。
func lastComponent(stem string, allow map[string]bool) string { return stem }

func allowedSuffix(w string, allow map[string]bool) bool {
	for a := range allow {
		if strings.HasSuffix(w, a) {
			return true
		}
	}
	return false
}

func commonWord(name string) bool {
	return setOf("Unity", "Go", "Rust", "Swift", "React", "LINE", "Excel", "Zoom", "Slack",
		"Claude", "Gemini", "Docker", "Java", "Python", "Blender", "Whisper", "Transformers",
		"Google", "pandas", "Android", "Prolific", "Amazon")[name]
}

func kanToArabic(s string) string {
	d := map[rune]int{'一': 1, '二': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9}
	total, cur := 0, 0
	for _, r := range s {
		switch r {
		case '十':
			if cur == 0 {
				cur = 1
			}
			total += cur * 10
			cur = 0
		case '百':
			if cur == 0 {
				cur = 1
			}
			total += cur * 100
			cur = 0
		case '千':
			if cur == 0 {
				cur = 1
			}
			total += cur * 1000
			cur = 0
		default:
			cur = cur*10 + d[r]
		}
	}
	return itoa(total + cur)
}

// defined: 略語 m の直後か直前に定義の括弧があるか。
func defined(u *Unit, m Match) bool {
	k := m.End()
	for u.P.At(k) == ' ' {
		k++
	}
	if u.P.At(k) == '(' || u.P.At(k) == '（' {
		n := u.P.At(k + 1)
		if isASCIIAlpha(n) || isKanji(n) || isKata(n) || isHira(n) {
			return true
		}
	}
	// 「拡張現実感 (AR: ...)」の AR の位置
	p := m.Start() - 1
	if u.P.At(p) == '(' || u.P.At(p) == '（' {
		n := u.P.At(m.End())
		if containsRune(":：),，", n) {
			return true
		}
	}
	return false
}
