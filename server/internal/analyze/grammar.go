package analyze

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/kesry-mobile/snow-english/server/internal/model"
)

// grammarRule describes one detected grammar point.
type grammarRule struct {
	code        string
	label       string
	explanation string
}

// grammarRuleOrder is the deterministic output order of grammar hits.
var grammarRuleOrder = []string{
	"present_continuous",
	"present_perfect",
	"past_perfect",
	"past_continuous",
	"past_simple",
	"future",
	"passive_voice",
	"modal_verbs",
	"relative_clause",
	"object_clause",
	"adverbial_clause",
	"infinitive",
	"gerund",
	"comparative_superlative",
	"there_be",
	"question",
	"exclamation",
}

var grammarRules = map[string]grammarRule{
	"present_continuous":      {code: "present_continuous", label: "现在进行时", explanation: "表示现在或当前阶段正在进行的动作（be + 动词-ing）。"},
	"present_perfect":         {code: "present_perfect", label: "现在完成时", explanation: "表示过去发生的动作对现在造成的影响，或从过去持续到现在的动作（have/has + 过去分词）。"},
	"past_perfect":            {code: "past_perfect", label: "过去完成时", explanation: "表示在过去某一时间或动作之前已经完成的动作（had + 过去分词）。"},
	"past_continuous":         {code: "past_continuous", label: "过去进行时", explanation: "表示过去某一时刻或某段时间正在进行的动作（was/were + 动词-ing）。"},
	"past_simple":             {code: "past_simple", label: "一般过去时", explanation: "表示过去发生的动作或状态。"},
	"future":                  {code: "future", label: "一般将来时", explanation: "表示将来要发生的动作或计划（will + 动词原形 / be going to + 动词原形）。"},
	"passive_voice":           {code: "passive_voice", label: "被动语态", explanation: "主语是动作的承受者，由 be + 过去分词构成。"},
	"modal_verbs":             {code: "modal_verbs", label: "情态动词", explanation: "情态动词后接动词原形，表示能力、许可、推测、义务等语气。"},
	"relative_clause":         {code: "relative_clause", label: "定语从句", explanation: "由关系词引导，修饰前面的名词，说明其身份或特征。"},
	"object_clause":           {code: "object_clause", label: "宾语从句", explanation: "由引导词引导，作动词的宾语，说明所说、所想或所知的内容。"},
	"adverbial_clause":        {code: "adverbial_clause", label: "状语从句", explanation: "由连词引导，在句中作状语，表示原因、让步、条件、时间等。"},
	"infinitive":              {code: "infinitive", label: "动词不定式", explanation: "to + 动词原形，可在句中作主语、宾语、目的状语等。"},
	"gerund":                  {code: "gerund", label: "动名词", explanation: "动词-ing 形式起名词作用，常位于介词或某些动词之后。"},
	"comparative_superlative": {code: "comparative_superlative", label: "比较级/最高级", explanation: "比较级用于两者比较，最高级用于三者及以上的比较。"},
	"there_be":                {code: "there_be", label: "There be 句型", explanation: "There be 句型表示“某处存在某物”，be 的单复数由后面的名词决定。"},
	"question":                {code: "question", label: "疑问句", explanation: "疑问句用来提出问题，句末用问号。"},
	"exclamation":             {code: "exclamation", label: "感叹句", explanation: "感叹句用来表达强烈的情感，句末用感叹号。"},
}

var grammarTokenPattern = regexp.MustCompile(`[a-z]+`)

// contractionReplacer expands contractions before tokenization so patterns
// such as "I've finished" (have + past participle) and "isn't going" are
// recognized.
var contractionReplacer = strings.NewReplacer(
	"won't", "will not",
	"can't", "can not",
	"shan't", "shall not",
	"n't", " not",
	"'re", " are",
	"'ve", " have",
	"'ll", " will",
	"'m", " am",
	"it's", "it is",
	"that's", "that is",
	"there's", "there is",
	"he's", "he is",
	"she's", "she is",
	"what's", "what is",
	"who's", "who is",
	"where's", "where is",
	"how's", "how is",
	"let's", "let us",
	"'d", " would",
)

var (
	beForms     = newSet(`am is are was were be been being`)
	presentBe   = newSet(`am is are`)
	haveForms   = newSet(`have has had`)
	presentHave = newSet(`have has`)
	modalWords  = newSet(`can could may might must should would shall ought`)

	grammarSkipAdverbs = newSet(`not never always often usually sometimes also already just still only
really ever even almost nearly recently finally suddenly quickly slowly carefully easily well then once yet`)

	reportingVerbs = newSet(`say says said saying think thinks thought thinking know knows knew known knowing
believe believes believed believing hope hopes hoped hoping feel feels felt feeling find finds found finding
show shows showed shown showing suggest suggests suggested suggesting mean means meant meaning suppose supposes
supposed supposing guess guesses guessed imagine imagines imagined realize realizes realized realise realises
realised notice notices noticed see sees saw seen seeing hear hears heard hearing tell tells told telling
promise promises promised agree agrees agreed decide decides decided remember remembers remembered forget
forgets forgot forgotten understand understands understood learn learns learned explain explains explained
report reports reported claim claims claimed announce announces announced admit admits admitted doubt doubts
doubted expect expects expected wish wishes wished want wants wanted wonder wonders wondered ask asks asked
answer answers answered reply replies replied write writes wrote written read reads discover discovers
discovered prove proves proved confirm confirms confirmed check checks checked consider considers considered
assume assumes assumed predict predicts predicted require requires required ensure ensures ensured warn warns
warned remind reminds reminded mention mentions mentioned add adds added insist insists insisted complain
complains complained argue argues argued fear fears feared observe observes observed`)

	clauseConnectors    = newSet(`that if whether what how where when why who which whose whom`)
	objectIntermediates = newSet(`me you him her us them it the a an my your his our their this that these those`)
	comparativeMarkers  = newSet(`more most less least`)
	adverbialWords      = newSet(`because although though if unless when whenever while whilst since until till whereas wherever`)
	adverbialPhrases    = [][]string{
		{"in", "order", "that"},
		{"as", "soon", "as"},
		{"as", "long", "as"},
		{"as", "if"},
		{"as", "though"},
		{"even", "though"},
		{"even", "if"},
		{"so", "that"},
		{"now", "that"},
		{"in", "case"},
	}
	subjectStarts = newSet(`i you he she it we they there this that these those everyone everybody someone
somebody anyone anybody nobody none who what which when where why how`)

	infToExclusions = newSet(`the a an this that these those my your his her its our their me him us them you
it one two three four five six seven eight nine ten eleven twelve twenty hundred first second third last next
all both each every some any no such what which who whom whose where when how why more most less least many
much few little other another either neither not never also just only still already even very too so quite
rather really`)

	motionVerbs = newSet(`go goes went gone going come comes came coming walk walks walked walking run runs ran
running drive drives drove driving fly flies flew flying return returns returned returning travel travels
traveled travelled travelling move moves moved moving get gets got getting send sends sent sending bring brings
brought bringing take takes took taking lead leads led leading point points pointed pointing listen listens
listened listening talk talks talked talking speak speaks spoke speaking write writes wrote writing turn turns
turned turning belong belongs belonged refer refers referred add adds added contribute contributes contributed
pay pays paid rush rushes rushed hurry hurries hurried race races raced march marches marched climb climbs
climbed jump jumps jumped ride rides rode riding swim swims swam`)

	gerundTriggers = newSet(`in on at for of with without from by about after before into onto through over
under between against besides beyond upon since till until to up off
enjoy finish avoid mind practice practise suggest consider admit deny risk miss imagine delay postpone quit keep
recommend involve stop start begin continue like love hate prefer try remember forget go goes went gone come comes came`)

	pastIrregulars = newSet(`was were had did went came saw said got gave found thought told became left felt
brought began kept held wrote stood heard meant met ran paid sat spoke led grew lost fell sent built understood
drew broke spent sold taught caught bought fought flew drove ate slept swam threw knew wore chose rose shook hid
rode rang sang sank drank forgot froze stole woke bore beat blew dealt dug fed fled forbade forgave hung laid
lent lit mistook overcame proved shone shot sought stuck struck swore tore wound won withdrew made took wrote
spoke broke chose drove rode rose woke wore froze stole tore swore`)

	ppIrregulars = newSet(`been had done gone made taken come seen said got gotten given found thought told
become left felt brought begun kept held written stood heard meant met run paid sat spoken led grown lost fallen
sent built understood drawn broken spent sold taught caught bought fought flown driven eaten slept swum thrown
known worn chosen risen shaken hidden ridden rung sung sunk drunk forgotten frozen stolen woken borne born beaten
blown dealt dug fed fled forbidden forgiven hung laid lent lit mistaken overcome proven quit shone shot shut
sought spread stuck struck sworn torn wound won withdrawn cut put set read hit hurt cost let burst cast split
upset`)

	ingNonVerbs = newSet(`thing things nothing something anything everything morning evening during ceiling
wedding clothing willing outstanding ongoing sibling darling duckling sterling king kings ring rings wing wings
spring springs string strings bring brings sing sings sting cling fling swing wring ping interesting exciting
boring tiring surprising amazing frightening relaxing embarrassing confusing disappointing satisfying worrying
annoying charming missing according`)

	// edAdjectives end in -ed but are normally used as adjectives, so
	// "be + word" should not be reported as passive voice.
	edAdjectives = newSet(`tired interested excited bored surprised married worried pleased satisfied
disappointed confused frightened amazed embarrassed relaxed annoyed scared crowded talented experienced
accustomed dedicated complicated`)

	relativeThatExclusions = func() map[string]struct{} {
		out := make(map[string]struct{})
		for w := range reportingVerbs {
			out[w] = struct{}{}
		}
		for w := range commonAdjectives {
			out[w] = struct{}{}
		}
		for _, w := range []string{"so", "such", "now", "in", "given", "but", "and", "or", "except", "provided",
			"likely", "unlikely", "essential", "vital", "evident", "apparent", "probable", "obvious", "strange",
			"natural", "true", "certain", "sure", "clear", "possible", "impossible", "necessary", "important",
			"surprising", "amazing", "wonderful", "terrible", "unfortunate", "assuming", "supposing", "considering",
			"seeing", "than", "like", "as", "about", "above", "across", "after", "against", "along", "among", "around", "before", "behind", "below", "beneath", "beside", "besides", "between", "beyond", "during", "except", "inside", "into", "near", "off", "onto", "outside", "over", "past", "since", "through", "throughout", "till", "toward", "towards", "under", "underneath", "until", "upon", "within", "without", "down", "up", "out"} {
			out[w] = struct{}{}
		}
		return out
	}()
)

// DetectGrammar runs all grammar rules against a sentence and returns one hit
// per matched rule, in deterministic order, with the first matched snippet as
// evidence. Rule matching is case-insensitive.
func DetectGrammar(sentence string) []model.GrammarHit {
	trimmed := strings.TrimSpace(sentence)
	lower := strings.ToLower(strings.ReplaceAll(trimmed, "’", "'"))
	expanded := contractionReplacer.Replace(lower)
	tokens := grammarTokenPattern.FindAllString(expanded, -1)
	last := lastSignificantRune(trimmed)
	isQuestion := last == '?' || last == '？'
	isExclamation := last == '!' || last == '！'

	hits := make([]model.GrammarHit, 0, 4)
	detectors := map[string]func() (string, bool){
		"present_continuous":      func() (string, bool) { return detectPresentContinuous(tokens) },
		"present_perfect":         func() (string, bool) { return detectPerfect(tokens, presentHave) },
		"past_perfect":            func() (string, bool) { return detectPerfect(tokens, newSet(`had`)) },
		"past_continuous":         func() (string, bool) { return detectPastContinuous(tokens) },
		"past_simple":             func() (string, bool) { return detectPastSimple(tokens) },
		"future":                  func() (string, bool) { return detectFuture(tokens) },
		"passive_voice":           func() (string, bool) { return detectPassive(tokens) },
		"modal_verbs":             func() (string, bool) { return detectModal(tokens) },
		"relative_clause":         func() (string, bool) { return detectRelativeClause(tokens, isQuestion) },
		"object_clause":           func() (string, bool) { return detectObjectClause(tokens) },
		"adverbial_clause":        func() (string, bool) { return detectAdverbialClause(tokens) },
		"infinitive":              func() (string, bool) { return detectInfinitive(tokens) },
		"gerund":                  func() (string, bool) { return detectGerund(tokens) },
		"comparative_superlative": func() (string, bool) { return detectComparativeSuperlative(tokens) },
		"there_be":                func() (string, bool) { return detectThereBe(tokens) },
	}
	for _, code := range grammarRuleOrder {
		if code == "question" || code == "exclamation" {
			continue
		}
		detect, ok := detectors[code]
		if !ok {
			continue
		}
		evidence, matched := detect()
		if !matched {
			continue
		}
		rule := grammarRules[code]
		hits = append(hits, model.GrammarHit{
			Code:        rule.code,
			Label:       rule.label,
			Explanation: rule.explanation,
			Evidence:    evidence,
		})
	}
	if isQuestion {
		rule := grammarRules["question"]
		hits = append(hits, model.GrammarHit{Code: rule.code, Label: rule.label, Explanation: rule.explanation, Evidence: trimmed})
	}
	if isExclamation {
		rule := grammarRules["exclamation"]
		hits = append(hits, model.GrammarHit{Code: rule.code, Label: rule.label, Explanation: rule.explanation, Evidence: trimmed})
	}
	return hits
}

// nextContent returns the index of the first token at or after from that is
// not a grammar skip-adverb.
func nextContent(tokens []string, from int) (int, bool) {
	for i := from; i < len(tokens); i++ {
		if _, skip := grammarSkipAdverbs[tokens[i]]; skip {
			continue
		}
		return i, true
	}
	return 0, false
}

// prevContent returns the index of the first token at or before from that is
// not a grammar skip-adverb.
func prevContent(tokens []string, from int) (int, bool) {
	for i := from; i >= 0; i-- {
		if _, skip := grammarSkipAdverbs[tokens[i]]; skip {
			continue
		}
		return i, true
	}
	return 0, false
}

func isBeForm(w string) bool {
	_, ok := beForms[w]
	return ok
}

func isVing(w string) bool {
	if w == "being" {
		return true
	}
	if len(w) <= 4 || !strings.HasSuffix(w, "ing") {
		return false
	}
	_, excluded := ingNonVerbs[w]
	return !excluded
}

// isPastParticiple reports whether w is an irregular past participle or a
// regular -ed form.
func isPastParticiple(w string) bool {
	if _, ok := ppIrregulars[w]; ok {
		return true
	}
	if len(w) > 3 && strings.HasSuffix(w, "ed") {
		if _, excluded := nonParticipleEd[w]; excluded {
			return false
		}
		return true
	}
	return false
}

// isPassiveParticiple is isPastParticiple without the -ed adjectives that are
// usually predicative adjectives ("is tired", "is interested").
func isPassiveParticiple(w string) bool {
	if _, adj := edAdjectives[w]; adj {
		return false
	}
	return isPastParticiple(w)
}

func isRegularPast(w string) bool {
	if len(w) <= 3 || !strings.HasSuffix(w, "ed") {
		return false
	}
	if _, excluded := nonParticipleEd[w]; excluded {
		return false
	}
	return true
}

func matchTokens(tokens []string, phrase []string) bool {
	for i, p := range phrase {
		if tokens[i] != p {
			return false
		}
	}
	return true
}

func detectPresentContinuous(tokens []string) (string, bool) {
	for i, t := range tokens {
		if _, ok := presentBe[t]; !ok {
			continue
		}
		if j, ok := nextContent(tokens, i+1); ok && isVing(tokens[j]) {
			return t + " " + tokens[j], true
		}
	}
	return "", false
}

func detectPastContinuous(tokens []string) (string, bool) {
	for i, t := range tokens {
		if t != "was" && t != "were" {
			continue
		}
		if j, ok := nextContent(tokens, i+1); ok && isVing(tokens[j]) {
			return t + " " + tokens[j], true
		}
	}
	return "", false
}

// detectPerfect matches auxiliary + (adverbs) + past participle for the given
// auxiliaries (have/has or had).
func detectPerfect(tokens []string, aux map[string]struct{}) (string, bool) {
	for i, t := range tokens {
		if _, ok := aux[t]; !ok {
			continue
		}
		if j, ok := nextContent(tokens, i+1); ok && isPastParticiple(tokens[j]) {
			return t + " " + tokens[j], true
		}
	}
	return "", false
}

func detectPassive(tokens []string) (string, bool) {
	for i, t := range tokens {
		if !isBeForm(t) {
			continue
		}
		if j, ok := nextContent(tokens, i+1); ok && isPassiveParticiple(tokens[j]) {
			return t + " " + tokens[j], true
		}
	}
	return "", false
}

func detectFuture(tokens []string) (string, bool) {
	for i, t := range tokens {
		if t == "will" {
			if j, ok := nextContent(tokens, i+1); ok {
				return "will " + tokens[j], true
			}
			return "will", true
		}
		if isBeForm(t) && i+2 < len(tokens) && tokens[i+1] == "going" && tokens[i+2] == "to" {
			return t + " going to", true
		}
	}
	return "", false
}

func detectModal(tokens []string) (string, bool) {
	for i, t := range tokens {
		if _, ok := modalWords[t]; !ok {
			continue
		}
		if t == "ought" {
			if i+1 < len(tokens) && tokens[i+1] == "to" {
				return "ought to", true
			}
			return "ought", true
		}
		if j, ok := nextContent(tokens, i+1); ok {
			return t + " " + tokens[j], true
		}
		return t, true
	}
	return "", false
}

func detectPastSimple(tokens []string) (string, bool) {
	for i, t := range tokens {
		if _, ok := pastIrregulars[t]; ok {
			switch t {
			case "was", "were":
				if j, ok := nextContent(tokens, i+1); ok && (isVing(tokens[j]) || isPassiveParticiple(tokens[j])) {
					continue
				}
				return t, true
			case "had":
				if j, ok := nextContent(tokens, i+1); ok && isPastParticiple(tokens[j]) {
					continue
				}
				return t, true
			}
			if p, ok := prevContent(tokens, i-1); ok {
				if isBeForm(tokens[p]) || tokens[p] == "have" || tokens[p] == "has" || tokens[p] == "had" {
					continue
				}
			}
			return t, true
		}
		if isRegularPast(t) {
			if p, ok := prevContent(tokens, i-1); ok {
				if isBeForm(tokens[p]) || tokens[p] == "have" || tokens[p] == "has" || tokens[p] == "had" {
					continue
				}
			}
			return t, true
		}
	}
	return "", false
}

func detectRelativeClause(tokens []string, isQuestion bool) (string, bool) {
	for i, t := range tokens {
		prev := ""
		if i > 0 {
			prev = tokens[i-1]
		}
		switch t {
		case "who", "whom", "whose", "which":
			if i == 0 && isQuestion {
				continue
			}
			return t, true
		case "where", "when":
			if i == 0 {
				continue
			}
			if _, reporting := reportingVerbs[prev]; reporting {
				continue
			}
			return t, true
		case "that":
			if i == 0 && isQuestion {
				continue
			}
			if _, bad := relativeThatExclusions[prev]; bad {
				continue
			}
			if i+1 < len(tokens) && tokens[i+1] == "to" {
				continue
			}
			return "that", true
		}
	}
	return "", false
}

func detectObjectClause(tokens []string) (string, bool) {
	for i, t := range tokens {
		if _, ok := reportingVerbs[t]; !ok {
			continue
		}
		for j := i + 1; j <= i+2 && j < len(tokens); j++ {
			if _, ok := clauseConnectors[tokens[j]]; ok {
				return strings.Join(tokens[i:j+1], " "), true
			}
			if _, ok := objectIntermediates[tokens[j]]; !ok {
				break
			}
		}
	}
	return "", false
}

func detectAdverbialClause(tokens []string) (string, bool) {
	for i := 0; i < len(tokens); i++ {
		for _, phrase := range adverbialPhrases {
			if i+len(phrase) <= len(tokens) && matchTokens(tokens[i:], phrase) {
				return strings.Join(phrase, " "), true
			}
		}
		t := tokens[i]
		if _, ok := adverbialWords[t]; !ok {
			continue
		}
		prev := ""
		if i > 0 {
			prev = tokens[i-1]
		}
		next := ""
		if i+1 < len(tokens) {
			next = tokens[i+1]
		}
		switch t {
		case "because":
			if next == "of" {
				continue
			}
		case "if", "when", "where":
			if _, reporting := reportingVerbs[prev]; reporting {
				continue
			}
		case "since":
			if _, ok := subjectStarts[next]; !ok {
				continue
			}
		case "until", "till":
			if _, ok := subjectStarts[next]; !ok && next != "the" {
				continue
			}
		}
		return t, true
	}
	return "", false
}

func detectInfinitive(tokens []string) (string, bool) {
	for i, t := range tokens {
		if t != "to" || i+1 >= len(tokens) {
			continue
		}
		nxt := tokens[i+1]
		if _, excluded := infToExclusions[nxt]; excluded {
			continue
		}
		if i > 0 {
			if _, motion := motionVerbs[tokens[i-1]]; motion {
				continue
			}
		}
		if _, verb := commonVerbs[nxt]; !verb {
			continue
		}
		return "to " + nxt, true
	}
	return "", false
}

func detectGerund(tokens []string) (string, bool) {
	for i := 1; i < len(tokens); i++ {
		if !isVing(tokens[i]) {
			continue
		}
		prev := tokens[i-1]
		if _, ok := gerundTriggers[prev]; ok {
			return prev + " " + tokens[i], true
		}
		// Trigger verbs may appear in inflected form ("kept working",
		// "enjoyed reading"), so also check the lemma of the previous token.
		if lemma := Lemmatize(prev); lemma != prev {
			if _, ok := gerundTriggers[lemma]; ok {
				return prev + " " + tokens[i], true
			}
		}
	}
	return "", false
}

func inAdjectives(w string) bool {
	_, ok := commonAdjectives[w]
	return ok
}

// isComparativeWord recognizes common -er/-est forms (including -ier/-iest
// and doubled consonants) whose base is in the adjective lexicon, plus the
// irregular comparatives/superlatives.
func isComparativeWord(w string) bool {
	switch w {
	case "better", "best", "worse", "worst":
		return true
	}
	if len(w) < 5 {
		return false
	}
	var stem string
	switch {
	case strings.HasSuffix(w, "ier") && len(w) > 4:
		stem = w[:len(w)-3] + "y"
	case strings.HasSuffix(w, "iest") && len(w) > 5:
		stem = w[:len(w)-4] + "y"
	case strings.HasSuffix(w, "er"):
		stem = w[:len(w)-2]
	case strings.HasSuffix(w, "est"):
		stem = w[:len(w)-3]
	default:
		return false
	}
	if inAdjectives(stem) {
		return true
	}
	if len(stem) > 2 && isDoubleConsonantEnding(stem) && inAdjectives(stem[:len(stem)-1]) {
		return true
	}
	if inAdjectives(stem + "e") {
		return true
	}
	return false
}

func detectComparativeSuperlative(tokens []string) (string, bool) {
	for i, t := range tokens {
		if _, ok := comparativeMarkers[t]; ok {
			if i+1 < len(tokens) {
				nxt := tokens[i+1]
				if inAdjectives(nxt) || (len(nxt) > 4 && strings.HasSuffix(nxt, "ly")) {
					return t + " " + nxt, true
				}
			}
			continue
		}
		if isComparativeWord(t) {
			return t, true
		}
	}
	return "", false
}

func detectThereBe(tokens []string) (string, bool) {
	for i, t := range tokens {
		if t != "there" || i+1 >= len(tokens) {
			continue
		}
		nxt := tokens[i+1]
		switch nxt {
		case "is", "are", "was", "were":
			return "there " + nxt, true
		case "has", "have":
			if i+2 < len(tokens) && tokens[i+2] == "been" {
				return "there " + nxt + " been", true
			}
		}
	}
	return "", false
}

// lastSignificantRune returns the last rune of s ignoring trailing whitespace
// and closing quotes/brackets.
func lastSignificantRune(s string) rune {
	rs := []rune(strings.TrimSpace(s))
	i := len(rs) - 1
	for i >= 0 && (unicode.IsSpace(rs[i]) || isClosingRune(rs[i])) {
		i--
	}
	if i < 0 {
		return 0
	}
	return rs[i]
}
