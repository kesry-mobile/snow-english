package analyze

import (
	"reflect"
	"testing"
)

func TestSplitSentencesBasic(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []string
	}{
		{
			name: "english punctuation kept",
			text: "I like apples. Do you like bananas? Yes!",
			want: []string{"I like apples.", "Do you like bananas?", "Yes!"},
		},
		{
			name: "chinese punctuation",
			text: "今天天气很好。我们去公园吧！好吗？",
			want: []string{"今天天气很好。", "我们去公园吧！", "好吗？"},
		},
		{
			name: "mixed punctuation",
			text: "He is a doctor。She is a nurse！Really?",
			want: []string{"He is a doctor。", "She is a nurse！", "Really?"},
		},
		{
			name: "no trailing punctuation",
			text: "This is a sentence without a period",
			want: []string{"This is a sentence without a period"},
		},
		{
			name: "empty",
			text: "",
			want: nil,
		},
		{
			name: "whitespace only",
			text: "  \n\t  ",
			want: nil,
		},
		{
			name: "pure symbol sentences dropped",
			text: "Hello!!! ... ???",
			want: []string{"Hello!!!"},
		},
		{
			name: "newlines around punctuated sentences",
			text: "First sentence.\nSecond sentence.\n\nThird sentence.",
			want: []string{"First sentence.", "Second sentence.", "Third sentence."},
		},
		{
			name: "wrapped lines without punctuation are joined",
			text: "First line\nsecond line.",
			want: []string{"First line second line."},
		},
		{
			name: "newlines inside a sentence collapse to spaces",
			text: "This is a\nwrapped sentence. Next one.",
			want: []string{"This is a wrapped sentence.", "Next one."},
		},
		{
			name: "repeated punctuation kept together",
			text: "What?! Really!! Yes...",
			want: []string{"What?!", "Really!!", "Yes..."},
		},
		{
			name: "multiple spaces collapsed",
			text: "Hello    world.   How   are you?",
			want: []string{"Hello world.", "How are you?"},
		},
		{
			name: "semicolon is not a sentence boundary",
			text: "He came; he saw; he conquered.",
			want: []string{"He came; he saw; he conquered."},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SplitSentences(tc.text)
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("SplitSentences(%q) = %#v, want %#v", tc.text, got, tc.want)
			}
		})
	}
}

func TestSplitSentencesAbbreviationsAndDecimals(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []string
	}{
		{
			name: "titles",
			text: "Mr. Smith met Dr. Jones. Mrs. Brown stayed with Ms. Green.",
			want: []string{"Mr. Smith met Dr. Jones.", "Mrs. Brown stayed with Ms. Green."},
		},
		{
			name: "etc and e.g. and i.e.",
			text: "They bought apples, oranges, etc. and left. We studied e.g. birds, i.e. animals, etc. Then we went home.",
			want: []string{
				"They bought apples, oranges, etc. and left.",
				"We studied e.g. birds, i.e. animals, etc.",
				"Then we went home.",
			},
		},
		{
			name: "sentence-final etc before new sentence",
			text: "They sell fruit, vegetables, etc. The shop is open daily.",
			want: []string{"They sell fruit, vegetables, etc.", "The shop is open daily."},
		},
		{
			name: "decimals",
			text: "The price is 3.14 dollars. Pi is about 3.14159.",
			want: []string{"The price is 3.14 dollars.", "Pi is about 3.14159."},
		},
		{
			name: "initials",
			text: "J. K. Rowling wrote Harry Potter. She is famous.",
			want: []string{"J. K. Rowling wrote Harry Potter.", "She is famous."},
		},
		{
			name: "time abbreviations",
			text: "The meeting starts at 9 a.m. and ends at 5 p.m. Please be on time.",
			want: []string{"The meeting starts at 9 a.m. and ends at 5 p.m.", "Please be on time."},
		},
		{
			name: "no abbreviation followed by number",
			text: "No. 5 is the answer. I said no. Then I left.",
			want: []string{"No. 5 is the answer.", "I said no.", "Then I left."},
		},
		{
			name: "company suffix",
			text: "He works at Acme Inc. is in New York.",
			want: []string{"He works at Acme Inc. is in New York."},
		},
		{
			name: "company suffix before new sentence",
			text: "He works at Acme Inc. Then he moved to Beta Ltd. They are happy.",
			want: []string{"He works at Acme Inc.", "Then he moved to Beta Ltd.", "They are happy."},
		},
		{
			name: "abbreviation at end of text",
			text: "He works at Acme Inc.",
			want: []string{"He works at Acme Inc."},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SplitSentences(tc.text)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("SplitSentences(%q) = %#v, want %#v", tc.text, got, tc.want)
			}
		})
	}
}

func TestSplitSentencesQuotes(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []string
	}{
		{
			name: "quote ends sentence",
			text: `He said, "I am fine." Then he left.`,
			want: []string{`He said, "I am fine."`, "Then he left."},
		},
		{
			name: "dialogue tag continues sentence",
			text: `"Hello!" she said. "How are you?"`,
			want: []string{`"Hello!" she said.`, `"How are you?"`},
		},
		{
			name: "question in quote",
			text: `She asked, "Are you ready?" I nodded.`,
			want: []string{`She asked, "Are you ready?"`, "I nodded."},
		},
		{
			name: "chinese quotes",
			text: "他说：“我很好。”然后他离开了。",
			want: []string{"他说：“我很好。”", "然后他离开了。"},
		},
		{
			name: "parenthetical question",
			text: "Is he coming (today?) We will see.",
			want: []string{"Is he coming (today?)", "We will see."},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SplitSentences(tc.text)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("SplitSentences(%q) = %#v, want %#v", tc.text, got, tc.want)
			}
		})
	}
}

func TestSplitTranslations(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []string
	}{
		{"two chinese sentences", "他们昨天放弃了这个计划。他们今天又讨论了一次。", []string{"他们昨天放弃了这个计划。", "他们今天又讨论了一次。"}},
		{"mixed punctuation", "第一句！第二句？第三句；", []string{"第一句！", "第二句？", "第三句；"}},
		{"single sentence", "他们昨天放弃了这个计划。", []string{"他们昨天放弃了这个计划。"}},
		{"ascii punctuation", "First. Second! Third?", []string{"First.", "Second!", "Third?"}},
		{"decimal not split", "圆周率约为 3.14，这是一个近似值。", []string{"圆周率约为 3.14，这是一个近似值。"}},
		{"empty", "", nil},
		{"newlines are whitespace", "第一段\n第二段。", []string{"第一段 第二段。"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := splitTranslations(tc.text)
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("splitTranslations(%q) = %#v, want %#v", tc.text, got, tc.want)
			}
		})
	}
}

func TestAnalyzeSegmentsAlignment(t *testing.T) {
	t.Run("single sentence uses whole translation", func(t *testing.T) {
		got := AnalyzeSegments([]Segment{{Text: "They abandoned the plan yesterday.", Translation: "他们昨天放弃了这个计划。"}})
		if len(got) != 1 {
			t.Fatalf("got %d sentences, want 1", len(got))
		}
		if got[0].Text != "They abandoned the plan yesterday." || got[0].Translation != "他们昨天放弃了这个计划。" {
			t.Fatalf("unexpected sentence: %+v", got[0])
		}
		if len(got[0].Words) != 3 || got[0].Words[0] != "abandon" {
			t.Fatalf("unexpected words: %v", got[0].Words)
		}
		if len(got[0].Grammar) == 0 || got[0].Grammar[0].Code != "past_simple" {
			t.Fatalf("unexpected grammar: %+v", got[0].Grammar)
		}
	})

	t.Run("multi sentence aligned by count", func(t *testing.T) {
		got := AnalyzeSegments([]Segment{{
			Text:        "I like apples. She likes bananas.",
			Translation: "我喜欢苹果。她喜欢香蕉。",
		}})
		if len(got) != 2 {
			t.Fatalf("got %d sentences, want 2", len(got))
		}
		if got[0].Translation != "我喜欢苹果。" || got[1].Translation != "她喜欢香蕉。" {
			t.Fatalf("translations not aligned: %+v", got)
		}
	})

	t.Run("mismatched translation count falls back to first", func(t *testing.T) {
		got := AnalyzeSegments([]Segment{{
			Text:        "I like apples. She likes bananas.",
			Translation: "我喜欢苹果，她喜欢香蕉。",
		}})
		if len(got) != 2 {
			t.Fatalf("got %d sentences, want 2", len(got))
		}
		if got[0].Translation != "我喜欢苹果，她喜欢香蕉。" || got[1].Translation != "" {
			t.Fatalf("unexpected fallback translations: %+v", got)
		}
	})

	t.Run("empty translation", func(t *testing.T) {
		got := AnalyzeSegments([]Segment{{Text: "I like apples. She likes bananas."}})
		if len(got) != 2 || got[0].Translation != "" || got[1].Translation != "" {
			t.Fatalf("unexpected result: %+v", got)
		}
	})

	t.Run("multiple segments flattened in order", func(t *testing.T) {
		got := AnalyzeSegments([]Segment{
			{Text: "First sentence.", Translation: "第一句。"},
			{Text: "   ", Translation: "空段落。"},
			{Text: "Second sentence. Third sentence.", Translation: "第二句。第三句。"},
		})
		if len(got) != 3 {
			t.Fatalf("got %d sentences, want 3: %+v", len(got), got)
		}
		if got[0].Text != "First sentence." || got[1].Text != "Second sentence." || got[2].Text != "Third sentence." {
			t.Fatalf("unexpected order: %+v", got)
		}
		if got[1].Translation != "第二句。" || got[2].Translation != "第三句。" {
			t.Fatalf("unexpected translations: %+v", got)
		}
	})

	t.Run("empty and symbol-only input", func(t *testing.T) {
		if got := AnalyzeSegments(nil); len(got) != 0 {
			t.Fatalf("expected no sentences, got %+v", got)
		}
		if got := AnalyzeSegments([]Segment{{Text: "..."}}); len(got) != 0 {
			t.Fatalf("expected no sentences for symbols, got %+v", got)
		}
	})

	t.Run("grammar and words are never nil", func(t *testing.T) {
		got := AnalyzeSegments([]Segment{{Text: "Hello."}})
		if len(got) != 1 {
			t.Fatalf("got %d sentences, want 1", len(got))
		}
		if got[0].Grammar == nil || got[0].Words == nil {
			t.Fatalf("nil slices in analysis: %+v", got[0])
		}
	})
}
