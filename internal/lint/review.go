package lint

import (
	"fmt"
	"io"
	"strings"
)

// 機械では判定できない項目。-review の出力に入れて，人か AI が読んで確かめる。
var HumanChecklist = []struct{ Section, Items string }{
	{"タイトル・表紙", `- 表題に研究のキーワードが入っているか
- 表題が中身（実際にやったこと・わかったこと）と合っているか
- 表題の範囲が広すぎないか（広い表題なら，それに見合う文献数があるか）`},
	{"アブストラクト", `- 「何が未解明か → なぜ重要か → 何をしたか → 何がわかったか」の順になっているか
- 目的は現在形で，時制が統一されているか
- 一文一義になっているか，結果が具体的に書かれているか`},
	{"はじめに", `- 問題点からいきなり入らず，社会背景 → 従来研究 → 問題点 → 提案 の流れか
- 全体像が先に示されているか
- 何が未解明で，なぜそれが重要かが書かれているか
- 「実装が容易」のような都合ではなく，学術的な動機になっているか
- 提案の名前が定義されているか，目的が「システムを作る」で止まっていないか
- 課題は俯瞰的なものが先，具体的なものが後になっているか
- 研究課題・仮説・成果が具体的に書かれ，提案がどんなものか想像できるか
- 十分な分量があるか`},
	{"章構成", `- 関連研究に提案が，提案の章に関連研究が混ざっていないか
- 関連研究の各節の冒頭で本研究との関係を述べているか
- 関連研究の後に「本研究で明らかにしたいこと」があるか
- システムの章がブロック図から始まっているか
- 実験の設定が実験の章に書かれているか
- 「概要」に書いたことの詳細がすべてあるか
- 段階ごとの章（予備実験・本実験など）の構成がそろっているか
- 仮説に根拠があるか
- 結果の節の最後に「つまり何がいえるか」の段落があるか
- 自分の研究と他人の研究が区別されているか（自分が提案した要件は提案と明記しているか）
- 後ろの章で研究背景を書き直していないか
- 結果の見出しが評価項目の名前と一致しているか`},
	{"段落", `- 各段落が「主張 → 根拠 → まとめ」の形か
- 1段落1主張になっているか，似た段落が重複していないか`},
	{"つながり", `- 段落の1文目（トピックセンテンス）だけを読んで論旨が追えるか
- 段落と段落，節と節の間に橋渡しの文があるか
- 読者の立場で，前提知識なしに読めるか
- 個別の話題を突然出さず，一般的な問題から「さらに」「特に」でつないでいるか
- 新しい概念が前の節で導入・関係づけされているか
- 読者が「？」と思う箇所を，次の文などですぐ回収しているか`},
	{"見出し", `- 見出しが役割を表しているか（「内容」ではなく「手順」「機器構成」など）
- 同じ階層の見出しの形がそろっているか
- 見出しだけを並べて論文の筋がわかるか`},
	{"文章", `- 変数・記号がすべて説明されているか
- 主語と述語が対応しているか
- 製品名・固有名詞が正しいか，再現できるだけの情報（機器・条件・人数）があるか
- 括弧の中を取り除いても文が成り立つか
- 共著なら「筆者らは」，特定の人を指すなら誰かがわかる書き方か（例：第一著者が撮影した）`},
	{"図表", `- 図の文字が本文と同じくらいの大きさで読めるか
- 写真がきれいか，グラフの軸に名前と単位があるか
- 白黒で印刷しても区別できるか
- キャプションだけで図表の内容がわかるか
- 写真に要らないものが写っていないか，明るさやコントラストを整えているか`},
	{"参考文献", `- 新しく完全な版（会議・論文誌の採録版）を引いているか
- 会議名の略称がその会議自身の表記に合っているか
- 同じ内容なら，よりまとまった版（全国大会 < 研究会 < 査読付きワークショップ < 国際会議 < 論文誌）を引いているか`},
}

func WriteOutline(w io.Writer, d *Doc) {
	for _, h := range d.Headings {
		indent := strings.Repeat("  ", max(0, h.Level-d.TopLevel))
		ps := h.Units
		n := 0
		for _, u := range ps {
			n += countNonSpace(u.Plain())
		}
		fmt.Fprintf(w, "%s%s（%d段落，%d字）\n", indent, h.Title, len(ps), n)
		for i, u := range ps {
			ss := u.Sentences()
			if len(ss) == 0 {
				continue
			}
			first := strings.TrimSpace(u.Sent(0))
			fmt.Fprintf(w, "%s  ¶%d [%d文] %s\n", indent, i+1, len(ss), clip(first, 70))
			if len(ss) > 1 {
				fmt.Fprintf(w, "%s       … %s\n", indent, clip(strings.TrimSpace(u.Sent(len(ss)-1)), 70))
			}
		}
	}
}

// WriteReview は AI（Claude など）に貼り付けて読んでもらうためのプロンプトを書く。
func WriteReview(w io.Writer, d *Doc, fs []Finding) {
	fmt.Fprintln(w, "# 修士論文の推敲依頼")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "以下は修士論文の本文を平文にしたものです。論文でよく指摘される点のうち，機械的には判定できない項目について，")
	fmt.Fprintln(w, "項目ごとに「問題のある箇所（章・段落）」「なぜ問題か」「直し方の例」を挙げてください。問題がない項目は「問題なし」と書いてください。")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "## 確認してほしい項目")
	for _, s := range HumanChecklist {
		fmt.Fprintf(w, "\n### %s\n%s\n", s.Section, s.Items)
	}
	s := Summarize(fs)
	fmt.Fprintf(w, "\n（機械チェックの結果：エラー %d件，警告 %d件，参考 %d件．機械で見られる項目は確認不要です）\n", s.Errors, s.Warnings, s.Infos)
	fmt.Fprintln(w, "\n## 見出しと段落の骨組み")
	fmt.Fprintln(w, "\n```")
	WriteOutline(w, d)
	fmt.Fprintln(w, "```")
	fmt.Fprintln(w, "\n## 本文")
	for _, u := range d.TitleUnits {
		fmt.Fprintf(w, "\n表題: %s\n", u.Plain())
	}
	var abs []*Unit
	for _, u := range d.Paragraphs("abstract") {
		abs = append(abs, u)
	}
	if len(abs) > 0 {
		fmt.Fprintln(w, "\n### アブストラクト")
		for _, u := range abs {
			fmt.Fprintf(w, "\n%s\n", u.Plain())
		}
	}
	for _, h := range d.Headings {
		if d.BibStart >= 0 && h.Start >= d.BibStart {
			continue
		}
		fmt.Fprintf(w, "\n%s %s\n", strings.Repeat("#", min(6, max(1, h.Level-d.TopLevel+3))), h.Title)
		for i, u := range h.Units {
			fmt.Fprintf(w, "\n[¶%d] %s\n", i+1, u.Plain())
		}
		for _, f := range h.Floats {
			for _, cu := range f.Captions {
				fmt.Fprintf(w, "\n（%s: %s）\n", f.kindJa(), cu.Plain())
			}
		}
	}
}
