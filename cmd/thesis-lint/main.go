// thesis-lint: 日本語の修士論文（LaTeX）向けのリンター。
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/a-kaibu/thesis-linter/internal/lint"
)

var version = "dev"

const usage = `使い方: thesis-lint [オプション] main.tex

オプション（ファイル名の前後どちらに置いてもよい）:
  -config FILE         設定ファイル（省略時は main.tex と同じ場所か今の場所の thesislint.json）
  -format text|json|github
                       出力形式（github は GitHub Actions の注釈）
  -min-severity info|warning|error
                       この重さ以上だけ表示（既定 info）
  -fail-on error|warning|info|never
                       この重さ以上があれば終了コード 1（既定 error）
  -only ID,...         指定したルールだけ実行（前方一致: wording, float.*）
  -disable ID,...      指定したルールを止める
  -body-pages N        PDF の本文ページ数（分量チェックに使う）
  -outline             見出しと段落の骨組みを表示
  -review [FILE]       AI に貼り付ける推敲依頼（Markdown）を出力（FILE 省略で標準出力）
  -list-rules          ルールの一覧
  -rules-markdown      ルールの一覧を Markdown 表で出力
  -init                既定の設定を thesislint.json に書き出す
  -no-color            色を付けない
  -version             バージョン
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	var (
		file, cfgPath, format, reviewOut string
		minSev                           = lint.Info
		failOn                           = "error"
		only, disable                    []string
		bodyPages                        float64
		outline, review, listRules       bool
		rulesMD, initCfg, noColor        bool
	)
	format = "text"
	need := func(i int, name string) (string, bool) {
		if i+1 >= len(args) {
			fmt.Fprintf(stderr, "%s には値が必要です\n", name)
			return "", false
		}
		return args[i+1], true
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, val, hasVal := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if !strings.HasPrefix(a, "-") || a == "-" {
			file = a
			continue
		}
		get := func() (string, bool) {
			if hasVal {
				return val, true
			}
			v, ok := need(i, a)
			if ok {
				i++
			}
			return v, ok
		}
		var ok = true
		var v string
		switch name {
		case "h", "help":
			fmt.Fprint(stdout, usage)
			return 0
		case "version":
			fmt.Fprintln(stdout, "thesis-lint", version)
			return 0
		case "config", "c":
			cfgPath, ok = get()
		case "format", "f":
			format, ok = get()
		case "min-severity":
			v, ok = get()
			if ok {
				if s, good := lint.ParseSeverity(v); good {
					minSev = s
				} else {
					fmt.Fprintln(stderr, "不明な重さ:", v)
					return 2
				}
			}
		case "fail-on":
			failOn, ok = get()
		case "only":
			v, ok = get()
			only = append(only, strings.Split(v, ",")...)
		case "disable":
			v, ok = get()
			disable = append(disable, strings.Split(v, ",")...)
		case "body-pages":
			v, ok = get()
			if ok {
				f, err := strconv.ParseFloat(v, 64)
				if err != nil {
					fmt.Fprintln(stderr, "-body-pages は数値で指定してください")
					return 2
				}
				bodyPages = f
			}
		case "outline":
			outline = true
		case "review":
			review = true
			if hasVal {
				reviewOut = val
			} else if i+1 < len(args) && strings.HasSuffix(args[i+1], ".md") {
				reviewOut = args[i+1]
				i++
			}
		case "list-rules":
			listRules = true
		case "rules-markdown":
			rulesMD = true
		case "init":
			initCfg = true
		case "no-color":
			noColor = true
		default:
			fmt.Fprintln(stderr, "不明なオプション:", a)
			fmt.Fprint(stderr, usage)
			return 2
		}
		if !ok {
			return 2
		}
	}

	if initCfg {
		if _, err := os.Stat("thesislint.json"); err == nil {
			fmt.Fprintln(stderr, "thesislint.json はすでにあります")
			return 1
		}
		if err := os.WriteFile("thesislint.json", lint.DefaultConfigBytes(), 0o644); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, "thesislint.json を書き出しました")
		return 0
	}
	if cfgPath == "" {
		cands := []string{"thesislint.json"}
		if file != "" {
			cands = append([]string{filepath.Join(filepath.Dir(file), "thesislint.json")}, cands...)
		}
		for _, c := range cands {
			if st, err := os.Stat(c); err == nil && !st.IsDir() {
				cfgPath = c
				break
			}
		}
	}
	cfg, err := lint.LoadConfig(cfgPath)
	if err != nil {
		fmt.Fprintln(stderr, "設定ファイルを読めません:", err)
		return 2
	}
	if listRules {
		lint.WriteRules(stdout, cfg)
		return 0
	}
	if rulesMD {
		lint.WriteRulesMarkdown(stdout)
		return 0
	}
	if file == "" {
		fmt.Fprint(stderr, usage)
		return 2
	}
	d, err := lint.LoadDoc(file, cfg)
	if err != nil {
		fmt.Fprintln(stderr, "読み込めません:", err)
		return 2
	}
	if outline {
		lint.WriteOutline(stdout, d)
		return 0
	}
	lint.SetBodyPages(bodyPages)
	fs := lint.Run(d, cfg, lint.RunOptions{Only: only, Disable: disable})
	if wd, err := os.Getwd(); err == nil {
		for i := range fs {
			if rel, err := filepath.Rel(wd, fs[i].File); err == nil && !strings.HasPrefix(rel, "..") {
				fs[i].File = rel
			}
		}
	}
	if review {
		w := stdout
		if reviewOut != "" {
			f, err := os.Create(reviewOut)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			defer f.Close()
			w = f
		}
		lint.WriteReview(w, d, fs)
		if reviewOut != "" {
			fmt.Fprintln(stdout, reviewOut, "に書き出しました")
		}
		return 0
	}
	shown := lint.FilterSeverity(fs, minSev)
	st := lint.ComputeStats(d, bodyPages)
	switch format {
	case "json":
		if err := lint.WriteJSON(stdout, shown, st); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case "github":
		lint.WriteGitHub(stdout, shown)
	case "text":
		color := !noColor && os.Getenv("NO_COLOR") == "" && isTerminal(stdout)
		lint.WriteText(stdout, shown, st, color)
	default:
		fmt.Fprintln(stderr, "不明な出力形式:", format)
		return 2
	}
	s := lint.Summarize(fs)
	switch failOn {
	case "never":
		return 0
	case "info":
		if s.Errors+s.Warnings+s.Infos > 0 {
			return 1
		}
	case "warning":
		if s.Errors+s.Warnings > 0 {
			return 1
		}
	default:
		if s.Errors > 0 {
			return 1
		}
	}
	return 0
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}
