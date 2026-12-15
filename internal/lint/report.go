package lint

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

type Summary struct {
	Errors, Warnings, Infos int
}

func Summarize(fs []Finding) Summary {
	var s Summary
	for _, f := range fs {
		switch f.Severity {
		case Error:
			s.Errors++
		case Warning:
			s.Warnings++
		default:
			s.Infos++
		}
	}
	return s
}

func FilterSeverity(fs []Finding, min Severity) []Finding {
	var out []Finding
	for _, f := range fs {
		if f.Severity >= min {
			out = append(out, f)
		}
	}
	return out
}

func WriteText(w io.Writer, fs []Finding, st Stats, color bool) {
	paint := func(code, s string) string {
		if !color {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	for _, f := range fs {
		sev := f.Severity.Label()
		switch f.Severity {
		case Error:
			sev = paint("31;1", sev)
		case Warning:
			sev = paint("33", sev)
		default:
			sev = paint("36", sev)
		}
		fmt.Fprintf(w, "%s:%d:%d: %s %s [%s]\n", f.File, f.Line, f.Col, sev, f.Message, paint("2", f.Rule))
		if f.Context != "" {
			fmt.Fprintf(w, "    %s\n", paint("2", "> "+f.Context))
		}
		if f.Fix != "" {
			fmt.Fprintf(w, "    → %s\n", f.Fix)
		}
	}
	s := Summarize(fs)
	fmt.Fprintln(w)
	// ルールごとの件数（多い順）
	byRule := map[string]int{}
	for _, f := range fs {
		byRule[f.Rule]++
	}
	var ids []string
	for k := range byRule {
		ids = append(ids, k)
	}
	sort.Slice(ids, func(i, j int) bool {
		if byRule[ids[i]] != byRule[ids[j]] {
			return byRule[ids[i]] > byRule[ids[j]]
		}
		return ids[i] < ids[j]
	})
	if len(ids) > 0 {
		var parts []string
		for _, id := range ids[:min(8, len(ids))] {
			parts = append(parts, fmt.Sprintf("%s %d", id, byRule[id]))
		}
		fmt.Fprintf(w, "多い指摘: %s\n", strings.Join(parts, ", "))
	}
	fmt.Fprintf(w, "本文: %d章 %d段落 %d文 約%d字（推定 %sページ），図 %d，表 %d，引用 %d件\n",
		st.Chapters, st.Paragraphs, st.Sentences, st.BodyChars, ftoa(st.Pages()), st.Figures, st.Tables, st.Citations)
	fmt.Fprintf(w, "%s %d件，%s %d件，%s %d件\n", paint("31;1", "エラー"), s.Errors, paint("33", "警告"), s.Warnings, paint("36", "参考"), s.Infos)
}

func WriteJSON(w io.Writer, fs []Finding, st Stats) error {
	if fs == nil {
		fs = []Finding{}
	}
	out := map[string]any{"findings": fs, "summary": Summarize(fs), "stats": st}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(out)
}

// WriteGitHub は GitHub Actions の注釈形式で出す（PR の差分に指摘が付く）。
func WriteGitHub(w io.Writer, fs []Finding) {
	esc := func(s string) string {
		return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(s)
	}
	for _, f := range fs {
		level := "notice"
		switch f.Severity {
		case Error:
			level = "error"
		case Warning:
			level = "warning"
		}
		msg := f.Message
		if f.Fix != "" {
			msg += " → " + f.Fix
		}
		fmt.Fprintf(w, "::%s file=%s,line=%d,col=%d,title=%s::%s\n", level, f.File, f.Line, f.Col, esc(f.Rule), esc(msg))
	}
	s := Summarize(fs)
	fmt.Fprintf(w, "thesis-lint: error %d, warning %d, info %d\n", s.Errors, s.Warnings, s.Infos)
}

func WriteRules(w io.Writer, cfg *Config) {
	fmt.Fprintf(w, "%-34s %-7s %-4s %-6s %s\n", "ID", "重さ", "判定", "有効", "内容（分類）")
	for _, r := range AllRules() {
		on := "on"
		if !cfg.Enabled(r.ID, true) {
			on = "off"
		}
		fmt.Fprintf(w, "%-34s %-7s %-4s %-6s %s（%s）\n", r.ID, cfg.Severity(r.ID, r.Severity).String(), r.Kind, on, r.Desc, r.Source)
	}
	fmt.Fprintf(w, "\n計 %d ルール\n", len(registry))
}

// WriteRulesMarkdown は README 用のルール表を出す。
func WriteRulesMarkdown(w io.Writer) {
	groups := map[string][]*Rule{}
	var order []string
	for _, r := range AllRules() {
		g := strings.SplitN(r.ID, ".", 2)[0]
		if _, ok := groups[g]; !ok {
			order = append(order, g)
		}
		groups[g] = append(groups[g], r)
	}
	for _, g := range order {
		fmt.Fprintf(w, "\n#### %s\n\n| ID | 重さ | 判定 | 内容 | 分類 |\n|---|---|---|---|---|\n", g)
		for _, r := range groups[g] {
			fmt.Fprintf(w, "| `%s` | %s | %s | %s | %s |\n", r.ID, r.Severity, r.Kind, strings.ReplaceAll(r.Desc, "|", "\\|"), r.Source)
		}
	}
}
