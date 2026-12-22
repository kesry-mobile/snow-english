// Package analyze provides the offline text analysis used for saved sentences
// and passages: sentence splitting, word extraction with simple lemmatization
// and rule-based grammar detection. It has no dependencies outside the
// standard library and model (see docs/design/passage-analysis.md §4).
package analyze

import "strings"

func newSet(words string) map[string]struct{} {
	set := make(map[string]struct{})
	for _, w := range strings.Fields(words) {
		set[w] = struct{}{}
	}
	return set
}

// stopwords are function words that carry no vocabulary value. It contains the
// list from the design document plus common prepositions, conjunctions,
// determiners, quantifiers, adverbs and contraction fragments.
var stopwords = newSet(`
a an the is are was were be been being am do does did have has had and or but if then so
of to in on at for with from by as that this these those it its he she they we you i me him
her them us my your his our their not no yes will would can could may might must should shall
there here when where who whom which what why how
about above across after against along among around before behind below beneath beside besides
between beyond during except inside into near off onto outside over past since through
throughout till toward towards under underneath until upon within without down up out again
further once both each few more most less least other others some such only own same than too
very just also even ever never always often sometimes usually already still yet almost enough
quite rather really perhaps maybe however therefore thus hence otherwise meanwhile instead
moreover furthermore because although though unless while whereas whether well
nothing something anything everything someone anyone everyone nobody somebody anybody everybody
none neither either according
don doesn didn isn aren wasn weren hasn haven hadn won wouldn couldn shouldn mustn needn shan
mightn ain ll ve re s t d m o y
`)

// contractions maps common English contractions to the word they stand for.
// Unknown contractions fall back to the part before the apostrophe.
var contractions = map[string]string{
	"won't": "will", "can't": "can", "shan't": "shall", "don't": "do", "doesn't": "does",
	"didn't": "did", "isn't": "is", "aren't": "are", "wasn't": "was", "weren't": "were",
	"hasn't": "has", "haven't": "have", "hadn't": "had", "couldn't": "could",
	"wouldn't": "would", "shouldn't": "should", "mustn't": "must", "needn't": "need",
	"mightn't": "might",
	"it's":     "it", "that's": "that", "there's": "there", "what's": "what", "who's": "who",
	"where's": "where", "how's": "how", "when's": "when", "let's": "let",
	"he's": "he", "she's": "she", "it'll": "it", "it'd": "it", "that'll": "that",
	"there'll": "there", "there'd": "there",
	"i'm": "i", "i've": "i", "i'll": "i", "i'd": "i",
	"you're": "you", "you've": "you", "you'll": "you", "you'd": "you",
	"we're": "we", "we've": "we", "we'll": "we", "we'd": "we",
	"they're": "they", "they've": "they", "they'll": "they", "they'd": "they",
	"he'll": "he", "he'd": "he", "she'll": "she", "she'd": "she",
}

// irregulars maps inflected forms to their lemma. It covers the irregular
// verbs listed in the design plus common extras, irregular plurals and
// -ing nouns that must not be stripped.
var irregulars = map[string]string{
	// be / have / do
	"was": "be", "were": "be", "been": "be", "being": "be", "am": "be", "is": "be", "are": "be",
	"has": "have", "had": "have",
	"did": "do", "does": "do",
	// irregular verbs
	"went": "go", "gone": "go", "goes": "go", "going": "go",
	"made": "make", "making": "make",
	"took": "take", "taken": "take", "taking": "take",
	"came": "come", "coming": "come",
	"saw": "see", "seen": "see", "seeing": "see",
	"said": "say", "saying": "say",
	"got": "get", "gotten": "get", "getting": "get",
	"gave": "give", "given": "give", "giving": "give",
	"found": "find", "finding": "find",
	"thought": "think", "thinking": "think",
	"told": "tell", "telling": "tell",
	"became": "become", "becoming": "become",
	"left": "leave", "leaving": "leave",
	"felt": "feel", "feeling": "feel", "feelings": "feel",
	"brought": "bring",
	"began":   "begin", "begun": "begin", "beginning": "begin",
	"kept": "keep", "keeping": "keep",
	"held": "hold", "holding": "hold",
	"wrote": "write", "written": "write", "writing": "write", "writings": "write",
	"stood": "stand", "standing": "stand",
	"heard": "hear", "hearing": "hear",
	"meant": "mean", "meaning": "mean", "meanings": "mean",
	"met": "meet", "meeting": "meet", "meetings": "meet",
	"ran": "run", "running": "run",
	"paid": "pay", "paying": "pay",
	"sat": "sit", "sitting": "sit",
	"spoke": "speak", "spoken": "speak", "speaking": "speak",
	"led": "lead", "leading": "lead",
	"grew": "grow", "grown": "grow", "growing": "grow",
	"lost": "lose", "losing": "lose",
	"fell": "fall", "fallen": "fall", "falling": "fall",
	"sent": "send", "sending": "send",
	"built": "build", "building": "build", "buildings": "build",
	"understood": "understand", "understanding": "understand",
	"drew": "draw", "drawn": "draw", "drawing": "draw", "drawings": "draw",
	"broke": "break", "broken": "break", "breaking": "break",
	"spent": "spend", "spending": "spend",
	"sold": "sell", "selling": "sell",
	"taught": "teach", "teaching": "teach",
	"caught": "catch", "catching": "catch",
	"bought": "buy", "buying": "buy",
	"fought": "fight", "fighting": "fight",
	"flew": "fly", "flown": "fly", "flying": "fly",
	"drove": "drive", "driven": "drive", "driving": "drive",
	"ate": "eat", "eaten": "eat", "eating": "eat",
	"slept": "sleep", "sleeping": "sleep",
	"swam": "swim", "swum": "swim", "swimming": "swim",
	"threw": "throw", "thrown": "throw", "throwing": "throw",
	"knew": "know", "known": "know", "knowing": "know",
	"wore": "wear", "worn": "wear", "wearing": "wear",
	"chose": "choose", "chosen": "choose", "choosing": "choose",
	"rose": "rise", "risen": "rise", "rising": "rise",
	"shook": "shake", "shaken": "shake", "shaking": "shake",
	"hid": "hide", "hidden": "hide", "hiding": "hide",
	"rode": "ride", "ridden": "ride", "riding": "ride",
	"rang": "ring", "rung": "ring",
	"sang": "sing", "sung": "sing",
	"sank": "sink", "sunk": "sink",
	"drank": "drink", "drunk": "drink", "drinking": "drink",
	"forgot": "forget", "forgotten": "forget",
	"froze": "freeze", "frozen": "freeze",
	"stole": "steal", "stolen": "steal",
	"woke": "wake", "woken": "wake", "waking": "wake",
	"bore": "bear", "borne": "bear", "born": "bear",
	"beat": "beat", "beaten": "beat",
	"blew": "blow", "blown": "blow",
	"dealt": "deal", "dug": "dig", "fed": "feed", "fled": "flee",
	"forbade": "forbid", "forbidden": "forbid",
	"forgave": "forgive", "forgiven": "forgive",
	"hung": "hang", "laid": "lay", "lent": "lend", "lit": "light",
	"mistook": "mistake", "mistaken": "mistake",
	"overcame": "overcome",
	"proved":   "prove", "proven": "prove",
	"shone": "shine", "shot": "shoot",
	"sought": "seek", "stuck": "stick", "struck": "strike",
	"swore": "swear", "sworn": "swear",
	"tore": "tear", "torn": "tear",
	"wound": "wind", "won": "win", "winning": "win",
	"withdrew": "withdraw", "withdrawn": "withdraw",
	"lying": "lie", "dying": "die", "tying": "tie",
	// irregular plurals
	"children": "child", "men": "man", "women": "woman", "people": "person",
	"feet": "foot", "teeth": "tooth", "mice": "mouse", "geese": "goose",
	"knives": "knife", "wives": "wife", "lives": "life", "wolves": "wolf",
	"leaves": "leaf", "shelves": "shelf", "thieves": "thief", "halves": "half",
	"calves": "calf", "loaves": "loaf",
	// -ie / -oe plurals and short -ies words
	"ties": "tie", "dies": "die", "lies": "lie", "pies": "pie",
	"movies": "movie", "cookies": "cookie", "calories": "calorie", "shoes": "shoe",
	"buses": "bus", "gases": "gas",
	// -ing nouns and plural -ing nouns
	"morning": "morning", "mornings": "morning", "evening": "evening", "evenings": "evening",
	"ceiling": "ceiling", "wedding": "wedding", "weddings": "wedding", "clothing": "clothing",
	"thing": "thing", "things": "thing", "king": "king", "kings": "king",
	"ring": "ring", "rings": "ring", "wing": "wing", "wings": "wing",
	"spring": "spring", "springs": "spring", "string": "string", "strings": "string",
	"bring": "bring", "brings": "bring", "sing": "sing", "sings": "sing",
	"sting": "sting", "cling": "cling", "fling": "fling", "swing": "swing", "wring": "wring",
	"sibling": "sibling", "siblings": "sibling", "darling": "darling", "duckling": "duckling",
	"savings": "save", "belongings": "belong", "findings": "find", "earnings": "earn",
	"surroundings": "surround", "doings": "do", "paintings": "paint",
	// uncountables / words ending in -s that are already lemmas
	"news": "news", "lens": "lens", "series": "series", "species": "species",
	"physics": "physics", "maths": "maths", "mathematics": "mathematics",
	"economics": "economics", "politics": "politics", "ethics": "ethics",
	"means": "mean",
}

// keepIngWords are words ending in -ing that are not verb forms.
var keepIngWords = newSet(`morning evening ceiling wedding clothing willing outstanding ongoing
sibling darling duckling sterling`)

// keepEdWords are words ending in -ed that are not past/participle forms.
var keepEdWords = newSet(`hundred speed proceed succeed exceed breed bleed indeed sacred naked
wicked hatred kindred seed deed reed weed shed sled`)

// keepSWords are words ending in -s that are already lemmas.
var keepSWords = newSet(`news lens series species physics maths mathematics economics politics
ethics athletics gymnastics campus status virus bonus focus canvas atlas chaos analysis basis
crisis thesis emphasis axis oasis plus thus`)

// nonParticipleEd lists words ending in -ed that are base forms or otherwise not
// past participles, used to keep be/have + word from being misread as
// passive/perfect constructions.
var nonParticipleEd = newSet(`need seed feed speed deed reed weed indeed proceed succeed
exceed hundred shed sled wed bed red hatred sacred naked wicked kindred`)

// commonVerbs is the base-form verb lexicon used for lemmatization and to tell
// whether "to X" is an infinitive.
var commonVerbs = newSet(`
be do have abandon accept accompany accomplish account achieve acquire act adapt add adjust admire admit
adopt advance advise afford agree aid aim allow analyze announce answer anticipate apologize
appeal appear apply appreciate approach approve argue arise arrange arrive ask assign assist
assume assure attach attack attempt attend attract avoid awake back bake balance ban base
bear beat become beg begin behave believe belong bend benefit bet bind bite blame bleed bless
blend blow board boil book boost borrow bother bounce bow brake break breathe breed bring
brush build bump burn burst buy calculate call calm cancel capture care carry cast catch
cause celebrate challenge change charge chase chat check cheer chew choose chop claim clap
clarify classify clean clear climb cling close coach collapse collect combine come comfort
command comment commit communicate compare compete complain complete concentrate conclude
conduct confirm conflict confuse congratulate connect conquer consider construct consult
consume contact contain continue contract contribute control convince cook cool cooperate cope
copy correct cost cough count cover crash crawl create criticize cross cry cure curl cut
damage dance dare deal debate decay deceive decide declare decorate decrease dedicate defeat
defend define delay delete deliver demand demonstrate deny depart depend deposit describe
deserve design desire destroy detect determine develop devote differ dig direct disagree
disappear disappoint discover discuss dismiss display distinguish distribute disturb dive
divide donate doubt drag drain draw dream dress drift drill drink drive drop drown dry dump
earn eat educate elect embarrass employ enable encourage endure enjoy ensure enter entertain
envy equip escape establish estimate evaluate examine exchange excite exclude excuse exercise
exhibit exist expand expect experiment explain explode explore export expose express extend
face fade fail faint fall fasten feed feel fetch fight figure fill film find fit fix flash
float flow fly focus fold follow forbid force forecast forget forgive form found freeze
frighten fry gain gather generate get give glance glow go govern grab graduate greet grin
guarantee guard guess guide handle hang happen harvest hate heal heat help hesitate hide
highlight hire hit hold honor hop hope hug hunt hurry hurt identify ignore illustrate imagine
imitate import impress improve include increase indicate influence inform injure insert insist
inspect inspire install intend interest interpret interrupt introduce invent invest investigate
invite involve isolate jog join joke judge jump keep kick kill kiss knock know label lack land
last laugh launch lay lead leak lean leap learn leave lend let lie lift light like limit link
list listen live load locate lock look lose love lower maintain make manage march mark marry
match matter mean measure meet melt mention mind miss mix mock model modify monitor motivate
move mow multiply murder name need nod note notice obey object observe obtain occur offer
open operate oppose order organize overcome overlook owe own pack paint park participate pass
pause pay perform permit persuade pick place plan plant play please point pollute pop possess
practice practise praise pray predict prefer prepare present preserve press pretend prevent
print produce promise promote pronounce protect prove provide publish pull punish purchase
push put quit raise reach react read realize receive recognize recommend record recover
reduce refer reflect refuse regard regret reject relax release rely remain remember remind
remove repair repeat replace reply report represent request require rescue research reserve
respect respond rest result retire return review ride ring rise risk roll rub ruin run rush
save say search seat see seek seem select sell send serve set settle shake share shine shoot
shop shout show shut sing sink sit sleep slide smell smile smoke solve sort sound speak spend
spread stand stare start stay steal stick stop store strike study succeed suffer suggest suit
supply support suppose surprise surround survive swim take talk taste teach tear tell tend
thank think throw touch train translate travel treat trust try turn understand unite use value
visit vote wait wake walk want warm warn wash waste watch wear win wish wonder work worry
write yell
abandon analyze bore charm disappoint excite interest relax satisfy surprise tire
accord adjust admire annoy confuse embarrass frighten date name phone age prize size
`)

// commonAdjectives is a base-form adjective lexicon used by the
// comparative/superlative rule and by lemmatization of -er/-est forms.
var commonAdjectives = newSet(`
good bad big small large little long short tall high low old young new easy hard difficult
simple complex important interesting beautiful nice kind happy sad angry tired busy free full
empty rich poor strong weak fast quick slow early late hot cold warm cool dry wet clean dirty
bright dark light heavy thin thick wide narrow deep shallow safe dangerous quiet loud noisy
cheap expensive useful useless helpful careful careless polite rude friendly lovely funny
serious calm brave afraid ready sure certain clear correct wrong true false real possible
impossible common rare special different same similar modern ancient fresh delicious healthy
sick ill smart clever stupid silly proud lucky unlucky popular famous successful comfortable
convenient creative active positive negative public private local national international
natural physical mental social cultural traditional personal professional general major minor
main basic final total whole extra attractive amazing wonderful excellent perfect terrible
awful boring exciting surprising necessary valuable powerful peaceful colorful hopeful thankful
grateful curious nervous excited worried surprised pleased satisfied disappointed confused
frightened amazed interested bored married single alive dead awake asleep alone fat slim cute
handsome pretty ugly messy sharp soft smooth rough tight loose sweet sour salty spicy bitter
round square flat straight crooked near far open closed broken missing right left great fine
close
`)

// commonWords is the union used when choosing between a stripped stem and
// stem + "e" for -ing/-ed forms.
var commonWords = func() map[string]struct{} {
	out := make(map[string]struct{}, len(commonVerbs)+len(commonAdjectives))
	for w := range commonVerbs {
		out[w] = struct{}{}
	}
	for w := range commonAdjectives {
		out[w] = struct{}{}
	}
	return out
}()
