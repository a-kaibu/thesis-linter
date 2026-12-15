package lint

import "math"

type Stats struct {
	Chapters, Paragraphs, Sentences int
	BodyChars                       int
	Figures, Tables                 int
	Citations, BibEntries           int
	EstPages                        float64
	PagesOverride                   float64
}

func ComputeStats(d *Doc, override float64) Stats {
	s := Stats{PagesOverride: override}
	s.Chapters = len(d.topNodes())
	for _, u := range d.Paragraphs("main") {
		if d.IsExempt(u) {
			continue
		}
		s.Paragraphs++
		s.Sentences += len(u.Sentences())
		s.BodyChars += countNonSpace(u.Plain())
	}
	for _, u := range d.TextUnits([]string{"item", "caption", "heading", "footnote"}, []string{"main"}) {
		s.BodyChars += countNonSpace(u.Plain())
	}
	for _, f := range d.Floats {
		if d.RegionOf(f.Env.Begin) != "main" {
			continue
		}
		if f.Kind == "table" {
			s.Tables++
		} else {
			s.Figures++
		}
	}
	s.Citations = len(d.CitedKeys)
	s.BibEntries = len(d.Bib) + len(d.BibItems)
	cpp := d.Cfg.Targets.CharsPerPage
	if cpp <= 0 {
		cpp = 1200
	}
	fp := d.Cfg.Targets.FloatPage
	s.EstPages = math.Round((float64(s.BodyChars)/cpp+float64(s.Figures+s.Tables)*fp)*10) / 10
	return s
}

func (s Stats) Pages() float64 {
	if s.PagesOverride > 0 {
		return s.PagesOverride
	}
	return s.EstPages
}

var statsOverride float64

// SetBodyPages は -body-pages の値を stats ルールに渡す。
func SetBodyPages(p float64) { statsOverride = p }

func init() {
	register(&Rule{ID: "stats.body-pages", Severity: Warning, Kind: kHeur, Source: "分量",
		Desc: "本文の分量の目安（既定 50 ページ．-body-pages で実測値を渡せる）",
		Check: func(c *Ctx) {
			target := c.Cfg.Targets.BodyPages
			if target <= 0 || len(c.D.Headings) == 0 {
				return
			}
			s := ComputeStats(c.D, statsOverride)
			p := s.Pages()
			if p < target {
				how := "推定"
				sev := Info
				if s.PagesOverride > 0 {
					how = "指定"
					sev = Warning
				}
				c.Add(c.D.BodyStart, "本文が約"+ftoa(p)+"ページ（"+how+"，目安 "+ftoa(target)+" ページ）", "", "", sev)
			}
		}})
}

func ftoa(f float64) string {
	if f == math.Trunc(f) {
		return itoa(int(f))
	}
	n := int(math.Round(f * 10))
	return itoa(n/10) + "." + itoa(n%10)
}
