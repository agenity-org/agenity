package credential

import (
	"regexp"
	"strings"
)

// The words of the rules: English, German, French, Spanish, Turkish, Arabic, Hindi and Urdu. Those with Latin letters
// stand here as fold writes them.

var beyond = regexp.MustCompile(`[^\x00-\x7f]+`)

// pattern folds what is not ASCII, as every text is before it is compared.
func pattern(p string) *regexp.Regexp {
	return regexp.MustCompile(beyond.ReplaceAllStringFunc(p, fold))
}

// apart is a pattern of whole words. \b knows only the letters of English.
func apart(all ...string) *regexp.Regexp {
	return pattern(`(?:^|[^\pL\pM\pN])(` + strings.Join(all, "|") + `)(?:$|[^\pL\pM\pN])`)
}

type set map[string]bool

func (s set) has(word string) bool { return s[word] }

func words(all ...string) set {
	s := set{}
	for _, some := range all {
		for _, w := range strings.Fields(some) {
			s[fold(w)] = true
		}
	}
	return s
}

// stems and small are in the names below, small ones as a word of their own. They are looked for first, because that is quick.
var (
	stems = folded(`pass kenn codig wachtwoord senha парол 密 パス 비밀 credential login log-in code kod token secret key seed recovery mnemonic backup card geheim schlussel zugangs zugriffs kartennummer karten-nummer losung
		mots mot| phrase| jeton digicode identifiant numero contrasena palabra frase clave llave sifre parola anahtar kurtarma numara belirtec kombination combination
		كلم رقم رمز عبار باس توكن مفتاح كود पास कूट गुप्त कोड कुंजी चाबी पिन टोकन ओटीपी कार्ड एपीआई ایپی پاس خفيه كوڈ كارڈ ٹوكن كليد چابي پن`)
	small = folded(`pin pins pwd pw mdp otp cvv cvc puk cle cles`)
)

func folded(all string) (some []string) {
	for _, s := range strings.Fields(all) {
		some = append(some, strings.ReplaceAll(fold(s), "|", " ")) // "mot " and not "remote"
	}
	return some
}

// sure are the names that mean a secret and nothing else.
var sure = apart(
	// in one word in several of these languages, also inside of another one: WLAN-Passwort, db_password
	`[\w-]*(?:passwor[dt]|kennwor[dt]|passphrase|passcode|passwd|sifre)\w*`, `parola\w*`, `pwd`, `pw`, `mdp`, `otp`, `cvv`, `cvc`, `puk`, `senhas?`, `wachtwoord\w*`, `парол\pL*`,
	`[\w-]*(?:密码|密碼|パスワード|비밀번호)[^\s:：]*`,
	`pass[ -](?:phrase|code|word)s?`, `credentials?`, `log-?in (?:data|details)`,
	`(?:access|entry|door|gate|alarm|security|log-?in|recovery|backup|unlock|verification|confirmation|one[ -]time|pin|secret|safe|activation|garage) codes?`,
	`(?:seed|recovery|mnemonic|secret|backup|code) ?(?:phrase|word)s?`,
	`(?:[\w-]+[_ -])?(?:api|access|secret|private|signing|encryption|ssh|gpg|wi-?fi|wlan|network|master|session|deploy|licen[cs]e|bearer|auth\w*|refresh|service|bot|client|admin|product|recovery|activation)[_ -]?(?:key|token|secret)s?`,
	`(?:credit |debit |bank )?card (?:number|no|nr)s?`,
	// German
	`(?:geheim|sicherheits|zugangs|zugriffs|tur|alarm|anmelde|wiederherstellungs|entsperr|freischalt|bestatigungs|code|losungs|pin-?)(?:zahl|nummer|wort|worter|code|kode|codes|schlussel|phrase|daten)(?:en|n|s|es|e|er)?`, `losung`,
	`(?:api|privat\w*|geheime\w*|ssh|lizenz|wlan)[ -]?schlussel\w*`, `(?:kredit)?karten-?nummern?`,
	// French
	`mots? de passe`, `phrases? (?:secretes?|de passe|de recuperation)`, `mots? (?:secrets?|de recuperation)`, `digicodes?`, `identifiants?`, `jetons?(?: d.acces)?`,
	`codes? (?:d.acces|d.entree|secrets?|pin|confidentiels?|de (?:la |l.)?(?:porte|securite|recuperation|verification|alarme|entree|portail))`,
	`cles? (?:d.)?(?:api|acces|secretes?|privees?|ssh|wi-?fi|de chiffrement)`, `numeros? de (?:la |ma |sa |notre )?carte`,
	// Spanish
	`contrasenas?`, `codigos? (?:de (?:la |el |mi )?(?:acceso|seguridad|entrada|puerta|verificacion|recuperacion|alarma)|secretos?|pin)`,
	`(?:frases?|palabras?) (?:de (?:contrasena|recuperacion|paso)|secretas?|semilla)`, `(?:claves?|llaves?) (?:de )?(?:api|acceso|privadas?|secretas?|ssh)`, `numeros? de (?:la |mi |su |nuestra )?tarjeta`,
	// Turkish
	`(?:pin|giris|erisim|kapi|guvenlik|alarm|dogrulama|onay|kurtarma|aktivasyon) kod\w*`, `kurtarma (?:kelime|ifade|cumle|anahtar)\w*`, `(?:gizli|ozel|api|erisim|guvenlik) anahtar\w*`,
	`(?:kredi )?kart\w* numara\w*`,
	// Arabic
	`[وفبلك]?(?:ال|ل)?كلم(?:ه|ات) (?:ال)?(?:سر|مرور|دخول|استرداد|استعاده)\pL{0,3}`, `[وفبلك]?(?:ال|ل)?رقم\pL? (?:ال)?سري\pL{0,3}`,
	`[وفبلك]?(?:ال|ل)?رمز\pL? (?:ال)?(?:سري|دخول|مرور|وصول|تحقق|امان|باب|بوابه|انذار|خزنه|خزينه|قفل|استرداد)\pL{0,3}`, `[وفبلك]?(?:ال|ل)?عبار(?:ه|ات) (?:ال)?(?:مرور|سر|سريه|استرداد)\pL{0,3}`,
	`[وفبلك]?(?:ال|ل)?(?:باسوو?رد|توكن)\pL{0,2}`, `[وفبلك]?(?:ال|ل)?مفتاح (?:ال)?(?:وصول|سري|تشفير|خاص|api)\pL{0,2}`, `[وفبلك]?رقم (?:ال)?بطاق\pL*`,
	// Hindi and Urdu
	`पास ?वर्ड`, `पासकोड`, `पासफ्रेज`, `कूटशब्द`, `गुप्त (?:कोड|शब्द|कुंजी|संख्या)`, `(?:एक्सेस|सुरक्षा|सिक्योरिटी|रिकवरी|पिन) (?:कोड|कुंजी|शब्द)`, `ओटीपी`, `(?:एपीआई|api) (?:की|कुंजी)`, `कार्ड (?:का )?नंबर`,
	`پاس ?ورڈ`, `پاس ?كوڈ`, `پاس ?فريز`, `خفيه (?:كوڈ|لفظ|الفاظ|نمبر|كليد)`, `(?:رسائي|سيكيورٹي|سيكورٹي|ريكوري|پن|تصديقي) كوڈ`, `كارڈ (?:كا )?نمبر`,
)

// maybe are names that also mean something else. They count when a value is said.
var maybe = apart(`pins?`, `(?:the|my|our|your|wi-?fi) pass`, `combination (?:of|for|to) (?:the |my |our )?(?:safe|lock|vault|door)`, `(?:tresor|safe|schloss)\w*kombination`, `keys?`, `tokens?`, `secrets?`, `schlussel\w*`, `anahtar\w*`, `jeton\w*`, `belirtec\w*`, `cles?`, `claves?`, `llaves?`, `[وفبل]?(?:ال)?مفتاح\pL?`, `[وفبل]?(?:ال)?رمز\pL?`,
	`कुंजी`, `चाबी`, `पिन`, `टोकन`, `كليد`, `چابي`, `پن`, `ٹوكن`)

// codes are names of nearly anything. They count when a person says one with a number: "the door opens with the code 7391".
var codes = apart(`codes?`, `kod\w*`, `codigos?`, `[وفبل]?(?:ال)?كود`, `कोड`, `كوڈ`, `combination`)

// ofThings stand before a code that opens nothing.
var ofThings = words(`status error exit http country area postal postcode zip source qr bar product return promo colour color fehler status-code code-block discount country-code vat`)

// several are names of more than one: "passwords" are mostly those of everybody.
var several = pattern(`(?:words|worter\w*|phrases|codes|keys|tokens|secrets|pins|numbers|nummern|credentials|contrasenas|claves|llaves|cles|jetons|identifiants|senhas)$|^(?:mots|phrases|codes|cles|codigos|frases|palabras|numeros) |(?:sifre|parola|anahtar)(?:ler|lar)\w*|كلمات|عبارات|مفاتيح`)

// noIs are names of languages that say no "is", or say it last.
var noIs = pattern(`sifre|parola|kod\w*$|anahtar|kelime|numara|\p{Arabic}|\p{Devanagari}`)

// others are words that make something else of the name before them: a password manager, the key point.
var others = words(
	`manager managers reset resets field fields page pages policy policies rule rules prompt prompts screen form forms dialog dialogs box input inputs length strength hash hashes hashing file files store storage
	vault protection change changes check checks checker generator generators hint hints requirement requirements login authentication expiry rotation recovery safe entry entries label labels column columns type types`,
	`point points decision decisions idea ideas word words person people question questions feature features part parts thing things figure figures result results takeaway takeaways binding bindings press board value values
	pair pairs account accounts stroke strokes performance metric metrics role roles moment moments fact facts message messages aspect aspects difference reason reasons insight insights concept concepts term terms step steps
	user users customer customers finding findings element elements phrase phrases vault event events name names`,
	`sifirlama yenileme alani sayfasi ekrani kutusu uzunlugu kurali kurallari yoneticisi रीसेट फील्ड पेज मैनेजर ري_سيٹ فيلڈ`,
	`usage count counts limit limits budget budgets cost costs counter counters price prices stream streams window size bucket buckets`)

// otherWord is the same in one word, as German writes it.
var otherWord = regexp.MustCompile(`wor[dt]\w*(?:manager|feld|seite|regel|lange|richtlinie|speicher|datei|abfrage|schutz|anderung|wechsel|reset|starke|hash|safe|tresor)\w*$|^(?:losungsweg|codewort\w*schatz)`)

// ofOther before the name makes something else of it too: "le champ du mot de passe".
var ofOther = pattern(`(?:champ|page|formulaire|longueur|bouton|ecran|campo|pagina|formulario|longitud|boton|pantalla) d(?:u|es?|e la|e las|el) *$|(?:حقل|خانه|صفحه|طول) *$|palabras? *$`)

// is stands before a value.
var is = words(`is are was were be been equals reads becomes ist sind war lautet lauten heißt heisst sei est sont etait sera es son era sea هو هي is: dir`)

// as makes a password of the word before it.
var as = words(`as als comme como`)

// asOne is "as a password" in one word of Arabic, and isNot what forbids it.
var asOne, isNot = pattern(`^ك(?:كلم|رمز|باس)`), pattern(`(?:^| )[وف]?لا `)

// isLast is the same behind the value.
var isLast = words(`है हैं هے هيں था تها`)

// joins begin a part of the sentence with a subject of its own.
var joins = words(`because since if when whenever unless until while weil da damit wenn falls sobald bis car parce quand lorsque puisque porque cuando mientras لان اذا عندما cunku eger क्योंकि अगर जब كيونكه اگر جب`)

// still are words before a value that change nothing about it.
var still = words(`now still already currently simply just really actually again called named jetzt einfach nun noch weiterhin maintenant simplement toujours ahora simplemente siempre الان simdi अब اب ab hala the-word`)

// leads begin a phrase that says what something is, and not what it is called. "The password is the name of the shop" is
// for people who know it.
var leads = words(
	`a an the this that these those my your his her our their its another one some any no none not never what how when why who where which it you we they i he she there here`,
	`der die das ein eine einen einem einer eines mein meine dein deine sein seine ihr ihre unser unsere kein keine keinen dieser diese dieses jeder jede jedes nicht nie niemals wie was wer wo es sie wir ich er`,
	`le la les l un une des mon ma mes ton ta son sa notre votre leur ce cette ces aucun aucune pas jamais que qui ou comment il elle on nous vous je tu`,
	`el los las una unos mi mis tu tus su sus nuestro nuestra este esta estos ningun ninguna no nunca como donde quien cual yo`,
	`ليس ليست لا هذا هذه اي bir bu su o kim ne`)

// goes are words after "is" that say what happens to it, or where it is.
var goes = words(
	`in on at under inside into with within without from for to of by like as than per via up down out over off between behind before after beyond about against
	required needed necessary mandatory optional stored kept saved held written sent shown hidden hashed salted encrypted encoded read set changed reset rotated revoked expired masked redacted asked typed entered checked used
	given taken generated created made passed mounted printed logged found forgotten lost shared stolen leaked exposed removed deleted replaced renewed issued signed verified validated trimmed cut copied pasted noted
	being getting going supposed meant allowed forbidden limited bound tied part full only`,
	`im in am an auf bei unter mit ohne aus von vom zu zum zur fur nach seit pflicht notig erforderlich gespeichert abgelegt geschrieben geschickt gezeigt verborgen versteckt gehasht verschlusselt gesetzt geandert abgelaufen
	vergessen verloren geteilt verboten erlaubt optional`,
	`dans sur sous avec sans par pour de du d en obligatoire necessaire requis requise stocke stockee garde gardee chiffre chiffree change changee expire expiree oublie oubliee perdu perdue interdit interdite facultatif`,
	`en sobre bajo con sin por para de del obligatoria necesaria guardada cifrada cambiada caducada olvidada perdida prohibida opcional`,
	`في علي من تحت الي مع بدون محفوظه محفوظ مطلوبه مطلوب مشفره`,
	`में से पर को के जरूरी आवश्यक गुप्त गलत सही लंबा लंबे अलग सुरक्षित नहीं पुराना नया खाली ميں سے پر كو كے ضروري خفيه غلط صحيح لمبا الگ محفوظ نهيں پرانا نيا خالي رखा रखे जाता जाते गया गए سكتا سكتے چاهيے`)

// like are words that say what a password is like. More words after them can be a pass phrase.
var like = words(
	`too very so always valid invalid wrong right correct incorrect missing empty blank unknown known old new secret secure insecure weak strong long short longer shorter complicated complex simple easy hard different
	same ready gone public private personal local unique random safe unsafe bad good fine ok okay available enough important sensitive confidential case-sensitive annoying boring better best longest visible invisible
	outdated temporary permanent broken present absent alphanumeric numeric unguessable strange crucial everything nothing`,
	`zu sehr so immer gultig ungultig falsch richtig fehlt leer unbekannt bekannt alt neu geheim sicher unsicher schwach stark lang kurz langer kurzer kompliziert einfach leicht schwer anders gleich verschieden offentlich
	privat einzigartig zufallig gut schlecht wichtig lastig sichtbar einmalig`,
	`trop tres si toujours valide invalide faux fausse correct correcte vide inconnu inconnue vieux nouveau nouvelle secret secrete sur sure faible fort forte long longue court courte complique simple facile difficile
	different differente unique bon bonne important importante`,
	`demasiado muy tan siempre valida invalida incorrecta correcta vacia desconocida vieja nueva secreta segura insegura debil fuerte larga corta complicada sencilla facil dificil distinta diferente unica buena mala importante`,
	`طويله قصيره قويه ضعيفه سريه جديده قديمه خاطيه صحيحه مهمه طويل قصير قوي سري`,
	`uzun kisa guclu zayif gizli yeni eski yanlis dogru onemli`)

// kinds stand where a program or a form says what belongs there.
var kinds = words(`string text str bool boolean true false null nil none undefined number int integer object array secret password passwort token key value name type username user login email id hash bearer basic
	optional required todo tbd na n/a yes no on off default auto env file path url uuid hidden sensitive redacted masked encrypted plaintext placeholder manual manually`)

// follows are words that can stand right after the name.
var follows = words(
	`of for to in into on at from with without by as and or but nor so that which who whose where when while if because until unless than then is are was were be been has have had must should shall may might can could
	will would do does did not never always only also just here there again once twice anywhere everywhere somewhere over under between before after behind beside inside outside through every each per via like please expires
	expire changes change works work needs need gets get goes go belongs belong stays stay comes come lives lies lie ends begins means looks stands it you we they i he she now today tomorrow yet still too either any all
	itself themselves alone together length unless reads equals longer shorter stored kept written shown hidden protected based as`,
	`fur der die das des dem den im ist sind war lautet lauten heißt muss mussen soll sollen darf durfen kann konnen nie niemals nicht und oder aber wird werden hat haben zu zum zur vom von bei auf an am als wenn weil dass
	damit nur immer bitte steht stehen liegt liegen gehort gehoren kommt kommen andert andern gilt gelten mit ohne aus nach vor uber unter pro je sofort weg auch sein ein eine selbst wieder fehlt`,
	`comme de du des d pour dans sur est sont doit doivent ne n et ou a au aux avec sans par que qui quand si jamais toujours expire change en sous chez pas y peut plus`,
	`como del para en es son debe deben no y o al con sin por cuando nunca siempre caduca cambia bajo tiene tienen puede sea se`)

// verbs come right after the name in German: "bevor du ein Passwort änderst".
var verbs = regexp.MustCompile(`^(?:ein|aus|ab|an|be|ver|weiter|mit|auf)?(?:ge)?(?:ander|schreib|speicher|brauch|geb|gib|zeig|schick|send|nutz|wend|setz|losch|teil|notig|frag|kenn|leg|les|sag|nenn|tipp|merk|gess|giss|lier|rat|druck|sehe|sieh|kopier|erneuer|wechsel)\w{0,4}$`)

// subjects are words before "is the password" and "as a password" that name none.
var subjects = words(`it this that what which who here there everything nothing something anything these those one thing things they he she same name security word es das dies was wer hier da alles nichts
	c ce cela ca quoi qui ici tout rien eso esto que aqui todo nada lo هذا هذه ما هنا bu su ne यह वह ये يه وه`)

// polite are the few words after a sentence that are no value.
var polite = words(`thanks thank please ok okay yes no then and but so sorry got done danke bitte gut ja nein dann und merci oui non d.accord puis et gracias si vale luego y شكرا نعم حسنا tesekkurler tesekkur tamam evet lutfen
	सही धन्यवाद ठीक हाँ شكريه جي ٹهيك though too either right`)

// numbers that are written out, and what is counted.
var (
	numbers = words(`one two three four five six seven eight nine ten twelve fourteen sixteen twenty ein zwei drei vier funf sechs sieben acht neun zehn zwolf sechzehn zwanzig deux trois quatre cinq six huit dix douze seize
		dos tres cuatro cinco seis ocho diez doce dieciseis iki uc dort bes alti sekiz on اربعه سته ثمانيه عشره चार छह आठ दस बारह`)
	units = words(`characters character chars signs letters digits digit words word days day weeks months month years year hours hour minutes minute seconds times bits bit bytes byte users people percent attempts tries tokens
		token keys key passwords codes factors factor euros dollars entries lines pages of places or and to
		zeichen buchstaben ziffern stellen worter tage tagen wochen monate monaten jahre stunden minuten mal versuche stellig
		caracteres lettres chiffres mots jours mois ans heures fois letras cifras digitos palabras dias meses anos horas veces
		karakter harf hane haneli rakam gun ay kelime saat dakika kez حرفا احرف ارقام رقما يوما ايام شهور كلمات مرات अक्षर अक्षरों अंक अंकों दिन दिनों महीने शब्द बार حروف هندسوں دن الفاظ`)
)

// saysHow is the end of a word that tells what something is like.
var saysHow = regexp.MustCompile(`(?:ed|ing|able|ible|ful|less|ous|ive|ant|ent|ally|ly|ic|al|en|bar|lich|ig|sam|los)$`)

// parts end a part of a sentence.
var parts = pattern(`[,،;:—–(]| (?:ve|ama|fakat|ancak|cunku|और|लेकिन|पर|क्योंकि|اور|ليكن|كيونكه|لكن|لان) | (?:[وف]لا|ولكن) `)

// rules are words of a rule, a wish, a question or a complaint. Those of the languages of noIs stand apart: what is a verb
// in one language is a name in another.
var rules = ruleOf(
	`never|always|dont|don.t|do not|must|should|shall|may|can|cannot|can.t|have to|has to|had to|needs?|wants?|wish|prefer|please|ask|asks|avoid|without|not|nobody|nowhere|no|hate|every|whenever|forget|forgot|lost|lose|when|if|say|explain|at least|at most`,
	`store|keep|put|use|write|send|show|hide|mask|rotate|change|check|tell|remind|make|let|give|save|encrypt|reset|remember|add|remove|leave|type|enter|generate|test`,
	`nie|niemals|immer|nicht|kein\w*|muss\w*|soll\w*|darf|durfen|bitte|kann|konnen|will|mochte|frage?|ohne|vergess\w*|vergisst|speicher\w*|schreib\w*|leg|lege|zeig\w*|jedes|wenn|brauch\w*|mindestens|hochstens|gehor\w*`,
	`jamais|toujours|ne|n[’']\w+|pas|doit|doivent|dois|faut|peut|veux|voudrais|prefere|demande[\w-]*|dis-moi|sans|evite\w*|mets|mettre|garde\w*|ecris|ecrire|chaque|oublie\w*|quand|moins`,
	`nunca|jamas|siempre|debe\w*|hay que|tiene\w* que|puede\w*|quiero|prefiero|pregunta\w*|pide\w*|sin|evita\w*|guarda\w*|escrib\w*|cambia\w*|pon|cada|olvid\w*|cuando|menos`,
)

var rulesThere = ruleOf(
	`en az|en fazla|en cok|asla|hicbir|hic|daima|her|lutfen|gerek\w*|lazim|iste\w*|istiyorum|\w*(?:mali|meli|malidir|melidir|maz|mez)|(?:yaz|paylas|koy|sakla|kullan|goster|gonder|soyle|degistir|unut|iste|birak|ekle|kaydet)(?:ma|me|mayin|meyin)?|yok|sor|degil|unutuyorum`,
	`ابدا|دائما|[وف]?لا|لن|يجب|ينبغي|فضلك|اريد|افضل|اسال\pL*|اطلب|بدون|ممنوع|احفظ|ضع|غير|لازم|يمكن|استخدم|كل|انسي`,
	`कभी|हमेशा|मत|नहीं|न|ना|चाहिए|कृपया|पूछ\S*|बिना|रखें|रखो|लिखें|लिखो|बदल\S*|सकता|सकते|सकती|हर|भूल\S*`,
	`كبهي|هميشه|مت|نهيں|نه|چاهيے|براه|پوچه\S*|بغير|ركهيں|ركهو|لكهيں|لكهو|بدل\S*|سكتا|سكتے|هر|بهول\S*`,
)

func ruleOf(all ...string) *regexp.Regexp {
	return pattern(` (?:` + strings.ReplaceAll(strings.Join(all, "|"), " ", "  ") + `) `) // see padded
}

// sets and to stand around the name when somebody gives the secret another value: "change the password to sunflower".
var (
	sets = regexp.MustCompile(` (?:set|sets|change|changed|reset|put|mets|mettez|change[rz]?|cambia|cambie|pon|setz\w*|ander\w*|stell\w*|gesetzt|geandert) `)
	to   = words(`to auf`)
	toFr = words(`a en`) // which are other words in English
	isDe = regexp.MustCompile(`wort|wor[td]e|schlussel|geheim|zahl|daten|losung|nummer`)
	isFr = regexp.MustCompile(`passe|secret|cles?\b|jeton|mdp|contrasena|clave|codigo|frase|palabra`)
)

// itIs before the name leads back to what was said before it: "sunflower, that's the password".
var itIs = regexp.MustCompile(`(?:^|[,;:–-] *)(?:and )?(?:that.?s|that is|this is|it.?s|it is|das ist|es ist|c.est|eso es|es|bu) (?:[\pL.’\']+ ){0,3}$`)
