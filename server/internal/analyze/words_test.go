package analyze

import (
	"reflect"
	"testing"
)

func TestLemmatizeIrregularVerbs(t *testing.T) {
	cases := map[string]string{
		// be / have / do
		"was": "be", "were": "be", "been": "be", "being": "be", "am": "be", "is": "be", "are": "be",
		"has": "have", "had": "have", "did": "do", "does": "do",
		// design list
		"went": "go", "gone": "go", "made": "make", "took": "take", "taken": "take", "came": "come",
		"saw": "see", "seen": "see", "said": "say", "got": "get", "gotten": "get", "gave": "give",
		"given": "give", "found": "find", "thought": "think", "told": "tell", "became": "become",
		"left": "leave", "felt": "feel", "brought": "bring", "began": "begin", "begun": "begin",
		"kept": "keep", "held": "hold", "wrote": "write", "written": "write", "stood": "stand",
		"heard": "hear", "meant": "mean", "met": "meet", "ran": "run", "paid": "pay", "sat": "sit",
		"spoke": "speak", "spoken": "speak", "led": "lead", "grew": "grow", "grown": "grow",
		"lost": "lose", "fell": "fall", "fallen": "fall", "sent": "send", "built": "build",
		"understood": "understand", "drew": "draw", "drawn": "draw", "broke": "break",
		"broken": "break", "spent": "spend",
		// unchanged irregulars
		"cut": "cut", "put": "put", "set": "set", "read": "read",
		// common extras
		"children": "child", "men": "man", "women": "woman", "people": "person", "feet": "foot",
		"teeth": "tooth", "mice": "mouse", "knives": "knife", "leaves": "leaf", "lives": "life",
		"bought": "buy", "caught": "catch", "taught": "teach", "sold": "sell", "won": "win",
		"flew": "fly", "drove": "drive", "ate": "eat", "slept": "sleep", "threw": "throw",
		"knew": "know", "wore": "wear", "chose": "choose", "born": "bear",
	}
	for input, want := range cases {
		if got := Lemmatize(input); got != want {
			t.Errorf("Lemmatize(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestLemmatizeRegularSuffixes(t *testing.T) {
	cases := map[string]string{
		// -ies / -ied -> y
		"studies": "study", "cities": "city", "babies": "baby", "stories": "story",
		"tries": "try", "flies": "fly", "carries": "carry", "worried": "worry",
		"married": "marry", "hurried": "hurry", "replied": "reply", "copied": "copy",
		// -ed
		"abandoned": "abandon", "used": "use", "lived": "live", "moved": "move",
		"liked": "like", "played": "play", "stopped": "stop", "planned": "plan",
		"dropped": "drop", "preferred": "prefer", "needed": "need", "called": "call",
		"helped": "help", "watched": "watch", "opened": "open", "created": "create",
		"decided": "decide", "provided": "provide", "included": "include",
		"changed": "change", "agreed": "agree", "visited": "visit", "wanted": "want",
		"started": "start", "finished": "finish", "answered": "answer",
		"occurred": "occur", "admitted": "admit", "travelled": "travel",
		// -ing
		"running": "run", "swimming": "swim", "sitting": "sit", "getting": "get",
		"stopping": "stop", "planning": "plan", "beginning": "begin", "making": "make",
		"taking": "take", "writing": "write", "giving": "give", "coming": "come",
		"having": "have", "using": "use", "living": "live", "moving": "move",
		"playing": "play", "studying": "study", "trying": "try", "carrying": "carry",
		"watching": "watch", "helping": "help", "learning": "learn", "listening": "listen",
		"opening": "open", "closing": "close", "changing": "change", "becoming": "become",
		"leaving": "leave", "believing": "believe", "building": "build", "meeting": "meet",
		"meaning": "mean", "feeling": "feel", "painting": "paint", "calling": "call",
		"telling": "tell", "falling": "fall", "passing": "pass", "missing": "miss",
		"interesting": "interest", "exciting": "excite", "boring": "bore",
		// -s / -es
		"plans": "plan", "words": "word", "books": "book", "days": "day", "ideas": "idea",
		"students": "student", "watches": "watch", "boxes": "box", "classes": "class",
		"buses": "bus", "dishes": "dish", "goes": "go", "does": "do", "uses": "use",
		"houses": "house", "phrases": "phrase", "rises": "rise", "closes": "close",
		"chooses": "choose", "realizes": "realize", "tomatoes": "tomato", "heroes": "hero",
		"shoes": "shoe",
		// words that must stay intact
		"morning": "morning", "evening": "evening", "thing": "thing", "things": "thing",
		"king": "king", "spring": "spring", "bring": "bring", "sing": "sing",
		"willing": "willing", "outstanding": "outstanding", "sibling": "sibling",
		"news": "news", "lens": "lens", "series": "series", "species": "species",
		"physics": "physics", "famous": "famous", "dangerous": "dangerous",
		"various": "various", "status": "status", "focus": "focus", "campus": "campus",
		"analysis": "analysis", "class": "class", "business": "business",
		"need": "need", "seed": "seed", "feed": "feed", "speed": "speed",
		"proceed": "proceed", "succeed": "succeed", "exceed": "exceed",
		"hundred": "hundred", "indeed": "indeed", "bed": "bed", "red": "red",
		// plain words are returned unchanged
		"apple": "apple", "book": "book", "language": "language", "happy": "happy",
	}
	for input, want := range cases {
		if got := Lemmatize(input); got != want {
			t.Errorf("Lemmatize(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestLemmatizeIsIdempotent(t *testing.T) {
	words := []string{"abandoned", "studies", "running", "went", "children", "watches",
		"used", "making", "cities", "travelling", "buses", "famous", "morning", "built"}
	for _, w := range words {
		once := Lemmatize(w)
		if twice := Lemmatize(once); twice != once {
			t.Errorf("Lemmatize is not idempotent for %q: %q -> %q", w, once, twice)
		}
	}
}

func TestExtractWords(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []string
	}{
		{
			name: "design example",
			text: "They abandoned the plan yesterday.",
			want: []string{"abandon", "plan", "yesterday"},
		},
		{
			name: "stopwords removed",
			text: "The cat and the dog are playing in the garden.",
			want: []string{"cat", "dog", "play", "garden"},
		},
		{
			name: "possessive stripped",
			text: "Tom's book is on the teacher's desk.",
			want: []string{"tom", "book", "teacher", "desk"},
		},
		{
			name: "contractions",
			text: "I don't know what they're doing.",
			want: []string{"know"},
		},
		{
			name: "irregular lemmas",
			text: "The children were playing happily in the garden.",
			want: []string{"child", "play", "happily", "garden"},
		},
		{
			name: "minimum length two",
			text: "I am a boy in the class.",
			want: []string{"boy", "class"},
		},
		{
			name: "deduplicated in first-occurrence order",
			text: "Plans plan planned planning.",
			want: []string{"plan"},
		},
		{
			name: "numbers ignored",
			text: "We have 3 apples and 2 bananas.",
			want: []string{"apple", "banana"},
		},
		{
			name: "chinese mixed with english",
			text: "这是 apple 和 banana。",
			want: []string{"apple", "banana"},
		},
		{
			name: "hyphenated words split",
			text: "A well-known writer wrote a best-seller.",
			want: []string{"know", "writer", "write", "best", "seller"},
		},
		{
			name: "uppercase lowered",
			text: "APPLE Apple aPpLe",
			want: []string{"apple"},
		},
		{
			name: "empty text",
			text: "",
			want: []string{},
		},
		{
			name: "only stopwords and punctuation",
			text: "The a an is are to of and ... !!!",
			want: []string{},
		},
		{
			name: "curly apostrophe",
			text: "It’s the student’s idea.",
			want: []string{"student", "idea"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ExtractWords(tc.text)
			if got == nil {
				t.Fatalf("ExtractWords returned nil, want non-nil slice")
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ExtractWords(%q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}

func TestExtractWordsStopwordList(t *testing.T) {
	// A representative sample of the stopword list from the design document.
	text := "a an the is are was were be been being am do does did have has had and or but if then so of to in on at for with from by as that this these those it its he she they we you i me him her them us my your his our their not no yes will would can could may might must should shall there here when where who whom which what why how"
	if got := ExtractWords(text); len(got) != 0 {
		t.Fatalf("stopwords leaked: %v", got)
	}
}

func TestNormalizeWord(t *testing.T) {
	cases := map[string]string{
		"Abandoned":   "abandon",
		"PLANS":       "plan",
		"children":    "child",
		"studying":    "study",
		"abandon!":    "abandon",
		"  running  ": "run",
		"it's":        "it",
		"don't":       "do",
		"went":        "go",
		"watches":     "watch",
		"user's":      "user",
		"":            "",
		"   ":         "",
		"12345":       "",
		"...":         "",
		"中文":          "",
	}
	for input, want := range cases {
		if got := NormalizeWord(input); got != want {
			t.Errorf("NormalizeWord(%q) = %q, want %q", input, got, want)
		}
	}
}
