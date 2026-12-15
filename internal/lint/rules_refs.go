package lint

import (
	"regexp"
	"sort"
	"strings"
)

// 参考文献のルール（BibTeX と thebibliography の両方）。

func (c *Ctx) bibAdd(e *BibEntry, msg, fix string, sev ...Severity) {
	c.AddAt(e.File, e.Line, msg, "@"+e.Type+"{"+e.Key+"}", fix, sev...)
}

func cleanBib(s string) string {
	s = strings.NewReplacer("{", "", "}", "", "\\&", "&", "~", " ", "\n", " ").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func splitAuthors(s string) []string {
	var out []string
	for _, a := range regexp.MustCompile(`\s+and\s+`).Split(cleanBib(s), -1) {
		if a = strings.TrimSpace(a); a != "" && a != "others" {
			out = append(out, a)
		}
	}
	return out
}

// authorStyle: "initial"（N. Yamada / Yamada, N.）か "full"（Naoki Yamada）か "ja"（日本語）
func authorStyle(a string) string {
	for _, r := range a {
		if isJA(r) {
			return "ja"
		}
	}
	if regexp.MustCompile(`(^|[\s,])[A-Z]\.`).MatchString(a) {
		return "initial"
	}
	return "full"
}

func init() {
	register(&Rule{ID: "cite.undefined-key", Severity: Error, Kind: kMech, Source: srcRef,
		Desc: "\\cite のキーが文献リストにある",
		Check: func(c *Ctx) {
			if len(c.D.BibFiles) == 0 && len(c.D.BibItems) == 0 {
				return
			}
			known := map[string]bool{}
			for k := range c.D.Bib {
				known[k] = true
			}
			for _, b := range c.D.BibItems {
				known[b.Key] = true
			}
			for _, ci := range c.D.Cites {
				for _, k := range ci.Keys {
					if !known[k] && k != "*" {
						c.Add(ci.Start, "文献キー「"+k+"」が見つからない", clip(c.D.SourceLine(ci.Start), 80), "")
					}
				}
			}
		}})

	register(&Rule{ID: "cite.bib-missing", Severity: Error, Kind: kMech, Source: srcRef,
		Desc: "\\bibliography で指定した .bib ファイルが存在する",
		Check: func(c *Ctx) {
			for _, f := range c.D.BibMissing {
				ms := c.D.T.FindAll(re(`\\(bibliography|addbibresource)`))
				off := 0
				if len(ms) > 0 {
					off = ms[0].Start()
				}
				c.Add(off, "文献ファイル「"+f+"」が見つからない", "", "")
			}
			for _, m := range c.D.Missing {
				c.Add(0, "\\input のファイルが見つからない: "+m, "", "", Warning)
			}
		}})

	register(&Rule{ID: "cite.uncited", Severity: Warning, Kind: kMech, Source: srcRef,
		Desc: "文献リストの項目はすべて本文で引用する",
		Check: func(c *Ctx) {
			cited := setOf(c.D.CitedKeys...)
			for _, b := range c.D.BibItems {
				if !cited[b.Key] {
					c.Add(b.Off, "文献「"+b.Key+"」が本文で引用されていない", clip(b.Unit.Plain(), 60), "")
				}
			}
			if len(c.D.T.FindAll(re(`\\nocite\s*\{\s*\*\s*\}`))) > 0 {
				c.Add(c.D.T.FindAll(re(`\\nocite`))[0].Start(), "\\nocite{*} で引用していない文献まで載せている", "", "削除する")
			}
		}})

	register(&Rule{ID: "cite.count", Severity: Warning, Kind: kMech, Source: "分量",
		Desc: "引用文献数の目安（既定 50 件）",
		Check: func(c *Ctx) {
			target := c.Cfg.Targets.Citations
			n := len(c.D.CitedKeys)
			if target > 0 && n < target && (len(c.D.BibFiles) > 0 || len(c.D.BibItems) > 0) {
				c.Add(c.D.BodyStart, "引用している文献が"+itoa(n)+"件（目安 "+itoa(target)+" 件）", "", "")
			}
		}})

	register(&Rule{ID: "cite.sort", Severity: Info, Kind: kMech, Source: srcRef,
		Desc: "複数文献の引用は [3, 5, 8] と昇順に並べる（cite パッケージや natbib の sort）",
		Check: func(c *Ctx) {
			multi := false
			for _, ci := range c.D.Cites {
				if len(ci.Keys) > 1 {
					multi = true
					break
				}
			}
			if !multi {
				return
			}
			if _, ok := c.D.Packages["cite"]; ok {
				return
			}
			if o, ok := c.D.Packages["natbib"]; ok && strings.Contains(o, "sort") {
				return
			}
			if o, ok := c.D.Packages["biblatex"]; ok && strings.Contains(o, "sort") || ok && !strings.Contains(o, "sorting=none") {
				return
			}
			c.Add(c.D.BodyStart, "複数の文献をまとめて引用しているが，番号を並べ替える設定がない", "", `\usepackage{cite}`)
		}})

	register(&Rule{ID: "bib.author-format", Severity: Warning, Kind: kMech, Source: srcRef,
		Desc: "著者名の書き方（イニシャル／フルネーム）をそろえる",
		Check: func(c *Ctx) {
			count := map[string][]*BibEntry{}
			for _, k := range c.D.BibOrder {
				e := c.D.Bib[k]
				as := splitAuthors(e.Fields["author"])
				if len(as) == 0 {
					continue
				}
				st := authorStyle(as[0])
				if st == "ja" {
					continue
				}
				count[st] = append(count[st], e)
			}
			if len(count["initial"]) > 0 && len(count["full"]) > 0 {
				minor := count["initial"]
				major := "フルネーム"
				if len(minor) > len(count["full"]) {
					minor, major = count["full"], "イニシャル"
				}
				for _, e := range minor {
					c.bibAdd(e, "著者名の書き方が他の文献（多数派: "+major+"）とそろっていない", major+"にそろえる")
				}
			}
			// .bib に書いた名前は文献スタイルが整形するので，イニシャル化されるスタイルなら info に留める
		}})

	register(&Rule{ID: "bib.proc-prefix", Severity: Warning, Kind: kMech, Source: srcRef,
		Desc: "会議録の表記（Proc. of / Proceedings of / In Proc.）をそろえる",
		Check: func(c *Ctx) {
			r := re(`(?i)^\s*(in\s+)?(proc\.|proceedings)(\s+of)?`)
			kinds := map[string][]*BibEntry{}
			for _, k := range c.D.BibOrder {
				e := c.D.Bib[k]
				bt := cleanBib(e.Fields["booktitle"])
				if m := r.FindStringSubmatch(bt); m != nil {
					form := strings.TrimSpace(m[0])
					kinds[strings.ToLower(form)] = append(kinds[strings.ToLower(form)], e)
				}
			}
			if len(kinds) < 2 {
				return
			}
			var forms []string
			for f := range kinds {
				forms = append(forms, f)
			}
			sort.Slice(forms, func(i, j int) bool { return len(kinds[forms[i]]) > len(kinds[forms[j]]) })
			for _, f := range forms[1:] {
				for _, e := range kinds[f] {
					c.bibAdd(e, "会議録の書き出し「"+f+"」が多数派「"+forms[0]+"」とそろっていない", forms[0])
				}
			}
		}})

	register(&Rule{ID: "bib.venue-abbrev", Severity: Info, Kind: kHeur, Source: srcRef,
		Desc: "会議名・論文誌名の略記と正式名称をそろえる",
		Check: func(c *Ctx) {
			var abbr, full []*BibEntry
			for _, k := range c.D.BibOrder {
				e := c.D.Bib[k]
				v := cleanBib(e.Fields["booktitle"] + e.Fields["journal"])
				if v == "" || re(`[ぁ-んァ-ヴ一-龥]`).MatchString(v) {
					continue
				}
				if re(`\b[A-Z][a-z]{0,5}\.\s`).MatchString(v) || re(`^[A-Z]{2,}\s*'?[0-9]{2,4}$`).MatchString(v) {
					abbr = append(abbr, e)
				} else if len(strings.Fields(v)) >= 4 {
					full = append(full, e)
				}
			}
			if len(abbr) > 0 && len(full) > 0 {
				minor := abbr
				if len(abbr) > len(full) {
					minor = full
				}
				for _, e := range minor {
					c.bibAdd(e, "会議名・論文誌名の略記／正式名称が他とそろっていない", "")
				}
			}
		}})

	register(&Rule{ID: "bib.venue-own-abbrev", Severity: Info, Kind: kHeur, Source: srcRef,
		Desc: "会議の略称はその会議自身の表記（ISWC '20 か ISWC2020 か）に合わせ，文献間でそろえる",
		Check: func(c *Ctx) {
			r := re(`\b([A-Z]{2,})\s*('[0-9]{2}|[0-9]{4})\b`)
			styles := map[string][]*BibEntry{}
			for _, k := range c.D.BibOrder {
				e := c.D.Bib[k]
				v := cleanBib(e.Fields["booktitle"] + " " + e.Fields["series"])
				if m := r.FindStringSubmatch(v); m != nil {
					st := "2020"
					if strings.HasPrefix(m[2], "'") {
						st = "'20"
					}
					styles[st] = append(styles[st], e)
				}
			}
			if len(styles) == 2 {
				minor := styles["'20"]
				if len(minor) > len(styles["2020"]) {
					minor = styles["2020"]
				}
				for _, e := range minor {
					c.bibAdd(e, "会議略称の年の書き方（'20／2020）が他の文献とそろっていない", "")
				}
			}
		}})

	small := setOf("a", "an", "the", "and", "but", "or", "nor", "for", "of", "on", "in", "at", "to", "by", "with", "from", "into", "via", "vs", "as", "per", "over", "onto", "upon")
	register(&Rule{ID: "bib.title-case", Severity: Warning, Kind: kHeur, Source: srcRef,
		Desc: "英語の論文題目は各単語の頭を大文字にする（スタイルが小文字化する場合は {} で保護）",
		Check: func(c *Ctx) {
			for _, k := range c.D.BibOrder {
				e := c.D.Bib[k]
				raw := e.Fields["title"]
				t := cleanBib(raw)
				if t == "" || re(`[ぁ-んァ-ヴ一-龥]`).MatchString(t) {
					continue
				}
				words := strings.Fields(t)
				var lower []string
				for i, w := range words {
					w2 := strings.Trim(w, ":,.;()\"'")
					if i == 0 || len(w2) < 4 || small[strings.ToLower(w2)] {
						continue
					}
					if r := []rune(w2)[0]; r >= 'a' && r <= 'z' && !strings.ContainsAny(w2, "0123456789") {
						lower = append(lower, w2)
					}
				}
				if len(lower) >= 2 {
					c.bibAdd(e, "題目が Title Case になっていない（"+strings.Join(lower[:min(3, len(lower))], ", ")+" など）", "各単語の頭を大文字に")
				}
				// 略語の保護
				if strings.Count(raw, "{") <= 0 || !strings.HasPrefix(strings.TrimSpace(raw), "{") {
					for _, w := range words {
						w2 := strings.Trim(w, ":,.;()")
						if re(`^[A-Z][A-Za-z]*[A-Z]`).MatchString(w2) && !strings.Contains(raw, "{"+w2+"}") {
							c.bibAdd(e, "題目の「"+w2+"」が {} で保護されていない（スタイルによって小文字になる）", "{"+w2+"}", Info)
							break
						}
					}
				}
			}
		}})

	register(&Rule{ID: "bib.duplicate", Severity: Warning, Kind: kMech, Source: srcRef,
		Desc: "同じ文献を2回登録しない",
		Check: func(c *Ctx) {
			seen := map[string]*BibEntry{}
			for _, k := range c.D.BibOrder {
				e := c.D.Bib[k]
				t := strings.ToLower(re(`[^A-Za-z0-9ぁ-んァ-ヴ一-龥]`).ReplaceAllString(cleanBib(e.Fields["title"]), ""))
				if len(t) < 10 {
					continue
				}
				if p, ok := seen[t]; ok {
					c.bibAdd(e, "「"+p.Key+"」と同じ題目の文献", "新しく完全な版をひとつだけ残す")
				} else {
					seen[t] = e
				}
			}
		}})

	register(&Rule{ID: "bib.arxiv-only", Severity: Info, Kind: kHeur, Source: srcRef,
		Desc: "arXiv の版より，採録された新しく完全な版を引用する",
		Check: func(c *Ctx) {
			for _, k := range c.D.BibOrder {
				e := c.D.Bib[k]
				all := strings.ToLower(e.Fields["journal"] + e.Fields["booktitle"] + e.Fields["eprint"] + e.Fields["archiveprefix"] + e.Fields["publisher"] + e.Fields["howpublished"] + e.Fields["url"])
				if strings.Contains(all, "arxiv") || strings.Contains(all, "corr") {
					c.bibAdd(e, "arXiv の文献．会議や論文誌に採録された版がないか確認", "")
				}
			}
		}})

	register(&Rule{ID: "bib.missing-fields", Severity: Warning, Kind: kMech, Source: srcRef,
		Desc: "文献に必要な項目（著者・題目・会議名/誌名・年・ページ）がある",
		Check: func(c *Ctx) {
			need := map[string][]string{
				"article":       {"author", "title", "journal", "year", "volume", "pages"},
				"inproceedings": {"author", "title", "booktitle", "year", "pages"},
				"conference":    {"author", "title", "booktitle", "year", "pages"},
				"book":          {"title", "publisher", "year"},
				"phdthesis":     {"author", "title", "school", "year"},
				"mastersthesis": {"author", "title", "school", "year"},
				"misc":          {"title"},
				"online":        {"title", "url"},
			}
			for _, k := range c.D.BibOrder {
				e := c.D.Bib[k]
				fs, ok := need[e.Type]
				if !ok {
					continue
				}
				var miss []string
				for _, f := range fs {
					if strings.TrimSpace(e.Fields[f]) == "" && !(f == "pages" && e.Fields["articleno"] != "") && !(f == "year" && e.Fields["date"] != "") && !(f == "author" && e.Fields["editor"] != "") {
						miss = append(miss, f)
					}
				}
				if len(miss) > 0 {
					sev := c.Sev()
					if len(miss) == 1 && (miss[0] == "pages" || miss[0] == "volume") {
						sev = Info
					}
					c.bibAdd(e, "項目が足りない: "+strings.Join(miss, ", "), "", sev)
				}
				if (e.Type == "misc" || e.Type == "online") && e.Fields["url"] != "" && e.Fields["urldate"] == "" && !strings.Contains(e.Fields["note"], "閲覧") && !strings.Contains(strings.ToLower(e.Fields["note"]), "access") {
					c.bibAdd(e, "Web の文献に閲覧日がない", "note = {(2026年12月15日閲覧)} など", Info)
				}
			}
		}})

	register(&Rule{ID: "bib.pages-format", Severity: Warning, Kind: kMech, Source: srcRef + "," + srcTex,
		Desc: "ページ範囲は 1--10 と書く（.bib では -- にする）",
		Check: func(c *Ctx) {
			for _, k := range c.D.BibOrder {
				e := c.D.Bib[k]
				p := e.Fields["pages"]
				if re(`^\s*[0-9]+\s*[-–—~〜]\s*[0-9]+\s*$`).MatchString(p) && !strings.Contains(p, "--") {
					c.bibAdd(e, "ページ範囲「"+p+"」", strings.Join(re(`[-–—~〜]+`).Split(strings.TrimSpace(p), 2), "--"))
				}
			}
		}})

	// ---- thebibliography を手書きしている場合
	register(&Rule{ID: "bibitem.consistency", Severity: Warning, Kind: kMech, Source: srcRef,
		Desc: "手書きの文献リスト：年の書き方・pp./p.・著者の and・Proc. の表記をそろえる",
		Check: func(c *Ctx) {
			items := c.D.BibItems
			if len(items) == 0 {
				return
			}
			type pat struct {
				name string
				re   *regexp.Regexp
			}
			groups := [][]pat{
				{{", 2020.", re(`,\s*(19|20)[0-9]{2}[a-z]?\s*\.?\s*$`)}, {"(2020).", re(`\((19|20)[0-9]{2}[a-z]?\)\.?\s*$`)}},
				{{"In Proc. of", re(`In [Pp]roc\.`)}, {"Proc. of", re(`(^|[^n]\s)Proc\. of`)}, {"Proceedings of", re(`Proceedings of`)}},
				{{"イニシャル", re(`(^|,\s*)[A-Z]\.\s?[A-Z][a-z]+`)}, {"フルネーム", re(`^[A-Z][a-z]+\s[A-Z][a-z]+,`)}},
			}
			for _, g := range groups {
				hits := make([][]BibItem, len(g))
				for _, it := range items {
					for i, p := range g {
						if p.re.MatchString(it.Unit.Plain()) {
							hits[i] = append(hits[i], it)
							break
						}
					}
				}
				best := 0
				used := 0
				for i := range hits {
					if len(hits[i]) > 0 {
						used++
					}
					if len(hits[i]) > len(hits[best]) {
						best = i
					}
				}
				if used < 2 {
					continue
				}
				for i := range hits {
					if i == best {
						continue
					}
					for _, it := range hits[i] {
						c.Add(it.Off, "文献の書式「"+g[i].name+"」が多数派「"+g[best].name+"」とそろっていない", clip(it.Unit.Plain(), 60), g[best].name)
					}
				}
			}
			for _, it := range items {
				s := it.Unit.Plain()
				if re(`,\s*\((19|20)[0-9]{2}\)`).MatchString(s) {
					c.Add(it.Off, "「, (2020)」のように括弧の前にカンマがある（括弧を取ると文が崩れる）", clip(s, 60), ", 2020.", Error)
				}
				if re(`\bp\.\s*[0-9]+\s*[-–]+\s*[0-9]+`).MatchString(s) {
					c.Add(it.Off, "ページ範囲に p. を使っている", clip(s, 60), "pp. 1--10")
				}
				if re(`\bpp\.\s*[0-9]+\s*(?:[^-–0-9]|$)`).MatchString(s) && !re(`pp\.\s*[0-9]+\s*[-–]`).MatchString(s) {
					c.Add(it.Off, "1ページだけなのに pp. を使っている", clip(s, 60), "p. 5")
				}
				if re(`[A-Za-z.]+,\s+[A-Z][A-Za-z. ]+\sand\s`).MatchString(s) && !re(`,\s+and\s`).MatchString(s) && strings.Count(s[:max(0, strings.Index(s, " and "))], ",") >= 2 {
					c.Add(it.Off, "3人以上の著者は「A, B, and C」とカンマを入れる", clip(s, 60), "A, B, and C")
				}
				if re(`^[^,]+,\s+and\s+[^,]+[,.]`).MatchString(s) && strings.Count(strings.SplitN(s, ".", 2)[0], ",") == 1 {
					c.Add(it.Off, "2人の著者は「A and B」（カンマなし）", clip(s, 60), "A and B")
				}
			}
		}})
}
