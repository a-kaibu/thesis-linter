# thesis-lint

日本語で書く卒業論文・修士論文（LaTeX）のためのリンターです。
句読点や表記の揺れのような機械的に決まるものから，段落の作り方・見出し・図表・参考文献・章の中身まで，論文でよく指摘される点をまとめて確認します。

- Go の単一バイナリで動きます。Python や Node などの実行環境は要りません。
- `\input` / `\include` / `\subfile` をたどって論文全体を読みます。
- 指摘には「機械」（確実に判定できる）と「推定」（目安。人が確かめる）の区別があります。
- 機械では判定できない点は，生成 AI に貼り付けて使う推敲依頼（`-review`）として書き出せます。

> 指摘はあくまで目安です。所属先や指導教員の方針と食い違うときはそちらを優先し，設定やコメントでルールを止めてください。

## インストール

### バイナリを使う

[Releases](https://github.com/a-kaibu/thesis-linter/releases) から自分の環境のファイルを取ってきて，パスの通った場所に置きます。

| OS | ファイル |
|---|---|
| Windows | `thesis-lint_windows_amd64.exe` |
| macOS (Apple Silicon) | `thesis-lint_darwin_arm64` |
| macOS (Intel) | `thesis-lint_darwin_amd64` |
| Linux | `thesis-lint_linux_amd64` / `thesis-lint_linux_arm64` |

macOS で「開発元を確認できない」と出たら `xattr -d com.apple.quarantine thesis-lint_darwin_arm64` を実行してください。

### Go で入れる

```sh
go install github.com/a-kaibu/thesis-linter/cmd/thesis-lint@latest
```

### ソースからビルドする

```sh
git clone https://github.com/a-kaibu/thesis-linter
cd thesis-linter
go build -o thesis-lint ./cmd/thesis-lint
```

## 使い方

```sh
thesis-lint main.tex
```

出力の例:

```
examples/bad/main.tex:13:20: エラー 「。」ではなく「．」を使う [punct.ja-touten-kuten]
    > 本研究ではHMDを用いた手法を提案する。
    → ．
examples/bad/main.tex:32:10: エラー 「出来る」はひらがなで「できる」 [wording.hiragana]
examples/bad/main.tex:34:34: エラー ら抜き言葉「見れる」 [wording.ranuki]

多い指摘: charset.fullwidth-paren 4, structure.leaf-one-paragraph 4, paragraph.length 3, ...
本文: 5章 6段落 25文 約451字（推定 1ページ），図 1，表 1，引用 1件
エラー 21件，警告 44件，参考 35件
```

よく使うオプション:

```sh
# エラーと警告だけ見る
thesis-lint -min-severity warning main.tex

# 文体のルールだけ（前方一致）
thesis-lint -only style,wording main.tex

# 図表と参考文献のルールを止める
thesis-lint -disable float,bib main.tex

# PDF の本文ページ数を渡して分量を確かめる
thesis-lint -body-pages 48 main.tex

# 見出しと段落の骨組みを見る（各段落の最初と最後の文）
thesis-lint -outline main.tex

# 機械で判定できない項目を AI に聞くための推敲依頼を書き出す
thesis-lint -review review.md main.tex
```

| オプション | 内容 |
|---|---|
| `-config FILE` | 設定ファイル（省略時は main.tex と同じ場所か，今いる場所の `thesislint.json`） |
| `-format text\|json\|github` | 出力形式。`github` は GitHub Actions の注釈 |
| `-min-severity info\|warning\|error` | この重さ以上だけ表示（既定 `info`） |
| `-fail-on error\|warning\|info\|never` | この重さ以上があれば終了コード 1（既定 `error`） |
| `-only ID,...` / `-disable ID,...` | ルールを選ぶ・止める。`wording` のように `.` 区切りの前方一致 |
| `-body-pages N` | PDF の本文ページ数。分量の確認に使う |
| `-outline` | 見出しと段落の骨組みを表示 |
| `-review [FILE]` | 推敲依頼（Markdown）を出力 |
| `-list-rules` / `-rules-markdown` | ルールの一覧 |
| `-init` | 既定の設定を `thesislint.json` に書き出す |
| `-no-color` / `-version` | 色なし / バージョン表示 |

終了コードは，指摘なし（または `-fail-on` 未満）で 0，`-fail-on` 以上の指摘ありで 1，使い方の誤りで 2 です。

## Overleaf で書いている場合

Overleaf 上では直接動かせないので，ソースを手元に持ってきて実行します。

- **zip で落とす**: Overleaf のメニュー → Download → Source で zip を落とし，展開したフォルダで `thesis-lint main.tex` を実行します。
- **Git で同期する**: Overleaf の Git 連携や GitHub 同期を使っている場合は，そのリポジトリを clone して実行します。下の GitHub Actions を入れておけば push のたびに確認できます。

画像ファイルが手元にないと `float.graphic-missing` が出ます。zip ごと展開していれば出ません。

## GitHub Actions で使う

論文のリポジトリに `.github/workflows/thesis-lint.yml` を置くと，push のたびに確認し，指摘が差分の行に注釈として付きます。

```yaml
name: thesis-lint
on: [push, pull_request]
jobs:
  lint:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: stable
      - run: go install github.com/a-kaibu/thesis-linter/cmd/thesis-lint@latest
      - run: thesis-lint -format github -fail-on error main.tex
```

締切前でエラーがあっても落としたくないときは `-fail-on never` にします。

## 指摘を止める

### コメントで止める

```latex
% thesislint-disable-next-line wording.katakana-english
フィードバックという語は本論文では定義して使う．

ここは止める．% thesislint-disable-line punct

% thesislint-disable style.sentence-length
（この範囲は止める）
% thesislint-enable style.sentence-length
```

ルール ID を省くと，その行（範囲）のすべての指摘を止めます。ID は `.` 区切りの前方一致です（`wording` で `wording.*` すべて）。

### 設定ファイルで止める・変える

`thesis-lint -init` で既定の設定が `thesislint.json` に書き出されます。必要なところだけ残して書き換えてください（書いていない項目は既定のままです）。`//` で始まる行はコメントです。

```json
{
  "targets": {
    "body_pages": 40,
    "citations": 30
  },
  "rules": {
    "punct.ja-touten-kuten": {"style": "、。"},
    "style.sentence-length": {"max_chars": 120},
    "wording.virtual": {"enabled": false},
    "charset.fullwidth-paren": {"severity": "warning"}
  }
}
```

- `general`: アブストラクトや箇条書きの環境名，表題・表紙のコマンド名，ルールの対象外にする見出し（謝辞など）。
- `targets`: 本文ページ数・引用数・1ページあたりの字数などの目安。
- `rules.<ID>`: `enabled`（on/off），`severity`（`info`/`warning`/`error`），ルールごとの値や語のリスト（`-init` で書き出した既定値を参照）。

句読点を「、。」にする論文では `punct.ja-touten-kuten` の設定を変えてください。

## 機械で判定できない項目

「表題が中身と合っているか」「はじめにの流れ」「結果から何がいえるか」のように機械では判定しにくい点は，`-review` で推敲依頼にまとめられます。本文を平文にしたものと確認項目のリストが入った Markdown が出るので，生成 AI に貼り付けて使ってください。未公開の研究内容を外部のサービスに貼ってよいかは，各自の所属先の決まりに従ってください。

## ルール一覧

#### abstract

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `abstract.one-idea` | warning | 推定 | アブストラクトは一文一義で書き，長い文は分ける | 概要 |
| `abstract.verb-list` | info | 推定 | 「〜を研究し，実験し，明らかにする」と動作を並べるだけにしない | 概要 |

#### bib

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `bib.arxiv-only` | info | 推定 | arXiv の版より，採録された新しく完全な版を引用する | 参考文献 |
| `bib.author-format` | warning | 機械 | 著者名の書き方（イニシャル／フルネーム）をそろえる | 参考文献 |
| `bib.duplicate` | warning | 機械 | 同じ文献を2回登録しない | 参考文献 |
| `bib.minor-venue` | info | 推定 | 全国大会・研究会の予稿より，査読付きの国際会議や論文誌の版を参照する | 参考文献 |
| `bib.missing-fields` | warning | 機械 | 文献に必要な項目（著者・題目・会議名/誌名・年・ページ）がある | 参考文献 |
| `bib.newer-version` | info | 推定 | 同じ著者の似た内容の文献は，新しく，よりまとまった版を引用する | 参考文献 |
| `bib.pages-format` | warning | 機械 | ページ範囲は 1--10 と書く（.bib では -- にする） | 参考文献,LaTeX |
| `bib.proc-prefix` | warning | 機械 | 会議録の表記（Proc. of / Proceedings of / In Proc.）をそろえる | 参考文献 |
| `bib.title-case` | warning | 推定 | 英語の論文題目は各単語の頭を大文字にする（スタイルが小文字化する場合は {} で保護） | 参考文献 |
| `bib.venue-abbrev` | info | 推定 | 会議名・論文誌名の略記と正式名称をそろえる | 参考文献 |
| `bib.venue-own-abbrev` | info | 推定 | 会議の略称はその会議自身の表記（ISWC '20 か ISWC2020 か）に合わせ，文献間でそろえる | 参考文献 |

#### bibitem

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `bibitem.consistency` | warning | 機械 | 手書きの文献リスト：年の書き方・pp./p.・著者の and・Proc. の表記をそろえる | 参考文献 |
| `bibitem.venue-italic` | info | 推定 | 手書きの文献リストで，会議名・雑誌名を斜体にする | 参考文献 |

#### charset

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `charset.fullwidth-alnum` | error | 機械 | 英数字は半角にする | 文章 |
| `charset.fullwidth-paren` | info | 機械 | 括弧は半角「( )」に統一する（前後に半角スペース） | 文章 |
| `charset.fullwidth-space` | warning | 機械 | 全角スペースを使わない | 文章 |
| `charset.fullwidth-symbol` | warning | 機械 | ％・！・？・＋・＝・＜・＞などの記号は半角にする（感嘆符・疑問符は論文では避ける） | 文章 |
| `charset.halfwidth-kana` | error | 機械 | 半角カタカナを使わない | 文章 |
| `charset.wave-dash` | info | 機械 | 範囲は「〜」ではなく --（en dash）で書く | 文章 |

#### cite

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `cite.bib-missing` | error | 機械 | \bibliography で指定した .bib ファイルが存在する | 参考文献 |
| `cite.count` | warning | 機械 | 引用文献数の目安（既定 50 件） | 分量 |
| `cite.sort` | info | 機械 | 複数文献の引用は [3, 5, 8] と昇順に並べる（cite パッケージや natbib の sort） | 参考文献 |
| `cite.uncited` | warning | 機械 | 文献リストの項目はすべて本文で引用する | 参考文献 |
| `cite.undefined-key` | error | 機械 | \cite のキーが文献リストにある | 参考文献 |

#### content

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `content.abstract` | warning | 推定 | アブストラクト（内容梗概）に結果を含め，段落は少なくする | 概要,文章 |
| `content.background-repeat` | warning | 推定 | 後ろの章で研究背景を書き直さない | 章構成 |
| `content.experiment-settings` | info | 推定 | 実験の設定（参加者・条件・手順）は実験の章に書く | 章構成 |
| `content.hypothesis-basis` | info | 推定 | 仮説には根拠（先行研究や予備実験）を添える | 章構成 |
| `content.intro-contribution` | warning | 推定 | はじめにで研究課題・仮説・成果（貢献）を具体的に書く | 序論 |
| `content.intro-first-paragraph` | warning | 推定 | はじめにの第1段落では問題や提案から入らず，社会背景・全体像から書く | 序論 |
| `content.intro-length` | warning | 推定 | はじめにが短すぎない（何が未解明で，なぜ重要かまで書く） | 序論 |
| `content.intro-motive` | warning | 推定 | 「実装が容易」のような都合による動機を書かない | 序論 |
| `content.intro-problem-run` | info | 推定 | はじめにで課題の段落を続けて並べず，俯瞰的な課題から具体的な課題へまとめる | 序論 |
| `content.own-vs-others` | info | 推定 | 自分たちの過去の研究は「筆者らは〜」と書き，他者の研究と区別する | 章構成,文章 |
| `content.proposal-name` | warning | 推定 | 提案の名前（手法名・システム名）は，はじめにで定義する | 序論 |
| `content.purpose-system` | warning | 推定 | 目的を「システムの構築」で終わらせない（何を明らかにするか） | 序論 |
| `content.related-cite` | warning | 機械 | 関連研究の段落には引用がある | 章構成 |
| `content.related-link` | warning | 推定 | 関連研究の各節は，冒頭で本研究との関係を述べる | 章構成 |
| `content.related-mixed` | warning | 推定 | 関連研究の章に提案や予備実験を混ぜない | 章構成 |
| `content.research-questions` | info | 推定 | 関連研究の後に「本研究で明らかにしたいこと」を置く | 章構成 |
| `content.result-discussion-mixed` | info | 推定 | 結果（事実）と考察（解釈）を分けて書く | 章構成 |
| `content.result-summary` | info | 推定 | 結果の節は「つまり何がいえるか」の段落で締める | 章構成 |
| `content.system-figure` | warning | 推定 | システム・提案の章はブロック図（構成図）から始める | 章構成 |

#### dash

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `dash.range` | warning | 機械 | 範囲を表すハイフンは --（en dash）にする | LaTeX |

#### float

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `float.axis-label` | warning | 機械 | グラフ（pgfplots）の縦軸・横軸にタイトルと単位を入れる | 図表 |
| `float.caption-length` | info | 推定 | キャプションだけで図表の内容がわかるようにする | 図表,体裁 |
| `float.caption-position` | error | 機械 | 図のキャプションは図の下，表のキャプションは表の上に置く | 図表,図表 |
| `float.color-only` | info | 推定 | グラフの系列を色だけで区別しない（白黒印刷でも読めるようにマーカーや線種を変える） | 体裁 |
| `float.graphic-missing` | error | 機械 | \includegraphics のファイルが存在する | 図表 |
| `float.label-order` | error | 機械 | \label は \caption の後に書く（前だと番号がずれる） | LaTeX |
| `float.placement` | warning | 機械 | 図表の配置指定は [t]（ページ上部）にする | 図表,図表 |
| `float.raster` | info | 機械 | グラフや図はできるだけベクタ画像（PDF/EPS/SVG）にする | 図表 |
| `float.ref-after` | warning | 機械 | 図表は本文で最初に参照した後に置く | 図表,体裁 |
| `float.ref-distance` | info | 推定 | 図表は参照箇所の近くに置く | 体裁 |
| `float.scale-small` | info | 推定 | 図を小さく縮めすぎない（図中の文字が本文の最小の文字より小さくならないように） | 図表,体裁 |
| `float.unreferenced` | error | 機械 | すべての図表を本文中で参照する | 文章 |
| `float.width` | warning | 機械 | 図表の幅を本文の幅より大きくしない | 図表,図表 |

#### heading

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `heading.abbrev` | warning | 機械 | 表題と章見出しに略語を使わない | 体裁,表題 |
| `heading.banned-word` | warning | 機械 | 見出しに自明な語（研究動向・従来・の提案・の選定・内容 など）を入れない | 見出し |
| `heading.chapter-gaiyou` | error | 機械 | 章の見出しに「概要」を使わない | 章構成 |
| `heading.gaiyou-detail` | warning | 推定 | 「概要」の節には，対応する詳細の節がある | 章構成 |
| `heading.intro-conclusion` | warning | 機械 | はじめに↔おわりに，緒言↔結言，序論↔結論 を対にする | 体裁 |
| `heading.parallel` | info | 推定 | 同じ階層の見出しは形をそろえる（「〜の設計」「〜の実装」と体言で並べる など） | 見出し |
| `heading.paren` | error | 機械 | 表題・見出しに括弧を使わない | 表題,見出し |
| `heading.repeat-word` | warning | 推定 | 親と子の見出しで同じ語を繰り返さない | 見出し |
| `heading.vague` | info | 推定 | 「評価実験」「実験」「考察」だけの章見出しより，内容がわかる見出しにする | 体裁 |

#### math

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `math.unreferenced` | info | 機械 | 番号付きの数式は本文で参照する（参照しないなら番号を消す） | 文章 |
| `math.variable-explained` | info | 推定 | 数式の後で変数の意味を説明する（「ここで，x は〜」） | 文章 |

#### notation

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `notation.abbrev-undefined` | warning | 推定 | 略語は初出で「拡張現実感 (AR: Augmented Reality)」のように定義する | 文章 |
| `notation.keishiki-meishi` | info | 推定 | 形式名詞・補助動詞・副詞はひらがなで書く（事→こと，時→とき，様に→ように，等→など，更に→さらに） | 文章 |
| `notation.number-unit-space` | info | 機械 | 英語の単位・語との間：数値と英単語は半角スペースで区切る（10 users） | 文章 |
| `notation.product-name` | warning | 機械 | 製品名・固有名詞は正式な表記で書く（VIVE Pro Eye，GitHub など） | 文章 |
| `notation.term-first-use` | warning | 推定 | 新しい用語は使う前に導入する（定義より前に使わない） | つながり |
| `notation.yure` | warning | 機械 | 表記揺れ（PC/パソコン，行う/行なう，ユーザ/ユーザー など）をなくす | 文章 |

#### paragraph

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `paragraph.balance` | info | 推定 | 同じ節の中で段落の長さが大きくばらついていないか | 段落 |
| `paragraph.duplicate` | info | 推定 | 近い段落で重複する内容はまとめる | 段落 |
| `paragraph.few-sentences` | warning | 機械 | 段落は3〜4文以上にする | 段落 |
| `paragraph.figure-opening` | warning | 推定 | 段落を図表の紹介（「結果を表1に示す」など）で始めない | 段落 |
| `paragraph.length` | info | 推定 | 段落の長さが極端に短い・長いものがないか | 段落 |
| `paragraph.one-sentence` | error | 機械 | 1文だけの段落を作らない（3〜4文以上で主張・根拠・まとめ） | 段落 |
| `paragraph.short-topic` | warning | 推定 | 段落の1文目が短すぎて主張になっていないものがないか | 段落 |
| `paragraph.split-enumeration` | warning | 推定 | 列挙（第1に・第2に…）を，まとめる項目と分ける項目が混ざった形で段落をまたがせない | 段落 |
| `paragraph.topic-sentence` | info | 推定 | 段落の1文目は主張（トピックセンテンス）にする：付け足しの接続詞だけで始めない | つながり |

#### paren

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `paren.balance` | warning | 機械 | 括弧・かぎ括弧の対応がとれている | 文章 |
| `paren.comma-before` | warning | 機械 | 括弧の中は取り除いても文が成り立つようにする（「, (2020)」のような書き方は不可） | 文章 |

#### punct

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `punct.ascii-in-japanese` | warning | 機械 | 日本語の直後の半角「,」「.」は全角「，」「．」にする | 文章 |
| `punct.ja-touten-kuten` | error | 機械 | 句読点をそろえる（既定は「，．」．設定 style で「、。」にもできる） | 文章 |

#### quotes

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `quotes.style` | error | 機械 | 引用符は ``…'' と書く（" や “” は使わない） | LaTeX |

#### ref

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `ref.duplicate-label` | error | 機械 | 同じラベルを2回定義しない | LaTeX |
| `ref.undefined-label` | error | 機械 | \ref の参照先ラベルが存在する | LaTeX |
| `ref.word-before` | info | 機械 | \ref の前に「図」「表」「式」「章」「節」などを付ける | LaTeX |

#### space

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `space.after-colon` | warning | 機械 | 半角コロン・セミコロンの後ろには半角スペースを入れる | 文章 |
| `space.after-comma` | warning | 機械 | 半角カンマの後ろには半角スペースを入れる | 文章 |
| `space.after-paren` | warning | 機械 | 半角「)」の後には半角スペースを入れる（カンマ・ピリオドが続く場合を除く） | 文章 |
| `space.before-paren` | warning | 機械 | 半角「(」の前には半角スペースを入れる | 文章 |

#### stats

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `stats.body-pages` | warning | 推定 | 本文の分量の目安（既定 50 ページ．-body-pages で実測値を渡せる） | 分量 |
| `stats.p-italic` | warning | 機械 | p 値の p はイタリック（$p$）にする | 文章 |
| `stats.significance-p` | info | 推定 | 「有意」と書くときは検定名・p 値を添える | 文章 |

#### structure

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `structure.empty-heading` | warning | 機械 | 見出しの直後にすぐ子見出しを置かず，導入の段落を書く | 章構成 |
| `structure.leaf-one-paragraph` | warning | 機械 | 節（subsection 以下）は複数の段落で書く | 段落 |
| `structure.sibling-balance` | info | 推定 | 同じ階層の節・項の分量（章立ての粒度）をそろえる | 章構成 |
| `structure.single-child` | error | 機械 | 子見出しがひとつだけの見出しを作らない | 章構成 |
| `structure.stage-parallel` | info | 推定 | 段階ごとの章（第1段階・第2段階，実験1・実験2 など）は構成をそろえる | 章構成 |

#### style

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `style.connective-density` | info | 推定 | 段落の大半の文が接続詞で始まっていないか | 文章 |
| `style.connective-overuse` | info | 機械 | また・さらに・しかし を章の中で使いすぎない | 文章 |
| `style.connective-repeat` | warning | 機械 | 続く文の文頭で同じ接続詞（また・さらに・しかし など）を繰り返さない | 文章 |
| `style.desumasu` | error | 機械 | 論文本文は「である」調で書き，です・ます調を混ぜない | 文章 |
| `style.double-negative` | info | 機械 | 二重否定（〜ないわけではない など）を避ける | 文章 |
| `style.ga-conj` | info | 推定 | 逆接でない「〜が，」でつなげない（一文一義） | 文章 |
| `style.kotode` | warning | 機械 | ひとつの文で「ことで」を繰り返さない | 文章 |
| `style.niokeru` | info | 機械 | 「における」「において」「に関する」「に対して」を多用しない | 文章 |
| `style.no-chain` | info | 機械 | 「の」を3回以上続けない（AのBのCのD） | 文章 |
| `style.same-ending` | info | 機械 | 同じ文末（〜である。〜である。〜である。）を続けない | 文章 |
| `style.sentence-length` | warning | 機械 | 一文一義：長すぎる文を分ける | 概要,段落 |
| `style.shikashi` | warning | 機械 | ひとつの段落で「しかし」を繰り返さない | 文章 |
| `style.soshite-ippou` | warning | 機械 | 文頭の「そして」「一方で」を多用しない | つながり |
| `style.subject-predicate` | warning | 推定 | 主語と述語を対応させる（「目的は〜することである」など） | 文章 |
| `style.taigen-dome` | info | 推定 | 本文の段落で体言止めを使わない | 文章 |
| `style.tense-abstract` | info | 推定 | アブストラクトの時制：目的は現在形，やったことと結果は過去形で統一する | 概要 |
| `style.toiu` | info | 機械 | 「という」を多用しない | 文章 |

#### symbol

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `symbol.degree` | warning | 機械 | 度は \degree（gensymb），\textdegree，$^{\circ}$ で書く | LaTeX |
| `symbol.times` | warning | 機械 | 掛け算・倍・サイズの × は $\times$ で書く | LaTeX |

#### table

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `table.hlines` | warning | 機械 | 表の罫線：上は二重線，見出しの下に一本，行の間は引かない，下に一本 | 図表 |
| `table.vrules` | error | 機械 | 表の左右の端に縦線を引かない | 図表 |
| `table.width` | info | 推定 | 表が本文の幅からはみ出さないようにする（列が多すぎないか） | 図表 |

#### tex

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `tex.cite-merge` | info | 機械 | 連続する \cite はひとつにまとめる（\cite{a,b}） | 参考文献 |
| `tex.cite-tilde` | warning | 機械 | \cite の前は ~ でつなぐ（行頭で引用番号が泣き別れないように） | LaTeX |
| `tex.etal-tilde` | warning | 機械 | et al. の後は ~ にする（et al.~） | LaTeX |
| `tex.linebreak-in-text` | warning | 機械 | 本文の段落中で \\ や \newline による強制改行をしない | 文章 |
| `tex.manual-space` | info | 機械 | 本文中の \vspace・\hspace・\newpage などの手動調整は最後に回す | 文章 |
| `tex.package-missing` | error | 機械 | 使っているコマンドのパッケージが読み込まれている | LaTeX |
| `tex.ref-tilde` | info | 機械 | 図~\ref{} のように番号の前は ~ でつなぐ（英語の Fig.~\ref など） | LaTeX |

#### title

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `title.cover-subadvisor` | info | 推定 | 表紙に副指導教員が書かれている | 表題 |
| `title.length` | info | 推定 | 表題はキーワードを過不足なく入れ，長すぎ・短すぎ（範囲が広すぎ）にしない | 表題 |
| `title.linebreak` | info | 推定 | 表題の改行は単語の切れ目で入れる | 表題 |

#### units

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `units.percent` | info | 機械 | パーセントも \SI{20}{\percent} などで統一する | 文章 |
| `units.siunitx` | warning | 機械 | 数値と単位は siunitx の \SI{20}{nm}（\qty）で書く | 文章 |

#### url

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `url.bare` | warning | 機械 | URL は \url{} で書く | LaTeX |

#### wording

| ID | 重さ | 判定 | 内容 | 分類 |
|---|---|---|---|---|
| `wording.chouon` | warning | 推定 | 3音以上のカタカナ語は末尾の長音を省く（エレベータ），2音以下は付ける（カー） | 文章 |
| `wording.colloquial` | warning | 機械 | 話し言葉（なので・すごく・とても・ちゃんと など）を使わない | 文章 |
| `wording.confusable` | warning | 機械 | 有意/優位，偏在/遍在 などの取り違え | 文章 |
| `wording.dekiru` | info | 推定 | 「できる」の使いすぎ・主体があいまいな「できる」に注意 | 文章 |
| `wording.dup-char` | warning | 機械 | 「のの」「をを」「がが」のような助詞の重複や同じ語の繰り返し | 文章 |
| `wording.first-person` | info | 機械 | 一人称は使わず，共著の仕事は「筆者ら」と書く | 文章 |
| `wording.hiragana` | error | 機械 | 出来る・の為・〜毎に・予め・全て・但し・又 はひらがなで書く | 文章 |
| `wording.hitotsu` | info | 機械 | 「1つ」「2つ」は「ひとつ」「ふたつ」にする | 文章 |
| `wording.inuki` | warning | 機械 | い抜き言葉（〜してる・〜てる）を使わない | 文章 |
| `wording.juugen` | warning | 機械 | 重言（アプリケーションへの応用，まず最初に，違和感を感じる など）を避ける | 体裁 |
| `wording.kanou-sei` | warning | 機械 | アブストラクトでは「〜の可能性」ではなく「〜が示唆されている」と書く | 概要 |
| `wording.kansuji` | warning | 推定 | 数はアラビア数字で書く（一石二鳥のような慣用句は漢数字） | 文章 |
| `wording.katakana-english` | info | 推定 | 安易なカタカナ英語を避ける（スピードアップ→高速化，シンプル→簡潔 など） | 体裁 |
| `wording.nakaguro` | info | 推定 | 並列の名詞は中黒「・」でつなぐ | 文章 |
| `wording.omou` | warning | 機械 | 「〜と思う」「〜たいと思う」は論文では使わない | 文章 |
| `wording.ranuki` | error | 機械 | ら抜き言葉（見れる・来れる・食べれる など）を使わない | 文章 |
| `wording.redundant` | warning | 機械 | 「することができる」→「できる」，「〜を行う」の冗長表現を避ける | 文章 |
| `wording.virtual` | warning | 機械 | virtual の訳は「仮想」ではなく「バーチャル」にする | 文章 |
| `wording.wo-okonau` | info | 機械 | 「〜を行う」「〜の確認を行った」は「〜する」「〜した」で十分なことが多い | 体裁 |

重さは `error`（直すべきもの）・`warning`（たいてい直したほうがよいもの）・`info`（目安）の3段階です。判定の「推定」は文の形や語から推し量っているので，外れることがあります。

## 開発

```sh
go vet ./...
go test ./...
go run ./cmd/thesis-lint examples/bad/main.tex   # わざと誤りを入れた見本
go run ./cmd/thesis-lint examples/good/main.tex  # エラーが出ない見本
```

ルールは `internal/lint/rules_*.go` に `register(&Rule{...})` で並んでいます。語のリストやしきい値は `internal/lint/default_config.json` にあります。

### リリース

GitHub の Actions タブで `release` ワークフローを選び，「Run workflow」から上げるバージョンの種類（patch / minor / major）を選んで実行します。main ブランチからだけ実行できます。次のバージョン番号は [svu](https://github.com/caarlos0/svu) が決めてタグを打ち，[GoReleaser](https://goreleaser.com/) が各 OS 向けのバイナリを作ってリリースに付けます。`v*` のタグを push しても同じように動きます。

## ライセンス

MIT
