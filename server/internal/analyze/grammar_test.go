package analyze

import (
	"testing"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

func findHit(hits []model.GrammarHit, code string) (model.GrammarHit, bool) {
	for _, h := range hits {
		if h.Code == code {
			return h, true
		}
	}
	return model.GrammarHit{}, false
}

func codesOf(hits []model.GrammarHit) []string {
	out := make([]string, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.Code)
	}
	return out
}

// assertRule checks positive (hit with expected evidence) and negative
// (no hit) inputs for one grammar code.
func assertRule(t *testing.T, code string, positives map[string]string, negatives []string) {
	t.Helper()
	for sentence, wantEvidence := range positives {
		hits := DetectGrammar(sentence)
		hit, ok := findHit(hits, code)
		if !ok {
			t.Errorf("%s: DetectGrammar(%q) did not match; hits=%v", code, sentence, codesOf(hits))
			continue
		}
		if hit.Evidence != wantEvidence {
			t.Errorf("%s: DetectGrammar(%q) evidence = %q, want %q", code, sentence, hit.Evidence, wantEvidence)
		}
		if hit.Label == "" || hit.Explanation == "" {
			t.Errorf("%s: hit is missing label/explanation: %+v", code, hit)
		}
	}
	for _, sentence := range negatives {
		hits := DetectGrammar(sentence)
		if hit, ok := findHit(hits, code); ok {
			t.Errorf("%s: DetectGrammar(%q) unexpectedly matched with evidence %q", code, sentence, hit.Evidence)
		}
	}
}

func TestDetectGrammarPresentContinuous(t *testing.T) {
	assertRule(t, "present_continuous",
		map[string]string{
			"She is reading a book.":        "is reading",
			"They are playing football.":    "are playing",
			"I am writing a letter.":        "am writing",
			"He is not sleeping.":           "is sleeping",
			"She is always helping others.": "is helping",
			"SHE IS READING A BOOK.":        "is reading",
		},
		[]string{
			"She reads a book.",
			"The book is interesting.",
			"They played football.",
			"She was reading.",
			"He is a teacher.",
		},
	)
}

func TestDetectGrammarPresentPerfect(t *testing.T) {
	assertRule(t, "present_perfect",
		map[string]string{
			"I have finished my homework.":        "have finished",
			"She has already left.":               "has left",
			"He has been to Beijing.":             "has been",
			"They have lived here for ten years.": "have lived",
			"I've finished my work.":              "have finished",
			"She hasn't come back yet.":           "has come",
		},
		[]string{
			"I finished my homework.",
			"I have a book.",
			"She has to go.",
			"They had finished before we arrived.",
		},
	)
}

func TestDetectGrammarPastPerfect(t *testing.T) {
	assertRule(t, "past_perfect",
		map[string]string{
			"She had left before I arrived.":      "had left",
			"They had already finished the work.": "had finished",
			"I had never seen such a view.":       "had seen",
			"He had been there before.":           "had been",
		},
		[]string{
			"She left before I arrived.",
			"She has left.",
			"I had a dream last night.",
			"He had to go.",
		},
	)
}

func TestDetectGrammarPastContinuous(t *testing.T) {
	assertRule(t, "past_continuous",
		map[string]string{
			"They were playing football.":     "were playing",
			"I was watching TV at that time.": "was watching",
			"She was not listening.":          "was listening",
			"We were having dinner.":          "were having",
		},
		[]string{
			"They played football.",
			"I am watching TV.",
			"It was built in 1990.",
			"She was tired.",
		},
	)
}

func TestDetectGrammarPastSimple(t *testing.T) {
	assertRule(t, "past_simple",
		map[string]string{
			"They abandoned the plan yesterday.": "abandoned",
			"I was tired yesterday.":             "was",
			"She went home late.":                "went",
			"I had a dream last night.":          "had",
			"Did you see him?":                   "did",
			"We studied English last year.":      "studied",
			"He did not come.":                   "did",
		},
		[]string{
			"They abandon the plan.",
			"She has finished.",
			"I have finished.",
			"It was built in 1990.",
			"They were playing football.",
			"She had left.",
			"I am tired.",
		},
	)
}

func TestDetectGrammarFuture(t *testing.T) {
	assertRule(t, "future",
		map[string]string{
			"I will go to school tomorrow.": "will go",
			"She is going to study abroad.": "is going to",
			"They are going to move.":       "are going to",
			"We will not give up.":          "will give",
			"It'll rain tomorrow.":          "will rain",
		},
		[]string{
			"I went to school yesterday.",
			"She studies abroad.",
			"I am going home.",
		},
	)
}

func TestDetectGrammarPassiveVoice(t *testing.T) {
	assertRule(t, "passive_voice",
		map[string]string{
			"The bridge was built in 1990.":         "was built",
			"English is spoken all over the world.": "is spoken",
			"The work has been done.":               "been done",
			"The room is being cleaned.":            "being cleaned",
			"These books are written for children.": "are written",
			"The problem must be solved.":           "be solved",
		},
		[]string{
			"I am tired.",
			"Nobody was interested in the plan.",
			"She is a teacher.",
			"He has finished the work.",
			"They were playing football.",
		},
	)
}

func TestDetectGrammarModalVerbs(t *testing.T) {
	assertRule(t, "modal_verbs",
		map[string]string{
			"You should study harder.":  "should study",
			"Can you swim?":             "can you",
			"We must not give up.":      "must give",
			"She could play the piano.": "could play",
			"You ought to apologize.":   "ought to",
			"He may come later.":        "may come",
			"I can't believe it.":       "can believe",
		},
		[]string{
			"I studied hard.",
			"Will you go with me?",
			"He goes to school.",
		},
	)
}

func TestDetectGrammarRelativeClause(t *testing.T) {
	assertRule(t, "relative_clause",
		map[string]string{
			"The book that I bought is interesting.":    "that",
			"The man who lives next door is a teacher.": "who",
			"This is the house where I was born.":       "where",
			"The day when we met was sunny.":            "when",
			"She is the girl whose father is a doctor.": "whose",
			"The pen which is on the desk is mine.":     "which",
			"The teacher whom we all like retired.":     "whom",
		},
		[]string{
			"I think that he is right.",
			"When I arrived, he left.",
			"Who are you?",
			"Which book do you want?",
			"I know the answer.",
			"So that everyone could hear, she spoke loudly.",
		},
	)
}

func TestDetectGrammarObjectClause(t *testing.T) {
	assertRule(t, "object_clause",
		map[string]string{
			"I think that he is right.":           "think that",
			"She asked me if I knew the answer.":  "asked me if",
			"I don't know what to do.":            "know what",
			"I wonder whether he will come.":      "wonder whether",
			"He told me that he was busy.":        "told me that",
			"We believe that hard work pays off.": "believe that",
			"Do you know where he lives?":         "know where",
		},
		[]string{
			"I know the man.",
			"I know the man who lives here.",
			"She wants to go home.",
			"The book that I read was good.",
		},
	)
}

func TestDetectGrammarAdverbialClause(t *testing.T) {
	assertRule(t, "adverbial_clause",
		map[string]string{
			"Because it rained, we stayed at home.":         "because",
			"Although he is young, he is wise.":             "although",
			"If you work hard, you will succeed.":           "if",
			"He left as soon as she arrived.":               "as soon as",
			"She spoke loudly so that everyone could hear.": "so that",
			"Even though it was late, he continued.":        "even though",
			"Wait until he comes back.":                     "until",
			"I will call you when I arrive.":                "when",
			"Unless you hurry, you will be late.":           "unless",
		},
		[]string{
			"I like apples.",
			"I wonder if he will come.",
			"I go to school by bus.",
			"Because of the rain, we stayed home.",
		},
	)
}

func TestDetectGrammarInfinitive(t *testing.T) {
	assertRule(t, "infinitive",
		map[string]string{
			"I want to learn English.":          "to learn",
			"She decided to study abroad.":      "to study",
			"He is able to swim.":               "to swim",
			"To be or not to be is a question.": "to be",
			"It is important to practice.":      "to practice",
			"They plan to visit Beijing.":       "to visit",
		},
		[]string{
			"I go to school every day.",
			"She went to work by bike.",
			"The key to the door is lost.",
			"Give the book to me.",
			"He is going to study.",
			"I look forward to seeing you.",
		},
	)
}

func TestDetectGrammarGerund(t *testing.T) {
	assertRule(t, "gerund",
		map[string]string{
			"I enjoy reading books.":          "enjoy reading",
			"She is good at swimming.":        "at swimming",
			"He left without saying goodbye.": "without saying",
			"I look forward to seeing you.":   "to seeing",
			"They went shopping yesterday.":   "went shopping",
			"Thank you for coming.":           "for coming",
			"Stop talking, please.":           "stop talking",
			"He kept working all night.":      "kept working",
		},
		[]string{
			"I like apples.",
			"She is reading a book.",
			"We finished our homework.",
			"He wants to go home.",
		},
	)
}

func TestDetectGrammarComparativeSuperlative(t *testing.T) {
	assertRule(t, "comparative_superlative",
		map[string]string{
			"This book is more interesting than that one.": "more interesting",
			"She is the most beautiful girl.":              "most beautiful",
			"He is taller than me.":                        "taller",
			"She is the best student in class.":            "best",
			"This is the biggest room.":                    "biggest",
			"She is happier today.":                        "happier",
			"It is the largest city.":                      "largest",
			"He runs faster than me.":                      "faster",
			"His English is better now.":                   "better",
			"It is less expensive than before.":            "less expensive",
		},
		[]string{
			"I like apples.",
			"The teacher is nice.",
			"He is a worker.",
			"She gave me the answer.",
		},
	)
}

func TestDetectGrammarThereBe(t *testing.T) {
	assertRule(t, "there_be",
		map[string]string{
			"There is a book on the desk.":  "there is",
			"There are many students.":      "there are",
			"There was a storm last night.": "there was",
			"There has been an accident.":   "there has been",
			"There have been many changes.": "there have been",
			"There's a pen in my bag.":      "there is",
		},
		[]string{
			"I am there.",
			"They are here.",
			"He has a book.",
		},
	)
}

func TestDetectGrammarQuestionAndExclamation(t *testing.T) {
	hits := DetectGrammar("Where do you live?")
	q, ok := findHit(hits, "question")
	if !ok || q.Evidence != "Where do you live?" || q.Label != "疑问句" {
		t.Fatalf("question hit = %+v, ok=%v", q, ok)
	}
	if _, ok := findHit(hits, "exclamation"); ok {
		t.Fatalf("question sentence matched exclamation")
	}

	hits = DetectGrammar("What a beautiful day!")
	e, ok := findHit(hits, "exclamation")
	if !ok || e.Evidence != "What a beautiful day!" || e.Label != "感叹句" {
		t.Fatalf("exclamation hit = %+v, ok=%v", e, ok)
	}
	if _, ok := findHit(hits, "question"); ok {
		t.Fatalf("exclamation matched question")
	}

	hits = DetectGrammar(`She asked, "Are you ready?"`)
	if _, ok := findHit(hits, "question"); !ok {
		t.Fatalf("question inside quotes was not detected: %v", codesOf(hits))
	}

	hits = DetectGrammar("He said, \"What a day!\"")
	if _, ok := findHit(hits, "exclamation"); !ok {
		t.Fatalf("exclamation inside quotes was not detected: %v", codesOf(hits))
	}

	for _, s := range []string{"I live here.", "He is a teacher.", ""} {
		hits := DetectGrammar(s)
		if _, ok := findHit(hits, "question"); ok {
			t.Errorf("question matched statement %q", s)
		}
		if _, ok := findHit(hits, "exclamation"); ok {
			t.Errorf("exclamation matched statement %q", s)
		}
	}
}

func TestDetectGrammarDesignExample(t *testing.T) {
	hits := DetectGrammar("They abandoned the plan yesterday.")
	if len(hits) != 1 {
		t.Fatalf("hits = %+v, want exactly [past_simple]", hits)
	}
	h := hits[0]
	if h.Code != "past_simple" || h.Label != "一般过去时" || h.Evidence != "abandoned" || h.Explanation == "" {
		t.Fatalf("unexpected hit: %+v", h)
	}
}

func TestDetectGrammarNoDuplicateCodesAndStableOrder(t *testing.T) {
	sentence := "If she has finished the work that she started, she will go home and she can rest."
	hits := DetectGrammar(sentence)
	seen := map[string]bool{}
	lastIndex := -1
	for _, h := range hits {
		if seen[h.Code] {
			t.Fatalf("duplicate code %q in %v", h.Code, codesOf(hits))
		}
		seen[h.Code] = true
		idx := -1
		for i, code := range grammarRuleOrder {
			if code == h.Code {
				idx = i
				break
			}
		}
		if idx <= lastIndex {
			t.Fatalf("hits out of order: %v", codesOf(hits))
		}
		lastIndex = idx
	}
	// The sentence really should hit several rules.
	for _, code := range []string{"present_perfect", "relative_clause", "adverbial_clause", "future", "modal_verbs"} {
		if !seen[code] {
			t.Errorf("expected %q in %v", code, codesOf(hits))
		}
	}
	// Deterministic across runs.
	a := codesOf(DetectGrammar(sentence))
	b := codesOf(DetectGrammar(sentence))
	if len(a) != len(b) {
		t.Fatalf("non-deterministic output: %v vs %v", a, b)
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("non-deterministic output: %v vs %v", a, b)
		}
	}
}

func TestDetectGrammarAllRuleMetadata(t *testing.T) {
	// Every code produced by the rules must exist in the metadata map with a
	// non-empty label and explanation.
	for _, code := range grammarRuleOrder {
		rule, ok := grammarRules[code]
		if !ok {
			t.Fatalf("missing rule metadata for %q", code)
		}
		if rule.label == "" || rule.explanation == "" {
			t.Fatalf("rule %q has empty label/explanation", code)
		}
	}
	// All design-document rules plus past_simple must be present.
	required := []string{
		"present_continuous", "present_perfect", "past_perfect", "past_continuous", "future",
		"passive_voice", "modal_verbs", "relative_clause", "object_clause", "adverbial_clause",
		"infinitive", "gerund", "comparative_superlative", "there_be", "question", "exclamation",
		"past_simple",
	}
	for _, code := range required {
		if _, ok := grammarRules[code]; !ok {
			t.Errorf("missing required rule %q", code)
		}
	}
}

func TestDetectGrammarEmptyInput(t *testing.T) {
	if hits := DetectGrammar(""); len(hits) != 0 {
		t.Fatalf("DetectGrammar(\"\") = %+v, want no hits", hits)
	}
	if hits := DetectGrammar("   "); len(hits) != 0 {
		t.Fatalf("DetectGrammar(whitespace) = %+v, want no hits", hits)
	}
	if hits := DetectGrammar("123 456."); hits == nil {
		t.Fatalf("DetectGrammar returned nil slice, want non-nil")
	}
}
