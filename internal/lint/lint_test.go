package lint

import (
	"strings"
	"testing"
)

func runFile(t *testing.T, path string) ([]Finding, *Doc) {
	t.Helper()
	cfg := DefaultConfig()
	d, err := LoadDoc(path, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return Run(d, cfg, RunOptions{}), d
}

func ids(fs []Finding) map[string]int {
	m := map[string]int{}
	for _, f := range fs {
		m[f.Rule]++
	}
	return m
}

func TestBadExample(t *testing.T) {
	fs, _ := runFile(t, "../../examples/bad/main.tex")
	got := ids(fs)
	want := []string{
		"punct.ja-touten-kuten", "punct.ascii-in-japanese", "charset.fullwidth-alnum",
		"heading.paren", "heading.abbrev", "heading.chapter-gaiyou", "heading.banned-word",
		"heading.repeat-word", "heading.vague", "structure.single-child",
		"paragraph.one-sentence", "paragraph.few-sentences", "style.connective-repeat",
		"style.shikashi", "style.desumasu", "wording.hiragana", "wording.redundant",
		"wording.colloquial", "wording.katakana-english", "wording.virtual", "wording.ranuki",
		"wording.kansuji", "wording.kanou-sei", "wording.chouon", "notation.yure",
		"notation.abbrev-undefined", "notation.keishiki-meishi", "units.siunitx", "dash.range",
		"stats.p-italic", "float.placement", "float.caption-position", "float.unreferenced",
		"float.width", "float.raster", "table.vrules", "table.hlines", "ref.undefined-label",
		"content.abstract", "content.intro-motive", "content.related-mixed",
		"content.result-summary", "style.tense-abstract", "bib.author-format",
		"bib.title-case", "bib.proc-prefix", "bib.duplicate", "bib.arxiv-only",
		"bib.pages-format", "bib.missing-fields", "cite.count",
		"abstract.one-idea", "abstract.verb-list", "style.subject-predicate", "wording.juugen",
		"wording.wo-okonau", "content.background-repeat", "notation.term-first-use", "title.length",
	}
	for _, w := range want {
		if got[w] == 0 {
			t.Errorf("%s が出ていない", w)
		}
	}
	for _, f := range fs {
		if f.Rule == "internal.panic" {
			t.Errorf("panic: %s", f.Message)
		}
	}
}

func TestGoodExampleHasNoErrors(t *testing.T) {
	fs, _ := runFile(t, "../../examples/good/main.tex")
	for _, f := range fs {
		if f.Severity == Error || f.Rule == "internal.panic" {
			t.Errorf("想定外のエラー: %s:%d %s [%s]", f.File, f.Line, f.Message, f.Rule)
		}
	}
}

func TestIncludeAndSuppress(t *testing.T) {
	fs, d := runFile(t, "testdata/inc/main.tex")
	var lines []string
	for _, f := range fs {
		if f.Rule == "punct.ja-touten-kuten" {
			lines = append(lines, f.File+":"+itoa(f.Line))
		}
	}
	joined := strings.Join(lines, " ")
	if !strings.Contains(joined, "intro.tex:1") {
		t.Errorf("\\input 先の指摘がない: %s", joined)
	}
	if strings.Contains(joined, "main.tex:6") {
		t.Errorf("disable-next-line が効いていない: %s", joined)
	}
	if !strings.Contains(joined, "main.tex:7") {
		t.Errorf("別ルールの disable-line で消えてしまった: %s", joined)
	}
	if strings.Contains(joined, "main.tex:11") {
		t.Errorf("verbatim の中を見ている: %s", joined)
	}
	if len(d.Files) != 2 {
		t.Errorf("読み込んだファイル数 %d", len(d.Files))
	}
}

func TestSnippets(t *testing.T) {
	cases := []struct {
		body, rule string
		want       bool
	}{
		{"距離は\\SI{20}{cm}である．次の文がある．三つ目の文もある．", "units.siunitx", false},
		{"距離は20 cmである．次の文がある．三つ目の文もある．", "units.siunitx", true},
		{"1990sの研究である．次の文がある．三つ目の文もある．", "units.siunitx", false},
		{"範囲は1--10である．次の文がある．三つ目の文もある．", "dash.range", false},
		{"拡張現実感 (AR: Augmented Reality) を使う．ARは便利である．三つ目の文もある．", "notation.abbrev-undefined", false},
		{"AR (Augmented Reality) を使う．ARは便利である．三つ目の文もある．", "notation.abbrev-undefined", false},
		{"ARを使う．便利である．三つ目の文もある．", "notation.abbrev-undefined", true},
		{"エレベータに乗る．次の文がある．三つ目の文もある．", "wording.chouon", false},
		{"エレベーターに乗る．次の文がある．三つ目の文もある．", "wording.chouon", true},
		{"カーに乗る．次の文がある．三つ目の文もある．", "wording.chouon", false},
		{"仮想マシンを使う．次の文がある．三つ目の文もある．", "wording.virtual", false},
		{"一石二鳥である．次の文がある．三つ目の文もある．", "wording.kansuji", false},
		{"Smith et al.~\\cite{a}によると良い．次の文がある．三つ目の文もある．", "tex.etal-tilde", false},
		{"Smith et al. \\cite{a}によると良い．次の文がある．三つ目の文もある．", "tex.etal-tilde", true},
		{"これは ``引用'' である．次の文がある．三つ目の文もある．", "quotes.style", false},
		{"これは \"引用\" である．次の文がある．三つ目の文もある．", "quotes.style", true},
		{"結果を見れる．次の文がある．三つ目の文もある．", "wording.ranuki", true},
		{"結果を入れる．次の文がある．三つ目の文もある．", "wording.ranuki", false},
		{"統計的に有意な差があった ($p<0.05$)．次の文がある．三つ目の文もある．", "stats.p-italic", false},
		{"評価を行う．次の文がある．三つ目の文もある．", "wording.redundant", false},
		{"評価を行うことを行った．次の文がある．三つ目の文もある．", "wording.redundant", true},
	}
	for _, c := range cases {
		src := "\\documentclass{jsarticle}\n\\usepackage{siunitx}\n\\begin{document}\n" + c.body + "\n\\end{document}\n"
		d, err := LoadDocString(src, DefaultConfig())
		if err != nil {
			t.Fatal(err)
		}
		fs := Run(d, d.Cfg, RunOptions{Only: []string{c.rule}})
		if (len(fs) > 0) != c.want {
			t.Errorf("%q: %s の結果 %v（期待 %v） %v", c.body, c.rule, len(fs) > 0, c.want, fs)
		}
	}
}

func TestParagraphRules(t *testing.T) {
	tail := "根拠となる文をここに書く．まとめとなる文もここに書く．"
	cases := []struct {
		body, rule string
		want       bool
	}{
		{"実験の結果を表~\\ref{t}に示す．" + tail, "paragraph.figure-opening", true},
		{"方式の違いを図~\\ref{t}に模式的に示す．" + tail, "paragraph.figure-opening", true},
		{"図~\\ref{t}に，特徴の例を示す．" + tail, "paragraph.figure-opening", true},
		{"両者の違いは，表~\\ref{t}に示すように4点に分けられる．" + tail, "paragraph.figure-opening", false},
		{"提案手法は誤差を減らした．結果を表~\\ref{t}に示す．差は明らかである．", "paragraph.figure-opening", false},
		{"第1に，膜が生じる．第2に，面が動かない．\n\n第3に，内側が埋まる．" + tail, "paragraph.split-enumeration", true},
		{"第1の方針は空間である．" + tail + "\n\n第2の方針は厚みである．第3の方針は動きである．", "paragraph.split-enumeration", true},
		{"1つ目は膜である．2つ目は追従である．\n\n3つ目は埋まりである．" + tail, "paragraph.split-enumeration", true},
		{"第1の方針は空間である．" + tail + "\n\n第2の方針は厚みである．" + tail, "paragraph.split-enumeration", false},
		{"第1に，膜が生じる．第2に，面が動かない．第3に，内側が埋まる．\n\nこれらを防ぐ．" + tail, "paragraph.split-enumeration", false},
		{"推定は2段階である．第1段階で特徴を得る．第2段階で値を得る．\n\n復元も2段階である．第3段階で面を得る．第4段階で色を付ける．", "paragraph.split-enumeration", false},
		{"第2章では研究を述べる．第3章では手法を述べる．\n\n第4章では実験を述べる．" + tail, "paragraph.split-enumeration", false},
		{"本研究には限界がある．" + tail, "paragraph.short-topic", true},
		{"本研究の限界は，評価に用いたアバタの数が少ないことである．" + tail, "paragraph.short-topic", false},
		{"また，別の手法もある．" + tail, "paragraph.topic-sentence", true},
	}
	for _, c := range cases {
		src := "\\documentclass{jsarticle}\n\\begin{document}\n\\section{手法}\n" + c.body + "\n\\end{document}\n"
		d, err := LoadDocString(src, DefaultConfig())
		if err != nil {
			t.Fatal(err)
		}
		fs := Run(d, d.Cfg, RunOptions{Only: []string{c.rule}})
		if (len(fs) > 0) != c.want {
			t.Errorf("%q: %s の結果 %v（期待 %v） %v", c.body, c.rule, len(fs) > 0, c.want, fs)
		}
	}
}

func TestExtraRules(t *testing.T) {
	cases := map[string][]string{
		"testdata/extra1/main.tex": {
			"title.length", "abstract.one-idea", "abstract.verb-list", "content.intro-contribution",
			"style.subject-predicate", "wording.juugen", "wording.wo-okonau", "content.background-repeat",
			"notation.term-first-use", "float.scale-small", "float.axis-label", "float.color-only",
			"table.width", "structure.stage-parallel", "bibitem.venue-italic",
		},
		"testdata/extra2/main.tex": {
			"content.intro-problem-run", "paragraph.duplicate", "structure.sibling-balance",
			"bib.minor-venue", "bib.newer-version",
		},
	}
	for path, want := range cases {
		fs, _ := runFile(t, path)
		got := ids(fs)
		for _, w := range want {
			if got[w] == 0 {
				t.Errorf("%s: %s が出ていない", path, w)
			}
		}
	}
}
