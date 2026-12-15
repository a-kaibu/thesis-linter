package lint

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// 図・表・数式のルール。

func (f *Float) label() string {
	if len(f.Labels) == 0 {
		return ""
	}
	return f.Labels[0].Key
}

func (f *Float) kindJa() string {
	if f.Kind == "table" {
		return "表"
	}
	return "図"
}

func (f *Float) labelPrefix() string {
	if f.Kind == "table" {
		return "tab"
	}
	return "fig"
}

func (c *Ctx) floatCtx(f *Float) string {
	if len(f.Captions) > 0 {
		return clip(f.Captions[0].Plain(), 60)
	}
	return clip(c.D.SourceLine(f.Env.Begin), 60)
}

func init() {
	register(&Rule{ID: "float.placement", Severity: Warning, Kind: kMech, Source: srcFig + "," + srcTab,
		Desc: "図表の配置指定は [t]（ページ上部）にする",
		Check: func(c *Ctx) {
			allowed := setOf(c.Strings("allowed", []string{"t", "tp", "p", "tb"})...)
			for _, f := range c.D.Floats {
				if f.Env.Name == "wrapfigure" || f.Env.Name == "wraptable" {
					continue
				}
				if f.Placement == nil {
					c.Add(f.Env.Begin, f.kindJa()+"に配置指定がない", c.floatCtx(f), `\begin{`+f.Env.Name+`}[t]`)
					continue
				}
				p := *f.Placement
				if strings.ContainsAny(p, "hH!") || !allowed[p] {
					c.Add(f.Env.Begin, f.kindJa()+"の配置指定が ["+p+"]", c.floatCtx(f), "[t]")
				}
			}
		}})

	register(&Rule{ID: "float.caption-position", Severity: Error, Kind: kMech, Source: srcFig + "," + srcTab,
		Desc: "図のキャプションは図の下，表のキャプションは表の上に置く",
		Check: func(c *Ctx) {
			for _, f := range c.D.Floats {
				if len(f.Captions) == 0 {
					c.Add(f.Env.Begin, f.kindJa()+"にキャプションがない", c.floatCtx(f), `\caption{...}`)
					continue
				}
				cap := f.CapOffs[len(f.CapOffs)-1]
				if f.Kind == "figure" && len(f.Graphics) > 0 {
					lastG := f.Graphics[len(f.Graphics)-1].Off
					if cap < lastG && !hasSubfloats(c.D, f) {
						c.Add(cap, "図のキャプションが図より上にある", c.floatCtx(f), "\\includegraphics の後に \\caption を置く")
					}
				}
				if f.Kind == "table" && len(f.Tabulars) > 0 {
					if f.CapOffs[0] > f.Tabulars[0].Begin {
						c.Add(f.CapOffs[0], "表のキャプションが表より下にある", c.floatCtx(f), "tabular の前に \\caption を置く")
					}
				}
			}
		}})

	register(&Rule{ID: "float.label-order", Severity: Error, Kind: kMech, Source: srcTex,
		Desc: "\\label は \\caption の後に書く（前だと番号がずれる）",
		Check: func(c *Ctx) {
			for _, f := range c.D.Floats {
				if len(f.Captions) == 0 {
					continue
				}
				for _, l := range f.Labels {
					if l.Off < f.CapOffs[0] && !hasSubfloats(c.D, f) {
						c.Add(l.Off, "\\label{"+l.Key+"} が \\caption より前にある", c.floatCtx(f), "\\caption の後（中でも可）に移す")
					}
				}
			}
		}})

	register(&Rule{ID: "float.unreferenced", Severity: Error, Kind: kMech, Source: srcBun,
		Desc: "すべての図表を本文中で参照する",
		Check: func(c *Ctx) {
			for _, f := range c.D.Floats {
				if f.label() == "" {
					c.Add(f.Env.Begin, f.kindJa()+"に \\label がない（本文から参照できない）", c.floatCtx(f), `\label{`+f.labelPrefix()+`:...}`, Warning)
					continue
				}
				refd := false
				for _, l := range f.Labels {
					if len(c.D.Refs[l.Key]) > 0 {
						refd = true
					}
				}
				if !refd {
					c.Add(f.Env.Begin, f.kindJa()+"「"+f.label()+"」が本文で参照されていない", c.floatCtx(f), `図~\ref{`+f.label()+`}`)
				}
			}
		}})

	register(&Rule{ID: "float.ref-after", Severity: Warning, Kind: kMech, Source: srcFig + "," + srcYou,
		Desc: "図表は本文で最初に参照した後に置く",
		Check: func(c *Ctx) {
			for _, f := range c.D.Floats {
				first := -1
				for _, l := range f.Labels {
					for _, r := range c.D.Refs[l.Key] {
						if first < 0 || r < first {
							first = r
						}
					}
				}
				if first > f.Env.End {
					c.Add(f.Env.Begin, f.kindJa()+"「"+f.label()+"」が最初の参照より前に置かれている", c.floatCtx(f), "参照する段落の後に置く")
				}
			}
		}})

	register(&Rule{ID: "float.ref-distance", Severity: Info, Kind: kHeur, Source: srcYou,
		Desc: "図表は参照箇所の近くに置く",
		Check: func(c *Ctx) {
			for _, f := range c.D.Floats {
				for _, l := range f.Labels {
					rs := c.D.Refs[l.Key]
					if len(rs) == 0 {
						continue
					}
					if f.Env.Begin-rs[0] > 4000 {
						c.Add(f.Env.Begin, f.kindJa()+"「"+l.Key+"」が最初の参照からかなり離れている", c.floatCtx(f), "参照段落の直後に置く")
					}
				}
			}
		}})

	register(&Rule{ID: "float.raster", Severity: Info, Kind: kMech, Source: srcFig,
		Desc: "グラフや図はできるだけベクタ画像（PDF/EPS/SVG）にする",
		Check: func(c *Ctx) {
			for _, f := range c.D.Floats {
				for _, g := range f.Graphics {
					ext := strings.ToLower(filepath.Ext(g.File))
					if ext == "" {
						ext = findExt(c.D.Root, g.File)
					}
					if ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".bmp" || ext == ".gif" {
						c.Add(g.Off, "ラスタ画像「"+g.File+"」．グラフ・図ならベクタ形式にする（写真は可）", c.floatCtx(f), ".pdf")
					}
				}
			}
		}})

	register(&Rule{ID: "float.graphic-missing", Severity: Error, Kind: kMech, Source: srcFig,
		Desc: "\\includegraphics のファイルが存在する",
		Check: func(c *Ctx) {
			for _, f := range c.D.Floats {
				for _, g := range f.Graphics {
					if g.File == "" || strings.ContainsAny(g.File, "#\\") {
						continue
					}
					if findExt(c.D.Root, g.File) == "" && !fileExists(filepath.Join(c.D.Root, g.File)) {
						c.Add(g.Off, "画像ファイル「"+g.File+"」が見つからない", c.floatCtx(f), "", Warning)
					}
				}
			}
		}})

	widthRe := regexp.MustCompile(`width\s*=\s*([0-9.]*)\s*\\(linewidth|textwidth|columnwidth|hsize)`)
	absRe := regexp.MustCompile(`width\s*=\s*([0-9.]+)\s*(cm|mm|in|pt)`)
	register(&Rule{ID: "float.width", Severity: Warning, Kind: kMech, Source: srcFig + "," + srcTab,
		Desc: "図表の幅を本文の幅より大きくしない",
		Check: func(c *Ctx) {
			maxcm := c.Float("max_cm", 16)
			for _, f := range c.D.Floats {
				for _, g := range f.Graphics {
					if m := widthRe.FindStringSubmatch(g.Opt); m != nil && m[1] != "" {
						if v, _ := strconv.ParseFloat(m[1], 64); v > 1.0 {
							c.Add(g.Off, "図の幅が本文の幅の"+m[1]+"倍", c.floatCtx(f), `width=\linewidth`, Error)
						}
					}
					if m := absRe.FindStringSubmatch(g.Opt); m != nil {
						v, _ := strconv.ParseFloat(m[1], 64)
						cm := map[string]float64{"cm": 1, "mm": 0.1, "in": 2.54, "pt": 0.0351}[m[2]] * v
						if cm > maxcm {
							c.Add(g.Off, "図の幅が "+m[1]+m[2]+"（本文幅を超える可能性）", c.floatCtx(f), `width=\linewidth`)
						}
					}
				}
				if len(c.D.T.Find(re(`\\resizebox\s*\{\s*\\(?:linewidth|textwidth)`), f.Env.CStart, f.Env.CEnd)) > 0 && f.Kind == "table" {
					c.Add(f.Env.Begin, "表を \\resizebox で縮めている．文字が小さくなりすぎないか確認", c.floatCtx(f), "列を減らす・略記する", Info)
				}
			}
		}})

	register(&Rule{ID: "float.caption-length", Severity: Info, Kind: kHeur, Source: srcFig + "," + srcYou,
		Desc: "キャプションだけで図表の内容がわかるようにする",
		Check: func(c *Ctx) {
			for _, f := range c.D.Floats {
				for _, u := range f.Captions {
					if countNonSpace(u.Plain()) < 8 {
						c.AddU(u, 0, "キャプションが短い「"+u.Plain()+"」", "何を示す図表か，条件や記号の意味まで書く")
					}
				}
			}
		}})

	register(&Rule{ID: "table.vrules", Severity: Error, Kind: kMech, Source: srcTab,
		Desc: "表の左右の端に縦線を引かない",
		Check: func(c *Ctx) {
			t := c.D.T.R
			for _, f := range c.D.Floats {
				for _, tb := range f.Tabulars {
					k := tb.CStart
					nopt, nreq := 1, 1
					if tb.Name == "tabular*" || tb.Name == "tabularx" || tb.Name == "tabulary" {
						nreq = 2
					}
					args, _ := readArgs(t, k, tb.CEnd, nopt, nreq)
					req := reqArgs(args)
					if len(req) == 0 {
						continue
					}
					spec := strings.TrimSpace(string(t[req[len(req)-1].CS:req[len(req)-1].CE]))
					if strings.HasPrefix(spec, "|") || strings.HasSuffix(spec, "|") {
						c.Add(tb.Begin, "表の列指定「"+spec+"」で端に縦線がある", c.floatCtx(f), strings.Trim(spec, "|"))
					} else if strings.Contains(spec, "|") {
						c.Add(tb.Begin, "表に縦線がある「"+spec+"」．縦線は基本的に使わない", c.floatCtx(f), "", Info)
					}
				}
			}
		}})

	register(&Rule{ID: "table.hlines", Severity: Warning, Kind: kMech, Source: srcTab,
		Desc: "表の罫線：上は二重線，見出しの下に一本，行の間は引かない，下に一本",
		Check: func(c *Ctx) {
			t := c.D.T.R
			ruleRe := re(`\\(hline|toprule|midrule|bottomrule|cline|cmidrule|specialrule)\b|\\\\`)
			for _, f := range c.D.Floats {
				for _, tb := range f.Tabulars {
					// 行区切り \\ と罫線の並びを取り出す
					var seq []string
					for _, m := range c.D.T.Find(ruleRe, tb.CStart, tb.CEnd) {
						name := m.Str(1)
						if name == "" {
							name = "row"
						}
						seq = append(seq, name)
					}
					_ = t
					rows := 0
					for _, s := range seq {
						if s == "row" {
							rows++
						}
					}
					if rows < 2 {
						continue
					}
					// 先頭の罫線
					top := 0
					for _, s := range seq {
						if s == "row" {
							break
						}
						if s == "hline" {
							top++
						} else if s == "toprule" {
							top += 2
						}
					}
					var probs []string
					if top < 2 {
						probs = append(probs, "上端が二重線でない")
					}
					// 見出し行の後
					i := 0
					for i < len(seq) && seq[i] != "row" {
						i++
					}
					after := 0
					j := i + 1
					for j < len(seq) && seq[j] != "row" {
						if seq[j] == "hline" || seq[j] == "midrule" {
							after++
						}
						j++
					}
					if after == 0 {
						probs = append(probs, "見出し行の下に線がない")
					}
					// 中間の行の間
					between := 0
					lastRow := -1
					for k := len(seq) - 1; k >= 0; k-- {
						if seq[k] == "row" {
							lastRow = k
							break
						}
					}
					rowIdx := 0
					for k := j; k < lastRow; k++ {
						if seq[k] == "row" {
							rowIdx++
						} else if (seq[k] == "hline" || seq[k] == "midrule" || seq[k] == "cline" || seq[k] == "cmidrule") && rowIdx >= 0 {
							between++
						}
					}
					if between > 0 {
						probs = append(probs, "データ行の間に線がある")
					}
					bottom := 0
					for k := lastRow + 1; k < len(seq); k++ {
						if seq[k] == "hline" || seq[k] == "bottomrule" {
							bottom++
						}
					}
					if bottom != 1 {
						if bottom == 0 {
							probs = append(probs, "下端に線がない")
						} else {
							probs = append(probs, "下端が一本線でない")
						}
					}
					if len(probs) > 0 {
						c.Add(tb.Begin, "表の罫線："+strings.Join(probs, "，"), c.floatCtx(f), "\\hline\\hline 見出し \\\\ \\hline データ … \\\\ \\hline")
					}
				}
			}
		}})

	register(&Rule{ID: "ref.undefined-label", Severity: Error, Kind: kMech, Source: srcTex,
		Desc: "\\ref の参照先ラベルが存在する",
		Check: func(c *Ctx) {
			for k, offs := range c.D.Refs {
				if _, ok := c.D.Labels[k]; !ok && k != "" {
					c.Add(offs[0], "参照先のラベル「"+k+"」がない", clip(c.D.SourceLine(offs[0]), 80), "")
				}
			}
		}})

	register(&Rule{ID: "ref.duplicate-label", Severity: Error, Kind: kMech, Source: srcTex,
		Desc: "同じラベルを2回定義しない",
		Check: func(c *Ctx) {
			seen := map[string]bool{}
			for _, m := range c.D.T.Find(labelRe, c.D.BodyStart, c.D.BodyEnd) {
				k := strings.TrimSpace(m.Str(1))
				if seen[k] {
					c.Add(m.Start(), "ラベル「"+k+"」が重複している", clip(c.D.SourceLine(m.Start()), 80), "")
				}
				seen[k] = true
			}
		}})

	register(&Rule{ID: "ref.word-before", Severity: Info, Kind: kMech, Source: srcTex,
		Desc: "\\ref の前に「図」「表」「式」「章」「節」などを付ける",
		Check: func(c *Ctx) {
			t := c.D.T.R
			for k, offs := range c.D.Refs {
				for _, o := range offs {
					if !strings.HasPrefix(string(t[o:min(o+5, len(t))]), "\\ref") {
						continue
					}
					p := o - 1
					for p >= 0 && (t[p] == '~' || t[p] == ' ') {
						p--
					}
					if p < 0 {
						continue
					}
					r := t[p]
					if strings.ContainsRune("図表式章節項付録.", r) || isASCIIAlpha(r) || r == '(' || r == '{' {
						continue
					}
					c.Add(o, "\\ref{"+k+"} の前に「図」などの語がない", clip(c.D.SourceLine(o), 80), "図~\\ref{...}")
				}
			}
		}})

	register(&Rule{ID: "math.variable-explained", Severity: Info, Kind: kHeur, Source: srcBun,
		Desc: "数式の後で変数の意味を説明する（「ここで，x は〜」）",
		Check: func(c *Ctx) {
			t := c.D.T.R
			for _, e := range c.D.Envs {
				if !mathEnvs[e.Name] || e.Begin < c.D.BodyStart || (e.Parent != nil && mathEnvs[e.Parent.Name]) {
					continue
				}
				end := min(e.End+400, len(t))
				p, _ := toPlain(t, e.End, end, nil)
				before, _ := toPlain(t, max(e.Begin-300, 0), e.Begin, nil)
				s := string(p)
				if !re(`ここで|ただし|但し|はそれぞれ|を表す|を示す|は.{0,15}である|とする|を意味`).MatchString(s) && !re(`ここで|ただし|を表す|を用いて|とすると`).MatchString(string(before)) {
					c.Add(e.Begin, "数式の後に変数の説明が見当たらない", clip(c.D.SourceLine(e.Begin), 60), "「ここで，x は〜を表す」")
				}
			}
		}})

	register(&Rule{ID: "math.unreferenced", Severity: Info, Kind: kMech, Source: srcBun,
		Desc: "番号付きの数式は本文で参照する（参照しないなら番号を消す）",
		Check: func(c *Ctx) {
			for _, e := range c.D.Envs {
				if e.Name != "equation" && e.Name != "align" && e.Name != "gather" {
					continue
				}
				ls := c.D.T.Find(labelRe, e.CStart, e.CEnd)
				if len(ls) == 0 {
					continue
				}
				k := strings.TrimSpace(ls[0].Str(1))
				if len(c.D.Refs[k]) == 0 {
					c.Add(e.Begin, "数式「"+k+"」が参照されていない", clip(c.D.SourceLine(e.Begin), 60), "参照するか equation* にする")
				}
			}
		}})
}

func hasSubfloats(d *Doc, f *Float) bool {
	for _, e := range d.Envs {
		if (e.Name == "subfigure" || e.Name == "subtable" || e.Name == "minipage") && f.Env.CStart <= e.Begin && e.Begin < f.Env.CEnd {
			return true
		}
	}
	return false
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func findExt(root, name string) string {
	for _, e := range []string{".pdf", ".eps", ".svg", ".png", ".jpg", ".jpeg"} {
		if fileExists(filepath.Join(root, name+e)) {
			return e
		}
	}
	if fileExists(filepath.Join(root, name)) {
		return strings.ToLower(filepath.Ext(name))
	}
	return ""
}
