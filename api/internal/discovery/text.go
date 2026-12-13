// Package discovery implements feed recommendations (docs/design.md 4.7):
// interest extraction, candidate collection from link analysis, blogrolls and
// optional external sources, feed detection and scoring.
package discovery

import (
	"math"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/ikawaha/kagome-dict/ipa"
	"github.com/ikawaha/kagome/v2/tokenizer"
)

// Tokenizer splits text into interest terms (docs/design.md 4.7.4):
// Japanese nouns (general, proper, sahen) with consecutive nouns joined into
// compounds, and lowercase English words without stop words.
type Tokenizer struct {
	t *tokenizer.Tokenizer
}

var (
	tokOnce sync.Once
	tok     *Tokenizer
	tokErr  error
)

// DefaultTokenizer returns a shared tokenizer; the IPA dictionary is loaded once.
func DefaultTokenizer() (*Tokenizer, error) {
	tokOnce.Do(func() {
		t, err := tokenizer.New(ipa.Dict(), tokenizer.OmitBosEos())
		if err != nil {
			tokErr = err
			return
		}
		tok = &Tokenizer{t: t}
	})
	return tok, tokErr
}

// Terms returns the terms of text in order of appearance (with repeats).
func (z *Tokenizer) Terms(text string) []string {
	var out []string
	var compound strings.Builder
	flush := func() {
		if compound.Len() > 0 {
			if w := compound.String(); keepJapanese(w) {
				out = append(out, w)
			}
			compound.Reset()
		}
	}
	for _, tk := range z.t.Analyze(text, tokenizer.Search) {
		surface := tk.Surface
		if isASCIIWord(surface) {
			flush()
			if w := strings.ToLower(surface); keepEnglish(w) {
				out = append(out, w)
			}
			continue
		}
		pos := tk.POS()
		if len(pos) >= 2 && pos[0] == "名詞" && (pos[1] == "一般" || pos[1] == "固有名詞" || pos[1] == "サ変接続") && !hasASCIILetter(surface) {
			compound.WriteString(surface)
			continue
		}
		flush()
	}
	flush()
	return out
}

func isASCIIWord(s string) bool {
	if s == "" {
		return false
	}
	letter := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			letter = true
		case r >= '0' && r <= '9', r == '+', r == '#', r == '.', r == '-', r == '_':
		default:
			return false
		}
	}
	return letter
}

func hasASCIILetter(s string) bool {
	for _, r := range s {
		if r < utf8.RuneSelf && unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

func keepJapanese(w string) bool {
	if utf8.RuneCountInString(w) < 2 || isNumeric(w) || japaneseStopWords[w] {
		return false
	}
	// Drop terms made only of symbols or kana particles left by the analyzer.
	for _, r := range w {
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hiragana, r) || unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

func keepEnglish(w string) bool {
	w = strings.Trim(w, ".-_")
	return len(w) >= 2 && !isNumeric(w) && !englishStopWords[w]
}

func isNumeric(w string) bool {
	for _, r := range w {
		if !unicode.IsDigit(r) && r != '.' && r != ',' && r != '-' && !unicode.Is(unicode.Nd, r) {
			return false
		}
	}
	return true
}

var japaneseStopWords = setOf(
	"こと", "ため", "もの", "よう", "これ", "それ", "あれ", "どれ", "ここ", "そこ", "どこ", "とき", "ところ", "ほか", "など",
	"今回", "今日", "本日", "昨日", "明日", "今年", "今月", "今週", "場合", "記事", "紹介", "以下", "以上", "予定", "必要",
	"可能", "利用", "使用", "対応", "実施", "開始", "提供", "公開", "方法", "問題", "内容", "情報", "関連", "一覧", "詳細",
	"確認", "発表", "追加", "更新", "変更", "掲載", "投稿", "最新", "人気", "話題", "まとめ", "お知らせ", "ニュース",
	"感じ", "自分", "みんな", "皆さん", "全部", "一部", "部分", "結果", "理由", "意味", "状態", "時間", "時期", "最近",
)

var englishStopWords = setOf(
	"a", "about", "above", "after", "again", "against", "all", "also", "am", "an", "and", "any", "are", "as", "at",
	"be", "because", "been", "before", "being", "below", "between", "both", "but", "by", "can", "could", "did", "do",
	"does", "doing", "down", "during", "each", "few", "for", "from", "further", "get", "got", "had", "has", "have",
	"having", "he", "her", "here", "hers", "herself", "him", "himself", "his", "how", "however", "i", "if", "in", "into",
	"is", "it", "its", "itself", "just", "let", "like", "made", "make", "many", "may", "me", "more", "most", "much", "must",
	"my", "myself", "new", "no", "nor", "not", "now", "of", "off", "on", "once", "one", "only", "or", "other", "our",
	"ours", "ourselves", "out", "over", "own", "read", "same", "she", "should", "so", "some", "such", "than", "that",
	"the", "their", "theirs", "them", "themselves", "then", "there", "these", "they", "this", "those", "through", "to",
	"too", "two", "under", "until", "up", "us", "use", "used", "using", "very", "via", "was", "way", "we", "were",
	"what", "when", "where", "which", "while", "who", "whom", "why", "will", "with", "would", "year", "you", "your",
	"yours", "yourself", "yourselves", "http", "https", "www", "com", "html", "amp", "nbsp", "posted", "post", "blog",
	"today", "week", "day", "time", "first", "last", "next", "see", "via", "want", "need", "know", "think", "good",
	"great", "best", "even", "still", "well", "back", "going", "say", "says", "said", "per", "etc", "vs",
)

func setOf(ws ...string) map[string]bool {
	m := make(map[string]bool, len(ws))
	for _, w := range ws {
		m[w] = true
	}
	return m
}

// Corpus holds document frequencies for IDF.
type Corpus struct {
	N  int
	DF map[string]int
}

// NewCorpus builds document frequencies from tokenized documents.
func NewCorpus(docs [][]string) *Corpus {
	c := &Corpus{N: len(docs), DF: map[string]int{}}
	for _, d := range docs {
		seen := map[string]bool{}
		for _, t := range d {
			if !seen[t] {
				seen[t] = true
				c.DF[t]++
			}
		}
	}
	return c
}

// IDF is the smoothed inverse document frequency ln((1+N)/(1+df)) + 1.
func (c *Corpus) IDF(term string) float64 {
	if c == nil {
		return 1
	}
	return math.Log(float64(1+c.N)/float64(1+c.DF[term])) + 1
}

// WeightedDoc is a tokenized document with a weight (read 1.5, starred 3.0,
// unread 1.0).
type WeightedDoc struct {
	Terms  []string
	Weight float64
}

// TermScore is a scored term.
type TermScore struct {
	Term  string
	Score float64
}

// TFIDF returns term scores: weighted term frequency times IDF.
func TFIDF(docs []WeightedDoc, c *Corpus) map[string]float64 {
	tf := map[string]float64{}
	for _, d := range docs {
		for _, t := range d.Terms {
			tf[t] += d.Weight
		}
	}
	for t, v := range tf {
		tf[t] = v * c.IDF(t)
	}
	return tf
}

// TopTerms returns the n highest scores, normalized so that the top is 1.0.
// Ties are broken by term for determinism.
func TopTerms(scores map[string]float64, n int) []TermScore {
	out := make([]TermScore, 0, len(scores))
	for t, s := range scores {
		if s > 0 {
			out = append(out, TermScore{Term: t, Score: s})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Term < out[j].Term
	})
	if len(out) > n {
		out = out[:n]
	}
	if len(out) > 0 {
		top := out[0].Score
		for i := range out {
			out[i].Score /= top
		}
	}
	return out
}
