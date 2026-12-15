package lint

import (
	"strings"
)

// 句読点・記号・空白・tex の書き方など，機械的に判定できる表記のルール。

const (
	srcBun  = "文章"
	srcFig  = "図表"
	srcTab  = "図表"
	srcRef  = "参考文献"
	srcTex  = "LaTeX"
	srcYou  = "体裁"
	srcPara = "段落"
	srcGen  = "文章"
	kMech   = "機械"
	kHeur   = "推定"
)

// src13 は構成に関する分類名を返す（"1,7" のような複数指定も可）。
func src13(n string) string {
	names := map[string]string{"1": "表題", "2": "概要", "3": "序論", "4": "章構成", "5": "段落", "6": "つながり", "7": "見出し"}
	var out []string
	for _, k := range strings.Split(n, ",") {
		if v, ok := names[strings.TrimSpace(k)]; ok {
			out = append(out, v)
		}
	}
	return strings.Join(out, ",")
}

func init() {
	register(&Rule{ID: "punct.ja-touten-kuten", Severity: Error, Kind: kMech, Source: srcBun,
		Desc: "句読点をそろえる（既定は「，．」．設定 style で「、。」にもできる）",
		Check: func(c *Ctx) {
			want := []rune(c.Strings("style", []string{"，．"})[0] + "，．")
			comma, period := string(want[0]), string(want[1])
			other := map[string]string{"、": "，", "。": "．", "，": "、", "．": "。"}
			pat := "[" + other[comma] + other[period] + "]"
			c.eachMatch(c.textAndBib(), re(pat), func(u *Unit, m Match) {
				fix := comma
				if m.Str(0) == "。" || m.Str(0) == "．" {
					fix = period
				}
				c.AddMatch(u, m, "「"+m.Str(0)+"」ではなく「"+fix+"」を使う", fix)
			})
		}})

	register(&Rule{ID: "punct.ascii-in-japanese", Severity: Warning, Kind: kMech, Source: srcBun,
		Desc: "日本語の直後の半角「,」「.」は全角「，」「．」にする",
		Check: func(c *Ctx) {
			c.eachMatch(c.text(), re(`[,.]`), func(u *Unit, m Match) {
				i := m.Start()
				if !isJA(u.P.At(i - 1)) {
					return
				}
				n := u.P.At(i + 1)
				if isASCIIAlnum(n) {
					return
				}
				fix := "，"
				if m.Str(0) == "." {
					fix = "．"
				}
				c.AddMatch(u, m, "日本語の後は全角の「"+fix+"」にする", fix)
			})
		}})

	register(&Rule{ID: "charset.fullwidth-alnum", Severity: Error, Kind: kMech, Source: srcBun,
		Desc: "英数字は半角にする",
		Check: func(c *Ctx) {
			c.eachMatch(c.textAndBib(), re(`[０-９Ａ-Ｚａ-ｚ]+`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "全角英数字「"+m.Str(0)+"」は半角にする", toHalf(m.Str(0)))
			})
		}})

	register(&Rule{ID: "charset.fullwidth-space", Severity: Warning, Kind: kMech, Source: srcBun,
		Desc: "全角スペースを使わない",
		Check: func(c *Ctx) {
			c.eachMatch(c.textAndBib(), re(`　+`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "全角スペースがある", "削除するか半角スペースにする")
			})
		}})

	register(&Rule{ID: "charset.fullwidth-paren", Severity: Info, Kind: kMech, Source: srcBun,
		Desc: "括弧は半角「( )」に統一する（前後に半角スペース）",
		Check: func(c *Ctx) {
			c.eachMatch(c.text(), re(`[（）]`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "全角括弧「"+m.Str(0)+"」がある．半角括弧に統一するなら直す", "( )")
			})
		}})

	register(&Rule{ID: "charset.fullwidth-symbol", Severity: Warning, Kind: kMech, Source: srcGen,
		Desc: "％・！・？・＋・＝・＜・＞などの記号は半角にする（感嘆符・疑問符は論文では避ける）",
		Check: func(c *Ctx) {
			c.eachMatch(c.textAndBib(), re(`[％＋＝＜＞／＆＃＄＊＠]`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "全角記号「"+m.Str(0)+"」は半角にする", toHalf(m.Str(0)))
			})
			c.eachMatch(c.text(), re(`[！？!?]`), func(u *Unit, m Match) {
				if u.Kind == "title" || u.Kind == "heading" {
					return
				}
				if m.Str(0) == "?" || m.Str(0) == "!" {
					if !isJA(u.P.At(m.Start() - 1)) {
						return
					}
				}
				c.AddMatch(u, m, "論文本文で「"+m.Str(0)+"」は使わない", "．で終える", Info)
			})
		}})

	register(&Rule{ID: "charset.halfwidth-kana", Severity: Error, Kind: kMech, Source: srcGen,
		Desc: "半角カタカナを使わない",
		Check: func(c *Ctx) {
			c.eachMatch(c.textAndBib(), re(`[ｦ-ﾟ]+`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "半角カタカナ「"+m.Str(0)+"」がある", "全角カタカナにする")
			})
		}})

	register(&Rule{ID: "charset.wave-dash", Severity: Info, Kind: kMech, Source: srcGen,
		Desc: "範囲は「〜」ではなく --（en dash）で書く",
		Check: func(c *Ctx) {
			c.eachMatch(c.text(), re(`[0-9]\s*[〜～]\s*[0-9]`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "数値の範囲に「〜」を使っている", "1--10 のように -- を使う")
			})
		}})

	register(&Rule{ID: "space.after-comma", Severity: Warning, Kind: kMech, Source: srcBun,
		Desc: "半角カンマの後ろには半角スペースを入れる",
		Check: func(c *Ctx) {
			c.eachMatch(c.textAndBib(), re(`,`), func(u *Unit, m Match) {
				i := m.Start()
				n := u.P.At(i + 1)
				if n == 0 || n == ' ' || n == '\n' || containsRune(`"'”’)]}`, n) {
					return
				}
				p := u.P.At(i - 1)
				if isJA(p) || (isDigit(p) && isDigit(n)) {
					return
				}
				if c.rawAt(u, i) != ',' {
					return
				}
				c.AddMatch(u, m, "「,」の後に半角スペースがない", ", ")
			})
		}})

	register(&Rule{ID: "space.after-colon", Severity: Warning, Kind: kMech, Source: srcBun,
		Desc: "半角コロン・セミコロンの後ろには半角スペースを入れる",
		Check: func(c *Ctx) {
			c.eachMatch(c.textAndBib(), re(`[:;]`), func(u *Unit, m Match) {
				i := m.Start()
				n, p := u.P.At(i+1), u.P.At(i-1)
				if n == 0 || n == ' ' || n == '\n' || n == '/' || (isDigit(p) && isDigit(n)) {
					return
				}
				if isJA(n) && isJA(p) {
					return
				}
				if c.rawAt(u, i) != []rune(m.Str(0))[0] {
					return
				}
				c.AddMatch(u, m, "「"+m.Str(0)+"」の後に半角スペースがない", m.Str(0)+" ")
			})
		}})

	register(&Rule{ID: "space.before-paren", Severity: Warning, Kind: kMech, Source: srcBun,
		Desc: "半角「(」の前には半角スペースを入れる",
		Check: func(c *Ctx) {
			c.eachMatch(c.textAndBib(), re(`\(`), func(u *Unit, m Match) {
				i := m.Start()
				p := u.P.At(i - 1)
				if i == 0 || containsRune(" \n([{（「『/-–", p) || c.rawAt(u, i) != '(' {
					return
				}
				c.AddMatch(u, m, "「(」の前に半角スペースがない", " (")
			})
		}})

	register(&Rule{ID: "space.after-paren", Severity: Warning, Kind: kMech, Source: srcBun,
		Desc: "半角「)」の後には半角スペースを入れる（カンマ・ピリオドが続く場合を除く）",
		Check: func(c *Ctx) {
			c.eachMatch(c.textAndBib(), re(`\)`), func(u *Unit, m Match) {
				i := m.Start()
				n := u.P.At(i + 1)
				if n == 0 || containsRune(" \n,.)]}，．。、:;）」』/-–'\"”’", n) || c.rawAt(u, i) != ')' {
					return
				}
				c.AddMatch(u, m, "「)」の後に半角スペースがない", ") ")
			})
		}})

	register(&Rule{ID: "paren.comma-before", Severity: Warning, Kind: kMech, Source: srcBun,
		Desc: "括弧の中は取り除いても文が成り立つようにする（「, (2020)」のような書き方は不可）",
		Check: func(c *Ctx) {
			c.eachMatch(c.textAndBib(), re(`[,，]\s*\(`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "カンマの直後に括弧がある．括弧を取ると文が崩れる", "「, 2020.」のように括弧を外す")
			})
		}})

	register(&Rule{ID: "paren.balance", Severity: Warning, Kind: kMech, Source: srcGen,
		Desc: "括弧・かぎ括弧の対応がとれている",
		Check: func(c *Ctx) {
			pairs := map[rune]rune{')': '(', '）': '（', '」': '「', '』': '『', ']': '['}
			opens := map[rune]bool{'(': true, '（': true, '「': true, '『': true, '[': true}
			for _, u := range c.text() {
				var st []int
				bad := -1
				for i, r := range u.P.R {
					if opens[r] {
						st = append(st, i)
					} else if o, ok := pairs[r]; ok {
						if len(st) == 0 || u.P.R[st[len(st)-1]] != o {
							bad = i
							break
						}
						st = st[:len(st)-1]
					}
				}
				if bad < 0 && len(st) > 0 {
					bad = st[0]
				}
				if bad >= 0 {
					c.AddU(u, bad, "括弧の対応がとれていない", "")
				}
			}
		}})

	register(&Rule{ID: "quotes.style", Severity: Error, Kind: kMech, Source: srcTex,
		Desc: "引用符は ``…'' と書く（\" や “” は使わない）",
		Check: func(c *Ctx) {
			c.eachMatch(c.textAndBib(), re(`["“”]`), func(u *Unit, m Match) {
				r := c.rawAt(u, m.Start())
				if r != '"' && r != '“' && r != '”' {
					return
				}
				c.AddMatch(u, m, "引用符に「"+string(r)+"」を使っている", "``…'' と書く")
			})
		}})

	register(&Rule{ID: "dash.range", Severity: Warning, Kind: kMech, Source: srcTex,
		Desc: "範囲を表すハイフンは --（en dash）にする",
		Check: func(c *Ctx) {
			c.eachMatch(c.textAndBib(), re(`[0-9]+-[0-9]+`), func(u *Unit, m Match) {
				a, b := u.P.At(m.Start()-1), u.P.At(m.End())
				if isASCIIAlnum(a) || a == '.' || a == '-' || a == ':' || isDigit(b) || b == '-' || b == '.' && isDigit(u.P.At(m.End()+1)) {
					return
				}
				h := strings.IndexByte(m.Str(0), '-')
				if c.rawAt(u, m.Start()+h) != '-' {
					return
				}
				c.AddMatch(u, m, "範囲「"+m.Str(0)+"」がハイフン1本", strings.Replace(m.Str(0), "-", "--", 1))
			})
		}})

	register(&Rule{ID: "symbol.times", Severity: Warning, Kind: kMech, Source: srcTex,
		Desc: "掛け算・倍・サイズの × は $\\times$ で書く",
		Check: func(c *Ctx) {
			c.eachMatch(c.text(), re(`×|[0-9]\s*[xX]\s*[0-9]`), func(u *Unit, m Match) {
				s := m.Str(0)
				if s == "×" {
					off := u.Offset(m.Start())
					if c.D.T.R[off] != '×' {
						return
					}
				} else if strings.HasPrefix(strings.ToLower(s), "0x") {
					return
				}
				c.AddMatch(u, m, "「"+s+"」の × は $\\times$ で書く", `$\times$`)
			})
		}})

	register(&Rule{ID: "symbol.degree", Severity: Warning, Kind: kMech, Source: srcTex,
		Desc: "度は \\degree（gensymb），\\textdegree，$^{\\circ}$ で書く",
		Check: func(c *Ctx) {
			c.eachMatch(c.text(), re(`[°º˚]`), func(u *Unit, m Match) {
				r := c.rawAt(u, m.Start())
				if r != '°' && r != 'º' && r != '˚' {
					return
				}
				c.AddMatch(u, m, "度の記号を直接入力している", `\degree か $^{\circ}$`)
			})
		}})

	register(&Rule{ID: "url.bare", Severity: Warning, Kind: kMech, Source: srcTex,
		Desc: "URL は \\url{} で書く",
		Check: func(c *Ctx) {
			c.eachMatch(c.textAndBib(), re(`https?://[^\s]+`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "URL がそのまま書かれている", `\url{...}`)
			})
		}})

	units := `nm|μm|µm|um|mm|cm|km|m|ns|μs|µs|us|ms|s|min|Hz|kHz|MHz|GHz|mg|g|kg|mV|V|mA|mW|kW|W|kJ|J|N|kPa|Pa|dB|K|℃|°C|lx|cd|fps|px|deg|GB|MB|KB|TB|bit|bps|Mbps|Gbps`
	unitRe := re(`([0-9]+(?:\.[0-9]+)?)\s?(` + units + `)`)
	register(&Rule{ID: "units.siunitx", Severity: Warning, Kind: kMech, Source: srcBun,
		Desc: "数値と単位は siunitx の \\SI{20}{nm}（\\qty）で書く",
		Check: func(c *Ctx) {
			c.eachMatch(c.text(), unitRe, func(u *Unit, m Match) {
				if isASCIIAlnum(u.P.At(m.Start()-1)) || u.P.At(m.Start()-1) == '.' {
					return
				}
				n := u.P.At(m.End())
				if isASCIIAlpha(n) || n == 'µ' {
					return
				}
				if m.Str(2) == "s" && len(m.Str(1)) == 4 {
					return
				}
				off := u.Offset(m.Start())
				if c.D.T.R[off] == '\\' {
					return
				}
				c.AddMatch(u, m, "「"+m.Str(0)+"」は siunitx で書く", `\SI{`+m.Str(1)+`}{...}`)
			})
		}})

	register(&Rule{ID: "units.percent", Severity: Info, Kind: kMech, Source: srcBun,
		Desc: "パーセントも \\SI{20}{\\percent} などで統一する",
		Check: func(c *Ctx) {
			c.eachMatch(c.text(), re(`[0-9]\s?\\?%`), func(u *Unit, m Match) {
				c.AddMatch(u, m, "パーセント表記．siunitx を使うなら \\SI{..}{\\percent} にそろえる", "")
			})
		}})

	register(&Rule{ID: "stats.p-italic", Severity: Warning, Kind: kMech, Source: srcBun,
		Desc: "p 値の p はイタリック（$p$）にする",
		Check: func(c *Ctx) {
			c.eachMatch(c.text(), re(`(^|[^A-Za-z])p\s?(値|[<>=≦≧≤≥])`), func(u *Unit, m Match) {
				i := m.G[3]
				if c.rawAt(u, i) != 'p' {
					return
				}
				off := u.Offset(i)
				t := c.D.T.R
				if off > 0 && t[off-1] == '{' {
					return
				}
				c.AddU(u, i, "p 値の p が立体になっている", "$p$")
			})
		}})

	register(&Rule{ID: "stats.significance-p", Severity: Info, Kind: kHeur, Source: srcBun,
		Desc: "「有意」と書くときは検定名・p 値を添える",
		Check: func(c *Ctx) {
			for _, u := range c.body() {
				for _, s := range u.Sentences() {
					sent := u.P.Sub(s[0], s[1])
					if !strings.Contains(sent, "有意") || strings.Contains(sent, "有意水準") {
						continue
					}
					if re(`[Mp]\s*[<>=]|M|検定|p\s*値|F\s*\(|t\s*\(|χ`).MatchString(sent) {
						continue
					}
					i := s[0] + strings.Index(string(u.P.R[s[0]:s[1]]), "有意")
					_ = i
					c.AddU(u, s[0], "「有意」とあるが同じ文に検定や p 値がない", "検定名と $p$ 値を書く")
				}
			}
		}})

	register(&Rule{ID: "tex.cite-tilde", Severity: Warning, Kind: kMech, Source: srcTex,
		Desc: "\\cite の前は ~ でつなぐ（行頭で引用番号が泣き別れないように）",
		Check: func(c *Ctx) {
			t := c.D.T.R
			for _, ci := range c.D.Cites {
				p := ci.Start - 1
				if p < 0 {
					continue
				}
				r := t[p]
				if r == '~' || r == '(' || r == '[' || r == '{' || isCJK(r) || r == '\n' && p > 0 && isCJK(t[p-1]) {
					continue
				}
				if r == ' ' || r == '\n' || r == '\t' {
					c.Add(ci.Start, "\\cite の前が空白", clip(c.D.SourceLine(ci.Start), 80), "~\\cite{...}")
				}
			}
		}})

	register(&Rule{ID: "tex.cite-merge", Severity: Info, Kind: kMech, Source: srcRef,
		Desc: "連続する \\cite はひとつにまとめる（\\cite{a,b}）",
		Check: func(c *Ctx) {
			t := c.D.T.R
			for i := 0; i+1 < len(c.D.Cites); i++ {
				a, b := c.D.Cites[i], c.D.Cites[i+1]
				gap := strings.TrimSpace(strings.Trim(string(t[a.End:b.Start]), "~ ，,"))
				if gap == "" && b.Start-a.End < 4 {
					c.Add(b.Start, "\\cite が続いている", clip(c.D.SourceLine(b.Start), 80), `\cite{a,b}`)
				}
			}
		}})

	register(&Rule{ID: "tex.ref-tilde", Severity: Info, Kind: kMech, Source: srcTex,
		Desc: "図~\\ref{} のように番号の前は ~ でつなぐ（英語の Fig.~\\ref など）",
		Check: func(c *Ctx) {
			for _, m := range c.D.T.Find(re(`(Fig\.|Figure|Table|Tab\.|Eq\.|Section|Sec\.|Chapter|Ch\.)\s+\\(ref|eqref)\b`), c.D.BodyStart, c.D.BodyEnd) {
				c.Add(m.Start(), "英語の参照語と \\ref の間が空白", clip(c.D.SourceLine(m.Start()), 80), "Fig.~\\ref{...}")
			}
		}})

	register(&Rule{ID: "tex.etal-tilde", Severity: Warning, Kind: kMech, Source: srcTex,
		Desc: "et al. の後は ~ にする（et al.~）",
		Check: func(c *Ctx) {
			for _, m := range c.D.T.Find(re(`et al\.([ \t\n]+)`), c.D.BodyStart, c.D.BodyEnd) {
				c.Add(m.Start(), "et al. の後が普通の空白（文末扱いで間が空く）", clip(c.D.SourceLine(m.Start()), 80), "et al.~")
			}
		}})

	register(&Rule{ID: "tex.linebreak-in-text", Severity: Warning, Kind: kMech, Source: srcGen,
		Desc: "本文の段落中で \\\\ や \\newline による強制改行をしない",
		Check: func(c *Ctx) {
			for _, u := range c.D.Paragraphs("main", "appendix", "abstract") {
				for _, m := range c.D.T.Find(re(`\\\\|\\newline\b`), u.Start, u.End) {
					if inSpans(m.Start(), c.D.nonpara) {
						continue
					}
					c.Add(m.Start(), "段落の途中で強制改行している", clip(c.D.SourceLine(m.Start()), 80), "空行で段落を分けるか，改行を消す")
				}
			}
		}})

	register(&Rule{ID: "tex.manual-space", Severity: Info, Kind: kMech, Source: srcGen,
		Desc: "本文中の \\vspace・\\hspace・\\newpage などの手動調整は最後に回す",
		Check: func(c *Ctx) {
			for _, m := range c.D.T.Find(re(`\\(vspace|hspace|vskip|hskip)\*?\s*\{\s*-`), c.D.BodyStart, c.D.BodyEnd) {
				c.Add(m.Start(), "負の空白で詰めている．提出前の体裁調整以外では使わない", clip(c.D.SourceLine(m.Start()), 80), "")
			}
		}})

	register(&Rule{ID: "tex.package-missing", Severity: Error, Kind: kMech, Source: srcTex,
		Desc: "使っているコマンドのパッケージが読み込まれている",
		Check: func(c *Ctx) {
			if !c.D.HasPreamble {
				return
			}
			has := func(ps ...string) bool {
				for _, p := range ps {
					if _, ok := c.D.Packages[p]; ok {
						return true
					}
				}
				return false
			}
			checks := []struct {
				re   string
				pkgs []string
				name string
			}{
				{`\\(SI|qty|num|unit|si|ang|SIrange|qtyrange)\s*\{`, []string{"siunitx"}, "siunitx"},
				{`\\url\s*\{`, []string{"url", "hyperref", "xurl"}, "url（または hyperref）"},
				{`\\degree\b`, []string{"gensymb"}, "gensymb"},
				{`\\(toprule|midrule|bottomrule|cmidrule)\b`, []string{"booktabs"}, "booktabs"},
				{`\\includegraphics`, []string{"graphicx", "graphics"}, "graphicx"},
				{`\\(cref|Cref)\s*\{`, []string{"cleveref"}, "cleveref"},
				{`\\(autoref)\s*\{`, []string{"hyperref"}, "hyperref"},
				{`\\(textcolor|color)\s*\{`, []string{"xcolor", "color"}, "xcolor"},
				{`\\begin\s*\{subfigure\}`, []string{"subcaption", "subfig"}, "subcaption"},
				{`\\(citep|citet)\s*\{`, []string{"natbib"}, "natbib"},
			}
			for _, k := range checks {
				ms := c.D.T.Find(re(k.re), c.D.BodyStart, c.D.BodyEnd)
				if len(ms) > 0 && !has(k.pkgs...) {
					c.Add(ms[0].Start(), "パッケージ "+k.name+" が読み込まれていない（クラスが読み込む場合は無視）", clip(c.D.SourceLine(ms[0].Start()), 80), `\usepackage{`+k.pkgs[0]+`}`, Warning)
				}
			}
		}})
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

func toHalf(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '！' && r <= '～' {
			b.WriteRune(r - 0xFEE0)
		} else if r == '　' {
			b.WriteRune(' ')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
