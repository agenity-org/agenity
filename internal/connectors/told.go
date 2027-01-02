package connectors

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/safety"
)

// A person says yes to all that a file says. So each of its values is told: by a sentence of this list, or in a place of its
// own on the page. The news of a version are the difference between two such lists. A value that nobody has written down here
// makes a file refused, so no new field can come in without a word.

// rule is how the values under one name of the file are told.
type rule struct {
	// says makes the sentence, "" when there is nothing to say. nil: the page has a place for it, such as for a name, or it
	// changes nothing for anybody, such as the sound of a voice. A new version that has another one says so.
	says func(one thing) string
	// seen: the page shows it in a place of its own before the yes, so its sentence is for the news alone.
	seen bool
	// always: something holds too when the file does not say it.
	always bool
	// rough: the sentence says less than the value, so a new version also says that the value is another one.
	rough bool
	// brought: only the connectors that come with Agenity or its installation can say it.
	brought bool
}

// thing is a value, and that to which it belongs: the connector, one of its services or an account that it asks for.
type thing struct {
	c  *Connector
	g  *Gift
	a  *Ask
	is reflect.Value
}

func (t thing) String() string {
	var all []string
	switch t.is.Kind() {
	case reflect.Slice:
		for i := range t.is.Len() {
			all = append(all, fmt.Sprint(t.is.Index(i)))
		}
		return strings.Join(all, ", ")
	case reflect.Map:
		for _, name := range t.is.MapKeys() {
			all = append(all, fmt.Sprintf("%v=%v", name, t.is.MapIndex(name)))
		}
		slices.Sort(all)
		return strings.Join(all, ", ")
	}
	return fmt.Sprint(t.is)
}

// name is that of the service or the account, or of the connector.
func (t thing) name() string {
	switch {
	case t.g != nil:
		return t.g.Name
	case t.a != nil:
		return t.a.Name
	}
	return t.c.Name
}

// says is a sentence with the value in it.
func says(sentence string) rule {
	return rule{says: func(t thing) string { return fmt.Sprintf(sentence, t) }}
}

// named is one with the name of the service and the value.
func named(sentence string) rule {
	return rule{says: func(t thing) string { return fmt.Sprintf(sentence, t.name(), t) }}
}

// fact is a sentence that holds as soon as there is a value.
func fact(sentence string) rule {
	return rule{says: func(thing) string { return sentence }, rough: true}
}

// leads is a sentence with the host of an address on which a person can press.
func leads(sentence string) rule {
	return rule{says: func(t thing) string { return fmt.Sprintf(sentence, HostOf(t.String())) }, rough: true}
}

// registers is the program for which people sign in there: one that the file names, or one that a person registers there and types.
var registers = rule{says: func(t thing) string {
	for _, a := range t.c.Asks {
		for _, f := range a.Fields {
			if t.String() == "{"+f.ID+"}" {
				return fmt.Sprintf("People sign in there for a program that you register there. You type its %s.", f.Name)
			}
		}
	}
	return fmt.Sprintf("People sign in there for the registered program %s.", t)
}}

func (r rule) alsoSeen() rule { r.seen = true; return r }

var (
	quiet rule
	// reached is an address that Agenity or the adapter calls: see addresses, and the sentences of Calls.
	reached rule
	brings  = rule{brought: true}
)

// SpeaksForIt is what a person reads of an adapter, before they add its connector and wherever they give it an account.
const SpeaksForIt = "A program of its own speaks for it. It runs apart from Agenity and gets only the account that you give it."

// told has a rule for each field of a file, by its name there. The values of a service stand under its kind.
var told = map[string]rule{
	"id": quiet, "name": quiet, "about": quiet, "picture": quiet, "release": quiet,
	"page":    leads("It has a page at %s.").alsoSeen(),
	"adapter": fact(SpeaksForIt),
	"reaches": {says: func(thing) string { return "" }}, // the sentences of Calls have all of it

	"settings.hub": brings, "settings.programs_file": brings, "settings.hides": brings,

	"knows.names": quiet, "knows.fits.models": fact("It says itself how much its models have to be told."), "knows.fits.skill": quiet, "knows.fits.program": quiet,
	"knows.fits.level": quiet, "knows.fits.on": quiet, "knows.fits.why": quiet, "knows.fits.counts": quiet,

	"faults.status": quiet, "faults.code": quiet, "faults.words": quiet, "faults.means": quiet, "faults.says": quiet,
	"faults.link":  leads("When something fails, it can send you to %s."),
	"faults.again": {says: func(t thing) string { return "When it says that it has not begun, agents call again." }},

	"asks.id": quiet, "asks.address": reached,
	"asks.with": {says: func(t thing) string {
		if t.String() != WithThere {
			return ""
		}
		return fmt.Sprintf("For %s you sign in where it says itself. You see where that is before you go there.", t.name())
	}, rough: true},
	"asks.name":      says("It asks for an account: %s.").alsoSeen(),
	"asks.scope":     {says: func(t thing) string { return fmt.Sprintf("The sign-in for %s asks for these rights: %s.", t.name(), t) }},
	"asks.get_key":   leads("For a key it sends you to %s.").alsoSeen(),
	"asks.fields.id": quiet, "asks.fields.name": quiet, "asks.fields.hint": quiet, "asks.fields.secret": quiet, "asks.fields.optional": quiet,
	"asks.fields.setting": brings,

	"gives.kind": {seen: true, says: func(t thing) string {
		if t.g.Keys != nil {
			return fmt.Sprintf("It can keep the secrets of Agenity, once somebody chooses it: %s.", t.name())
		}
		of := strings.ReplaceAll(t.g.Kind, "-", " ")
		switch t.g.Kind {
		case PDF:
			of = "PDF files"
		case Way:
			of = "the way between devices"
		case Kit:
			of = "projects in " + t.g.Kit.Part
			if t.g.Kit.Part == kits.Starts {
				of = "the commands of each project"
			}
		case Browser:
			of = "the browser of tests"
		}
		return fmt.Sprintf("It is there for %s: %s.", of, t.name())
	}},
	"gives.agents": quiet, "gives.tools": quiet, // their files say nothing more, and the kind is told
	"gives.form": {rough: true, says: func(t thing) string {
		if t.String() == FormImage || t.String() == FormCommands {
			return ""
		}
		return map[string]string{
			Kit:          "It gets what the checks of these projects write into their reports.",
			Meaning:      "It gets numbers for what the texts of your projects and the questions about them mean, and no text.",
			MeaningModel: "It gets the texts of your projects, and what people and agents look for.",
			Relations:    "It gets which texts, tickets and files of your projects belong together, by their names.",
			Browser:      "It gets the version of the browser that a project needs, and nothing else of the project.",
		}[t.g.Kind]
	}},
	"gives.by": quiet, "gives.id": quiet, "gives.name": quiet, "gives.about": quiet,
	"gives.account": {seen: true, says: func(t thing) string {
		if t.c.ask(t.String()).Implied {
			return ""
		}
		return fmt.Sprintf("%s works with the account %s.", t.name(), t.c.ask(t.String()).Name)
	}},
	"gives.address": reached,

	"gives.models.id": quiet, "gives.models.name": quiet, "gives.models.about": quiet, "gives.models.account": quiet,
	"gives.models.offers": reached,
	"gives.models.env":    brings, "gives.models.programs": brings, "gives.models.hosts": brings,
	"gives.models.get_key":       leads("For a key it sends you to %s."),
	"gives.models.login":         says("To sign in, it tells people to type this on their computer: %s"),
	"gives.models.key_file":      brings,
	"gives.models.usd_per_day":   says("All agents together may use it for %s US dollars a day."),
	"gives.models.speech.listen": fact("It hears what people say, and writes it down."),
	"gives.models.speech.speak":  fact("It reads aloud, so it gets what agents write to people."),
	"gives.models.speech.voices": quiet, "gives.models.speech.languages": quiet,
	"gives.models.plan.ask": reached, "gives.models.plan.form": quiet, "gives.models.plan.alone": quiet,
	"gives.models.models.id": quiet, "gives.models.models.name": quiet, "gives.models.models.context": quiet, "gives.models.models.answer": quiet,
	"gives.models.models.price.in": quiet, "gives.models.models.price.cached": quiet, "gives.models.models.price.out": quiet, "gives.models.models.price.written": quiet,
	"gives.models.models.price.peak.times": quiet, "gives.models.models.price.peak.utc": quiet,
	"gives.models.models.price.long.over": quiet, "gives.models.models.price.long.in": quiet, "gives.models.models.price.long.cached": quiet, "gives.models.models.price.long.out": quiet, "gives.models.models.price.long.written": quiet,
	"gives.models.models.limits.tokens_per_minute": quiet, "gives.models.models.limits.together": quiet,
	"gives.models.models.measured": fact("It says itself how good its models are."),
	"gives.models.models.leads":    fact("Who connects it begins with a model of it for the lead."),
	"gives.models.models.speaks":   fact("A model of it can answer as Agenity itself."),
	"gives.models.models.starts":   brings,
	"gives.models.models.tried":    quiet, "gives.models.models.skills": quiet,

	"gives.voice.needs": named("%s needs: %s"),
	"gives.voice.costs": named("%s costs: %s"),
	"gives.voice.suggest": {says: func(t thing) string {
		return fmt.Sprintf("%s stands before other voices, where people choose one.", t.name())
	}},
	"gives.voice.listens.model":  fact("It hears what people say, and writes it down."),
	"gives.voice.speaks.model":   fact("It reads aloud, so it gets what agents write to people."),
	"gives.voice.listens.voices": quiet, "gives.voice.listens.languages": quiet, "gives.voice.speaks.voices": quiet, "gives.voice.speaks.languages": quiet,
	"gives.voice.sound": quiet, "gives.voice.try": quiet,
	"gives.voice.hears":              named("Who hears you with %s: %s"),
	"gives.voice.runs.at":            quiet,
	"gives.voice.runs.listens.image": says("For it Agenity starts the program %s at its computers."),
	"gives.voice.runs.speaks.image":  says("For it Agenity starts the program %s at its computers."),
	"gives.voice.beside.image":       says("For it Agenity starts the program %s on its own computer. That reaches the whole internet."),
	"gives.voice.page.from":          reached, "gives.voice.page.files.name": quiet, "gives.voice.page.files.sha256": quiet, "gives.voice.page.files.bytes": quiet, "gives.voice.page.files.languages": quiet,

	"gives.place.trust": {always: true, says: func(t thing) string {
		switch {
		case places.IsCluster(t.c.ID):
			return "Each agent that it starts has a container of its own in the cluster in which Agenity runs."
		case t.g.Form == FormImage:
			return "Each agent that it starts has a container of its own on the computer of Agenity."
		}
		switch t.g.Place.trust() {
		case "stranger":
			return "Its computers belong to strangers."
		case "own":
			return "It says that its computers are yours. So projects that not everybody may read can run there."
		}
		return "It says that its computers were checked. So projects that not everybody may read can run there."
	}},
	"gives.place.for": {always: true, says: func(t thing) string {
		if t.g.Form == FormImage {
			return "" // the sentence before says it
		}
		switch p := t.g.Place; {
		case p.takes(ForAgents) && p.takes(ForPrograms):
			return "Agents and programs can run on its computers, with the code and the accounts that they work with."
		case p.takes(ForAgents):
			return "Agents can run on its computers, with the code and the accounts that they work with."
		}
		return "No agent runs on its computers, only programs such as that of a voice."
	}},
	"gives.place.usd_per_hour": says("It says that an hour there costs %s US dollars."),
	"gives.place.internet":     fact("What runs there reaches the whole internet."),
	"gives.place.levels":       says("It says how much it keeps from the owners of its computers: %s."),
	"gives.place.image":        says("Agents there start from the image %s."),
	"gives.place.get_key":      leads("For a key it sends you to %s."),

	"gives.code.id": quiet, "gives.code.name": quiet, "gives.code.server": quiet, "gives.code.address": reached,
	"gives.code.key_file": brings, "gives.code.client_id_file": brings, "gives.code.client_secret_file": brings,
	"gives.code.client_id": registers,

	"gives.service.rights":     named("The account for %s needs these rights: %s."),
	"gives.service.no_tickets": named("%s has no tickets: %s"),
	"gives.service.tokens":     says("Agents get the token of your account as %s."),
	"gives.service.nested":     quiet, "gives.service.pair": quiet, "gives.service.named": quiet, "gives.service.undated": quiet, "gives.service.apart": quiet,
	"gives.service.words": quiet, "gives.service.files": quiet, "gives.service.links.change": quiet, "gives.service.links.commit": quiet,
	"gives.service.links.file": quiet, "gives.service.links.newest": quiet, "gives.service.links.lines": quiet,
	"gives.service.new_token.page": quiet, "gives.service.new_token.help": named("Whoever connects an account of %s reads: %s"),
	"gives.service.sign_in.consent": quiet, "gives.service.sign_in.token": quiet,
	"gives.service.sign_in.scopes": named("The sign-in for %s asks for these rights: %s."),
	"gives.service.hosts":          brings, "gives.service.whole_host": brings, "gives.service.scheme": brings, "gives.service.headers": brings, "gives.service.unchanged": brings,
	"gives.service.public": brings, "gives.service.looks": brings, "gives.service.ssh": brings,
	"gives.service.registry.address": brings, "gives.service.registry.key": brings,
	"gives.service.workflow.at": brings, "gives.service.workflow.text": brings, "gives.service.workflow.reads": brings,

	"gives.documents.sites": fact("It opens what people share with each other there too, as far as each of them may open it."),

	"gives.signin.client_id":      registers,
	"gives.signin.scopes":         says("The sign-in asks for these rights too: %s."),
	"gives.signin.with":           says("It sends people to the sign-in with these words: %s."),
	"gives.signin.world":          fact("Anybody in the world can have an account there."),
	"gives.signin.people.form":    fact("It brings the list of the people who can come in here."),
	"gives.signin.people.address": reached, "gives.signin.people.account": quiet,
	"gives.signin.people.push": fact("It can send who can come in here, when you give it a key for that."),
	"gives.signin.people.adds": fact("Users that are made or removed here can be made or switched off there."),
	"gives.signin.people.id":   says("It is the same user here when it says the same %s of them."),
	"gives.signin.people.page": leads("To add users it sends you to %s."),
	"gives.signin.people.hint": says("It tells you, when you let it send its users: %s"),

	"gives.map.leaves": {always: true, says: func(t thing) string {
		if t.g.Form == FormImage {
			return "It reads the code of the projects inside Agenity, and sends nothing away."
		}
		return "It gets the code of each project for which it draws the map."
	}},

	"gives.scans.letters": {always: true, says: func(t thing) string {
		says := "It gets the picture of each page that is a scan or a photo."
		if t.g.Form == FormImage {
			says = "It reads the pictures of pages inside Agenity, and sends nothing away."
		}
		if of := t.g.Scans.Letters; len(of) > 0 {
			says += " It reads these letters: " + strings.Join(of, ", ") + "."
		}
		return says
	}},
	"gives.pdf": {always: true, says: func(t thing) string {
		if t.g.Form == FormImage {
			return "It reads PDF files inside Agenity, and sends nothing away."
		}
		return "It gets the PDF files of the projects that use it."
	}},
	"gives.way": quiet, "gives.keys": quiet, "gives.meaning": quiet, "gives.relations": quiet, // their kind says it all
	"gives.kit.part": quiet, "gives.kit.says": quiet, "gives.kit.packages": quiet, "gives.kit.endings": quiet, "gives.kit.tests": quiet, "gives.kit.decides": quiet, "gives.kit.locks": quiet,
	"gives.kit.projects":   says("It is for projects with one of these files at the top: %s."),
	"gives.kit.tools.name": says("Each of these projects gets this program: %s."), "gives.kit.tools.version": quiet, "gives.kit.tools.named": quiet,
	"gives.kit.hosts": says("The checks can reach %s, in every project where this language is on."),
	"gives.kit.keeps": quiet,
	"gives.kit.commands": {says: func(t thing) string {
		if t.is.Len() == 0 {
			return ""
		}
		var all []string
		for _, name := range slices.Sorted(maps.Keys(t.g.Kit.Commands)) {
			all = append(all, name+": "+strings.Join(t.g.Kit.Commands[name].Run, "; "))
		}
		return "Agenity runs these commands in each of these projects, apart from everything else. " + strings.Join(all, " | ")
	}, rough: true},
	"gives.kit.reports.file": quiet, "gives.kit.reports.form": quiet, "gives.kit.reports.tool": quiet,
	"gives.model.model": quiet,

	"gives.safety.looks_for": {always: true, says: func(t thing) string {
		if t.g.Form == FormImage {
			return "It looks for " + safety.LooksFor[t.String()] + " inside Agenity, and sends none of the files away."
		}
		return "It gets " + map[string]string{
			safety.Library:  "the lists of the libraries of each project that it looks through.",
			safety.Insecure: "the code of each project that it looks through.",
			safety.Secret:   "the files of each project that it looks through, with each password that stands in them.",
		}[t.String()]
	}},

	"gives.browser.has":           says("The tests of projects drive this browser of it, beside their code: %s."),
	"gives.browser.version.files": quiet, "gives.browser.version.words": quiet,
	"gives.browser.from": {rough: true, says: func(t thing) string {
		var hosts []string
		for _, from := range t.g.Browser.From {
			host := cmp.Or(HostOf(from), t.c.typed(from))
			if !slices.Contains(hosts, host) {
				hosts = append(hosts, host)
			}
		}
		return "Agenity fetches the browser from " + strings.Join(hosts, ", ") + "."
	}},
	"gives.browser.sets": {says: func(t thing) string {
		return "The tests get these variables with it: " + strings.ReplaceAll(t.String(), "{folder}", "(its folder)") + "."
	}},
	"gives.browser.lacks.browser": quiet, "gives.browser.lacks.libraries": quiet, "gives.browser.lacks.display": quiet, "gives.browser.others": quiet,
	"gives.browser.libraries": says("Where the browser does not start, people read that they can type this on the computer of Agenity: %s"),

	"gives.release.program.from": {rough: true, says: func(t thing) string {
		return fmt.Sprintf("A step that needs %s gets this program from %s, and it runs there with the keys of that step. You accept each such step by itself.", t.g.Release.Program.Name, HostOf(t.String()))
	}},
	"gives.release.program.name": quiet, "gives.release.program.version": quiet, "gives.release.program.packed": quiet, "gives.release.program.files": quiet,
	"gives.release.steps.title": says("It proposes a step: %s."), "gives.release.steps.key": quiet, "gives.release.steps.step": quiet,

	"gives.events.of": {always: true, says: func(t thing) string {
		return fmt.Sprintf("It hears what happens in the projects that use it: %s.", cmp.Or(t.String(), "everything"))
	}},
}

func init() { // the programs that a voice starts at a place have one form
	for _, program := range []string{"runs.listens", "runs.speaks", "beside"} {
		for _, field := range []string{"args", "env", "key_env", "path", "keeps", "fetches_mib", "settings.at", "settings.text", "memory_mib", "cores", "card_memory_mib", "ready", "chart"} {
			told["gives.voice."+program+"."+field] = quiet
		}
	}
}

// spoken is one of the list, and the field from which it comes.
type spoken struct {
	field, text string
	seen        bool
}

// kept is a value of which no sentence says all.
type kept struct {
	is    string
	rough bool // one says a part of it
}

// typed says in words where a person types the address that begins with such a field, "" when none does.
func (c *Connector) typed(address string) string {
	for _, a := range c.Asks {
		for _, f := range a.Fields {
			if inBraces.FindString(address) == "{"+f.ID+"}" {
				return "the address that you type under " + f.Name
			}
		}
	}
	return ""
}

// tells makes the list. values are those of which no sentence says all, by what they belong to and by their field.
func (it Item) tells() (all []spoken, values map[string]map[string]kept, err error) {
	values = map[string]map[string]kept{}
	say := func(field, text string, seen bool) {
		if text != "" && !slices.ContainsFunc(all, func(s spoken) bool { return s.text == text }) {
			all = append(all, spoken{field, text, seen})
		}
	}
	for _, host := range it.inFile() {
		host = cmp.Or(it.typed(host), host)
		say("", "It talks with "+host+".", true)
	}
	var walk func(field, at, owner string, one thing)
	leaf := func(field, at, owner string, one thing) {
		r, known := told[field]
		if one.is.IsZero() && !r.always {
			return
		}
		if !known {
			err = cmp.Or(err, fmt.Errorf("%s: Agenity has no words for what it does, so nobody can say yes to it", field))
			return
		}
		if r.brought && it.Origin == Own {
			err = cmp.Or(err, fmt.Errorf("%s is for the connectors that an installation brings", field))
		}
		if r.says != nil {
			text := r.says(one)
			err = cmp.Or(err, line(field, text, 600))
			if say(field, text, r.seen); !r.rough {
				return
			}
		}
		is := one.String()
		if host := HostOf(is); host != "" { // another host has a sentence of its own
			is = strings.Replace(is, host, "", 1)
		}
		if values[owner] == nil {
			values[owner] = map[string]kept{}
		}
		values[owner][at] = kept{is, r.rough}
	}
	walk = func(field, at, owner string, one thing) {
		v := one.is
		switch {
		case v.Kind() == reflect.Pointer && v.Type() != pattern:
			if !v.IsNil() {
				one.is = v.Elem()
				walk(field, at, owner, one)
			}
		case v.Kind() == reflect.Slice && v.Type().Elem().Kind() == reflect.Struct:
			for i := range v.Len() {
				one, at, owner := one, fmt.Sprint(at, ".", i), owner
				one.is = v.Index(i)
				switch of := one.is.Addr().Interface().(type) { // these have names of their own, wherever they stand
				case *Gift:
					one.g, at, owner = of, field+".", of.Kind+" "+of.ID
				case *Ask:
					if of.Implied { // the file does not say it
						continue
					}
					one.a, at, owner = of, field+".", of.ID
				}
				walk(field, at, owner, one)
			}
		case v.Kind() == reflect.Struct && v.NumField() > 0: // a kind without fields is one value
			for name, i := range fieldsOf(v.Type()) {
				one.is = v.Field(i)
				if name == "" {
					walk(field, at, owner, one)
					continue
				}
				walk(strings.TrimPrefix(field+"."+name, "."), strings.TrimPrefix(at+"."+name, "."), owner, one)
			}
		default:
			leaf(field, at, owner, one)
		}
	}
	c := it.Connector
	walk("", "", "", thing{c: &c, is: reflect.ValueOf(&c)})
	return all, values, err
}

// pattern is the one pointer that is a value and not a part with fields.
var pattern = reflect.TypeFor[*regexp.Regexp]()

// fieldsOf are the fields of a type that a file can have, by their name there. "" is one whose fields stand beside the others.
func fieldsOf(t reflect.Type) func(func(string, int) bool) {
	return func(yield func(string, int) bool) {
		for i := range t.NumField() {
			f := t.Field(i)
			name, inline, _ := strings.Cut(f.Tag.Get("yaml"), ",")
			switch {
			case name == "-":
				continue
			case f.Anonymous || inline == "inline":
				name = ""
			case name == "": // the values of a service, by its kind
				name = strings.ToLower(f.Name)
			}
			if !yield(name, i) {
				return
			}
		}
	}
}

// Told are the sentences that a person reads before they say yes, beside what the page shows in places of their own: what
// the services are, with whom it talks and for which accounts it asks.
func (it Item) Told() []string {
	all, _, _ := it.tells()
	return texts(all, func(s spoken) bool { return !s.seen })
}

// News are what holds with this version and not with the one before, and what holds no more.
func (it Item) News(before Item) (news, gone []string) {
	now, values, _ := it.tells()
	was, had, _ := before.tells()
	not := func(in []spoken) func(spoken) bool {
		return func(s spoken) bool {
			return !slices.ContainsFunc(in, func(o spoken) bool { return o.text == s.text })
		}
	}
	news, gone = texts(now, not(was)), texts(was, not(now))
	for _, a := range before.Asks {
		if slices.ContainsFunc(it.Asks, func(o Ask) bool { return o.ID == a.ID }) {
			continue
		}
		if a.Implied { // perhaps nobody has
			gone = append(gone, "Whoever has signed in at "+a.Name+" is not signed in there any more.")
			continue
		}
		gone = append(gone, "The accounts for "+a.Name+" are removed.")
	}
	for _, g := range before.Gives {
		if _, is := it.gift(g.Kind, g.ID); g.Kind == Documents && !is {
			gone = append(gone, "What was read in the folders of "+g.Name+" goes out of the Library, for everybody who has connected them.")
		}
	}
	if it.Adapter != "" && before.Adapter != "" && it.mark != before.mark {
		news = append(news, "Its program has changed.")
	}
	changed := func(owner, name string) {
		var all []string
		for _, in := range []map[string]kept{values[owner], had[owner]} {
			for at := range in {
				a, b, name := values[owner][at], had[owner][at], called(at)
				if a.is == b.is || a.rough != b.rough || name == "release" || slices.Contains(all, name) { // the page shows both releases
					continue
				}
				all = append(all, name)
			}
		}
		if slices.Sort(all); len(all) > 0 {
			news = append(news, "Changed for "+name+": "+strings.Join(all, ", ")+".")
		}
	}
	changed("", it.Name)
	for _, a := range it.Asks {
		changed(a.ID, "the account "+a.Name)
	}
	for _, g := range it.Gives {
		if _, is := before.gift(g.Kind, g.ID); is {
			changed(g.Kind+" "+g.ID, g.Name)
		}
	}
	return news, gone
}

// called is the name in the file for a path from tells: the first one below the connector, the account or the service.
func called(at string) string {
	parts := strings.Split(at, ".")
	switch {
	case parts[0] != "gives" && parts[0] != "asks":
		return parts[0]
	case parts[0] == "gives" && len(parts) > 3: // below the kind of the service
		return parts[3]
	}
	return parts[2]
}

func texts(all []spoken, which func(spoken) bool) []string {
	out := []string{}
	for _, s := range all {
		if which(s) {
			out = append(out, s.text)
		}
	}
	return out
}

// program are the files with which its adapter works: all but the two that the page shows. It finds no others beside it.
func (it Item) program() Files {
	all := Files{}
	for p, b := range it.files {
		if p != FileName && p != it.Picture {
			all[p] = b
		}
	}
	return all
}
