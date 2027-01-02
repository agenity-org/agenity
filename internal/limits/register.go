package limits

import "fmt"

// The limits of Agenity. An ID stands in the rules of persons and in the files of their projects, and stays as it is.
const (
	AskFirst   ID = "ask-first"
	ToolsAsk   ID = "tools-ask"
	AgentsAsk  ID = "agents-ask"
	CirclesAsk ID = "circles-ask"
	ReadersAsk ID = "readers-ask"
	ProofAsk   ID = "proof-ask"
	StepsAsk   ID = "steps-ask"

	RedChecks    ID = "red-checks"
	MoreChecks   ID = "more-checks"
	TestFirst    ID = "test-first"
	TestBusy     ID = "test-busy"
	TestAsked    ID = "test-asked"
	TestFails    ID = "test-fails"
	TestChanges  ID = "test-changes"
	CheckTime    ID = "check-time"
	CheckWaits   ID = "check-waits"
	MainOpen     ID = "main-branch-tickets"
	SkillsAtOnce ID = "skills-at-once"
	LeadPoints   ID = "lead-points"
	LessonsGiven ID = "lessons-given"
	LessonsAsked ID = "lessons-asked"
	HolesAge     ID = "known-holes-age"
	SetAside     ID = "set-aside"
	ReadBusy     ID = "second-reader-busy"
	ReadTakes    ID = "second-reader-time"
	ReadPoints   ID = "second-reader-points"

	CostlyLead   ID = "costly-lead"
	CostlyPerson ID = "costly-person"
	FirstPage    ID = "first-page"
	LeadMoney    ID = "lead-money"
	UnseenMoney  ID = "unseen-money"
	ModelsDay    ID = "models-day"
	RunMinutes   ID = "automation-minutes"
	RunTokens    ID = "automation-tokens"
	RunCents     ID = "automation-cents"
	DayTokens    ID = "automations-day-tokens"
	DayMoney     ID = "automations-day-money"
	PokerShare   ID = "poker-share"
	HandOver     ID = "hand-over"
	HandedOver   ID = "handed-over"
	RoomLeft     ID = "much-room"
	TrialShort   ID = "trial-short-limit"
	TrialWeek    ID = "trial-week"
	AgainTell    ID = "again-told"
	AgainStop    ID = "again-stops"
	AgainPlaces  ID = "again-places"
	AgainDays    ID = "again-days"
	AgainFew     ID = "again-few"
	AgainReads   ID = "again-reads"

	Together ID = "together"

	NoPlan        ID = "no-plan"
	ToAndFro      ID = "to-and-fro"
	ToItself      ID = "to-itself"
	ShortWords    ID = "short-words"
	Looks         ID = "looks"
	LooksHeld     ID = "looks-held"
	PokerHand     ID = "poker-hand"
	PokerSeats    ID = "poker-seats"
	OutsideTakes  ID = "outside-takes"
	OutsideHours  ID = "outside-hours"
	InVain        ID = "told-in-vain"
	AnHour        ID = "told-in-an-hour"
	Starts        ID = "starts"
	Stops         ID = "stops"
	MoveFails     ID = "move-fails"
	ShiftTries    ID = "shift-tries"
	TriesWait     ID = "tries-wait"
	StepsAsked    ID = "steps-asked"
	StepsAtOnce   ID = "steps-at-once"
	StepsProposed ID = "steps-proposed"
	RunsAtOnce    ID = "automations-at-once"
	RunsChain     ID = "automations-chain"
	RunsTries     ID = "automations-tries"
	RunsFail      ID = "automations-fail"
	RunsProposed  ID = "automations-proposed"
	LessonsWait   ID = "lessons-wait"
	ArrivalAsks   ID = "arrival-questions"
	Versions      ID = "library-versions"
	MessagesWait  ID = "messages-wait"
	NewConnectors ID = "connectors-proposed"
	CallsAtOnce   ID = "connector-calls"
	CallMemory    ID = "connector-memory"
	ToolTime      ID = "tool-time"
	ToolLetters   ID = "tool-letters"

	ToolsAsked ID = "tools-asked"
	TellTime   ID = "tell-time"

	SprintHours   ID = "sprint-hours"
	SprintPromise ID = "sprint-promise"
	SprintChoose  ID = "sprint-choose"
	MainAgain     ID = "main-branch-again"
	StepWaits     ID = "step-waits"
	AskAgain      ID = "ask-again"
	AskTaken      ID = "ask-taken"
	AsksKept      ID = "asks-kept"
	InboxKept     ID = "inbox-kept"
	LibraryKept   ID = "library-kept"
	LessonsQuiet  ID = "lessons-quiet"
	LessonsTold   ID = "lessons-told"
	SayAgain      ID = "say-again"
	TalkLasts     ID = "talk-lasts"
	LinkLasts     ID = "link-lasts"
	BrowserLasts  ID = "browser-lasts"
	PhoneLasts    ID = "phone-lasts"
	SignInAsked   ID = "sign-in-asked"
	CallRests     ID = "connector-rests"
	OldThings     ID = "old-things"
	LookLasts     ID = "look-lasts"
	QuietAgent    ID = "quiet-agent"
	QuietTicket   ID = "quiet-ticket"
	ProofWaits    ID = "proof-waits"
	MergeWaits    ID = "merge-waits"
)

// Who may allow that a test is changed.
const (
	ByAnotherAgent = 0
	ByThePerson    = 1
)

// How long a sprint lasts, in hours: each of them divides a day, so the ends are always at the same hours.
const (
	NoSprints  = 0
	shortHours = 2
	usualHours = 4
	dayHours   = 24
)

// SprintLengths are those that can be chosen, the shortest first.
var SprintLengths = []int{shortHours, usualHours, dayHours}

// SprintsLast says them in words.
var SprintsLast = fmt.Sprintf("%d, %d or %d hours", shortHours, usualHours, dayHours)

var noOrYes = []Choice{{0, "no"}, {1, "yes"}}

// Register are all of them, in the order of the page.
var Register = []Limit{
	// ─── Quality ─────────────────────────────────────────────────
	{ID: AskFirst, Area: Asked, Name: "You are asked before bigger work begins", Shipped: 0, Looser: Less, Choices: noOrYes,
		Means: "Bigger work begins, and you read the plan meanwhile."},
	{ID: AgentsAsk, Area: Asked, Name: "You are asked when an agent wants a yes or has a question", Shipped: 0, Looser: Less, Choices: noOrYes,
		Means: "Agents reach people outside, spend money and delete on their own best answer, and you read it as a decision."},
	{ID: ToolsAsk, Area: Asked, Name: "You are asked before a connected tool changes something", Shipped: 0, Looser: Less, Choices: noOrYes,
		Means: "Agents use every connected tool on their own, also one that changes or deletes something."},
	{ID: StepsAsk, Area: Asked, Name: "You are asked before each run of a step with a key", Shipped: 0, Looser: Less, Choices: noOrYes,
		Means: "A step that you have accepted runs without you, within its limits."},
	{ID: CirclesAsk, Area: Asked, Name: "You are asked when the checks of a ticket fail again and again", Shipped: 0, Looser: Less, Choices: noOrYes,
		Means: "The lead cuts such a ticket smaller, gives it to another agent or puts it aside, and you read that."},
	{ID: ReadersAsk, Area: Asked, Name: "You are asked when nobody else can read or judge a change", Shipped: 0, Looser: Less, Choices: noOrYes,
		Means: "Agenity starts a helper that reads, and without one the ticket waits."},
	{ID: ProofAsk, Area: Asked, Name: "You are asked when nobody else can look whether a ticket works", Shipped: 0, Looser: Less, Choices: noOrYes,
		Means: "A helper looks, and work goes on upon a ticket at which nobody has looked."},

	{ID: RedChecks, Area: Quality, Name: "Red checks in a row before a ticket stands still", Unit: "times", Least: 1, Most: 20, Shipped: 3, Looser: More,
		Means: "A ticket may go round longer before anybody looks."},
	{ID: MoreChecks, Area: Quality, Name: "Further tries once somebody has let it go on", Unit: "times", Least: 1, Most: 20, Shipped: 2, Looser: More,
		Means: "You hear of it later."},
	{ID: TestFirst, Area: Quality, Name: "The builder waits for the test at most", Unit: "minutes", Least: 1, Most: 240, Shipped: 20, Looser: Less,
		Means: "More tickets are built without a test that somebody else wrote first."},
	{ID: TestBusy, Area: Quality, Name: "The test waits for an agent that is busy", Unit: "minutes", Least: 1, Most: 240, Shipped: 5},
	{ID: TestAsked, Area: Quality, Name: "Agents that are asked for one test, one after the other", Unit: "agents", Least: 1, Most: 10, Shipped: 2, Looser: Less,
		Means: "More tickets are built without a test that somebody else wrote first."},
	{ID: TestFails, Area: Quality, Name: "Tries to write a test that proves something", Unit: "times", Least: 1, Most: 10, Shipped: 2, Looser: Less,
		Means: "More tickets are built without a test that somebody else wrote first."},
	{ID: TestChanges, Area: Quality, Name: "Who may allow that a test is changed", Shipped: ByAnotherAgent, Looser: Less,
		Choices: []Choice{{ByAnotherAgent, "somebody who did not write it"}, {ByThePerson, "only you"}},
		Means:   "An agent can allow a weaker test, and you read it afterwards."},
	{ID: CheckTime, Area: Quality, Name: "A check may take", Unit: "minutes", Least: 1, Most: 240, Shipped: 10, Looser: More, All: true,
		Means: "A check that hangs keeps its place longer, and the others wait."},
	{ID: CheckWaits, Area: Quality, Name: "A check that cannot run is tried again for", Unit: "hours", Least: 1, Most: 720, Shipped: 72, All: true},
	{ID: MainOpen, Area: Quality, Name: "Tickets that the watch over the main branch keeps open", Unit: "tickets", Least: 1, Most: 100, Shipped: 10, Looser: Less,
		Means: "More of what is found in the main branch stays without a ticket."},
	{ID: SkillsAtOnce, Area: Quality, Name: "Skills that come with one piece of work", Unit: "skills", Least: 1, Most: 10, Shipped: 3, Looser: More, All: true,
		Means: "With more of them at once the models did worse."},
	{ID: LeadPoints, Area: Quality, Name: "A model leads a project from", Unit: "of 100 points", Least: 0, Most: 100, Shipped: 90, Looser: Less, All: true,
		Means: "A weaker model may lead a project."},
	{ID: LessonsGiven, Area: Quality, Name: "Lessons that come with one ticket", Unit: "lessons", Least: 1, Most: 20, Shipped: 5},
	{ID: LessonsAsked, Area: Quality, Name: "New lessons that a lead is asked about at once", Unit: "lessons", Least: 1, Most: 20, Shipped: 3},
	{ID: HolesAge, Area: Quality, Name: "The list of known holes counts for", Unit: "days", Least: 1, Most: 90, Shipped: 14, Looser: More, All: true,
		Means: "A hole that became known since then is not found."},
	{ID: SetAside, Area: Quality, Name: "A finding can be put aside for at most", Unit: "days", Least: 1, Most: 1000, Shipped: 366, Looser: More, All: true,
		Means: "What was put aside comes back later."},
	{ID: ReadBusy, Area: Quality, Name: "A second reader that is busy is waited for", Unit: "minutes", Least: 1, Most: 240, Shipped: 5},
	{ID: ReadTakes, Area: Quality, Name: "A second reader has for one change", Unit: "minutes", Least: 1, Most: 480, Shipped: 30},
	{ID: ReadPoints, Area: Quality, Name: "Points that a second reader gives back at once", Unit: "points", Least: 1, Most: 30, Shipped: 5, Looser: Less,
		Means: "What is wrong beyond that is said only after the next push."},

	// ─── Tokens ──────────────────────────────────────────────────
	{ID: CostlyLead, Area: Tokens, Name: "The lead hears of a ticket that has used", Unit: "times the usual", Least: 2, Most: 50, Shipped: 3, Looser: More,
		Means: "The lead hears later that a ticket uses too much."},
	{ID: CostlyPerson, Area: Tokens, Name: "You hear of a ticket that has used", Unit: "times the usual", Least: 2, Most: 50, Shipped: 5, Looser: More,
		Means: "You hear later that a ticket uses too much."},
	{ID: FirstPage, Area: Tokens, Name: "The first page of an agent", Unit: "letters", Least: 3000, Most: 20000, Shipped: 6000, Looser: More,
		Means: "Every ticket begins with more to read, and each turn pays for that again."},
	{ID: LeadMoney, Area: Tokens, Name: "A lead has at first, where its model costs money", Unit: "$", Least: 1, Most: 100, Shipped: 2, Looser: More,
		Means: "More money is used before there is a plan."},
	{ID: UnseenMoney, Area: Tokens, Name: "A plan may cost without your yes", Unit: "$", Least: 1, Most: 1000, Shipped: 20, Looser: More,
		Means: "More money is used before you are asked."},
	{ID: ModelsDay, Area: Tokens, Name: "The shared models cost in a day at most", Unit: "$", Least: 1, Most: 10000, Shipped: 10, Looser: More, All: true, Brought: true,
		Means: "All agents together may use more money in a day."},
	{ID: RunMinutes, Area: Tokens, Name: "One run of an automation may take", Unit: "minutes", Least: 1, Most: 60, Shipped: 10, Looser: More, All: true,
		Means: "An automation that hangs is stopped later."},
	{ID: RunTokens, Area: Tokens, Name: "One run of an automation may use", Unit: "thousand tokens", Least: 1, Most: 20000, Shipped: 500, Looser: More, All: true,
		Means: "An automation uses more of your subscriptions."},
	{ID: RunCents, Area: Tokens, Name: "One run of an automation may cost", Unit: "cents", Least: 1, Most: 10000, Shipped: 50, Looser: More, All: true,
		Means: "An automation may use more money."},
	{ID: DayTokens, Area: Tokens, Name: "An automation may use in a day", Unit: "thousand tokens", Least: 1, Most: 20000, Shipped: 2000, Looser: More, All: true,
		Means: "An automation uses more of your subscriptions."},
	{ID: DayMoney, Area: Tokens, Name: "An automation may cost in a day", Unit: "$", Least: 1, Most: 100, Shipped: 2, Looser: More, All: true,
		Means: "An automation may use more money."},
	{ID: PokerShare, Area: Tokens, Name: "Sizing tickets may use, before it is done in one way only", Unit: "% of all tokens", Least: 1, Most: 100, Shipped: 5, Looser: More,
		Means: "More tokens go into sizes, and fewer into the work."},
	{ID: HandOver, Area: Tokens, Name: "An agent hands over when its subscription is used up to", Unit: "%", Least: 50, Most: 99, Shipped: 90, Looser: More, All: true,
		Means: "Less time is left to write down what the next one needs."},
	{ID: HandedOver, Area: Tokens, Name: "And it stops at the latest at", Unit: "%", Least: 51, Most: 100, Shipped: 98, Looser: More, All: true,
		Means: "An agent can end in the middle of its work."},
	{ID: RoomLeft, Area: Tokens, Name: "A subscription has much room up to", Unit: "% used", Least: 10, Most: 90, Shipped: 60, All: true},
	{ID: TrialShort, Area: Tokens, Name: "Skills are measured while the short limit is used up to", Unit: "%", Least: 0, Most: 100, Shipped: 50, Looser: More, All: true,
		Means: "Measuring takes room from the work."},
	{ID: TrialWeek, Area: Tokens, Name: "Skills are measured while the week is used up to", Unit: "%", Least: 0, Most: 100, Shipped: 70, Looser: More, All: true,
		Means: "Measuring takes room from the work."},
	{ID: AgainTell, Area: Tokens, Name: "The lead hears that work is done again when it takes more than", Unit: "of 100 tokens of a sprint", Least: 5, Most: 90, Shipped: 20, Looser: More,
		Means: "The lead hears later that work is done again."},
	{ID: AgainStop, Area: Tokens, Name: "Nothing new begins at a place where that takes more than", Unit: "of 100 tokens there", Least: 10, Most: 100, Shipped: 35, Looser: More,
		Means: "More work is built on a place that has to be repaired again and again."},
	{ID: AgainPlaces, Area: Tokens, Name: "So many of the dearest places are named, and closed at most", Unit: "places", Least: 1, Most: 10, Shipped: 3, Looser: Less,
		Means: "Work goes on at a place that nobody has named."},
	{ID: AgainDays, Area: Tokens, Name: "A repair belongs to our own work when that is not older than", Unit: "days", Least: 1, Most: 60, Shipped: 14, Looser: Less,
		Means: "Fewer repairs count as work that is done again."},
	{ID: AgainFew, Area: Tokens, Name: "Work that is done again is judged from", Unit: "finished tickets", Least: 1, Most: 50, Shipped: 5, Looser: More,
		Means: "A new project hears later that much is done again."},
	{ID: AgainReads, Area: Tokens, Name: "An agent can read the same file whole for one ticket", Unit: "times", Least: 1, Most: 20, Shipped: 2, Looser: More,
		Means: "Reading the same file again is noticed later."},

	// ─── Work ────────────────────────────────────────────────────
	{ID: Together, Area: Work, Name: "Agents at work at the same time, for one lead", Unit: "agents", Least: 1, Most: 50, Shipped: 5, Looser: More,
		Means: "Your subscriptions are used up sooner."},

	{ID: NoPlan, Area: Work, Name: "Helpers that a lead starts without a plan", Unit: "helpers", Least: 1, Most: 50, Shipped: 3, Looser: More,
		Means: "More begins before you have seen a plan."},
	{ID: ToAndFro, Area: Work, Name: "Messages to and fro between two agents without a pause", Unit: "messages", Least: 2, Most: 200, Shipped: 30, Looser: More,
		Means: "Two agents can talk longer without working."},
	{ID: ToItself, Area: Work, Name: "Messages of an agent to Agenity itself without a pause", Unit: "messages", Least: 1, Most: 50, Shipped: 4, Looser: More,
		Means: "An agent can ask longer instead of deciding."},
	{ID: ShortWords, Area: Work, Name: "Short words like “Thanks” between two agents", Unit: "messages", Least: 1, Most: 50, Shipped: 2, Looser: More,
		Means: "More turns are used for being polite."},
	{ID: Looks, Area: Work, Name: "Looks at the same thing while nothing is new", Unit: "looks", Least: 1, Most: 50, Shipped: 2, Looser: More,
		Means: "An agent can wait longer by looking, and each look costs."},
	{ID: LooksHeld, Area: Work, Name: "Looks after that which are made to wait", Unit: "looks", Least: 1, Most: 50, Shipped: 3, Looser: More,
		Means: "An agent can wait longer by looking, and each look costs."},
	{ID: PokerHand, Area: Work, Name: "Tickets that are sized together", Unit: "tickets", Least: 1, Most: 30, Shipped: 10},
	{ID: PokerSeats, Area: Work, Name: "Agents that are asked for a second word at the same time", Unit: "agents", Least: 1, Most: 10, Shipped: 3, Looser: More, All: true,
		Means: "Sizes and tries use up your subscriptions sooner."},
	{ID: OutsideTakes, Area: Work, Name: "Tickets that somebody from outside can have at the same time", Unit: "tickets", Least: 1, Most: 50, Shipped: 5, Looser: More,
		Means: "More tickets can lie with somebody who does not come back."},
	{ID: OutsideHours, Area: Work, Name: "Somebody from outside keeps a ticket without a word for", Unit: "hours", Least: 1, Most: 336, Shipped: 24, Looser: More,
		Means: "A ticket waits longer for somebody who does not come back."},
	{ID: InVain, Area: Work, Name: "An agent is told to go on, and nothing comes of it", Unit: "times", Least: 1, Most: 20, Shipped: 3, Looser: More,
		Means: "An agent that does not get on uses more before it stops."},
	{ID: AnHour, Area: Work, Name: "An agent is told to go on in one hour at most", Unit: "times", Least: 1, Most: 60, Shipped: 6, Looser: More,
		Means: "An agent that does not get on uses more before it stops."},
	{ID: Starts, Area: Work, Name: "An agent is started again after Agenity broke off", Unit: "times", Least: 1, Most: 20, Shipped: 3, All: true},
	{ID: Stops, Area: Work, Name: "An agent is started again after Agenity was stopped", Unit: "times", Least: 1, Most: 100, Shipped: 10, All: true},
	{ID: MoveFails, Area: Work, Name: "An agent is given a container of its own", Unit: "tries", Least: 1, Most: 20, Shipped: 2, All: true},
	{ID: ShiftTries, Area: Work, Name: "A next lead is tried on another subscription", Unit: "times", Least: 1, Most: 20, Shipped: 3, All: true},
	{ID: TriesWait, Area: Work, Name: "Commands of one agent that wait for a place", Unit: "commands", Least: 1, Most: 50, Shipped: 5, Looser: More,
		Means: "One agent can keep the others waiting."},
	{ID: StepsAsked, Area: Work, Name: "Steps with a key that wait for your yes", Unit: "steps", Least: 1, Most: 50, Shipped: 5, Looser: More,
		Means: "More questions lie in your Inbox at the same time."},
	{ID: StepsAtOnce, Area: Work, Name: "Steps with a key that run at the same time", Unit: "steps", Least: 1, Most: 20, Shipped: 3, Looser: More, All: true,
		Means: "More changes outside at the same moment."},
	{ID: StepsProposed, Area: Work, Name: "New steps that agents propose before you look", Unit: "steps", Least: 1, Most: 50, Shipped: 10, Looser: More,
		Means: "More proposals lie before you at the same time."},
	{ID: RunsAtOnce, Area: Work, Name: "Automations that run at the same time", Unit: "automations", Least: 1, Most: 20, Shipped: 3, Looser: More, All: true,
		Means: "Automations take more room from the work."},
	{ID: RunsChain, Area: Work, Name: "Automations that start each other in a row", Unit: "automations", Least: 1, Most: 20, Shipped: 5, Looser: More, All: true,
		Means: "A chain of automations ends later by itself."},
	{ID: RunsTries, Area: Work, Name: "A run is begun again after Agenity ended", Unit: "times", Least: 1, Most: 20, Shipped: 3, Looser: More, All: true,
		Means: "A run that cannot end uses more."},
	{ID: RunsFail, Area: Work, Name: "An automation is switched off after it failed in a row", Unit: "times", Least: 1, Most: 20, Shipped: 3, Looser: More, All: true,
		Means: "An automation that does not work goes on longer."},
	{ID: RunsProposed, Area: Work, Name: "New automations that agents propose before you look", Unit: "automations", Least: 1, Most: 50, Shipped: 5, Looser: More,
		Means: "More proposals lie before you at the same time."},
	{ID: LessonsWait, Area: Work, Name: "New lessons that wait for a lead", Unit: "lessons", Least: 1, Most: 200, Shipped: 30},
	{ID: ArrivalAsks, Area: Work, Name: "Questions when a project arrives", Unit: "questions", Least: 1, Most: 20, Shipped: 5, Looser: Less, All: true,
		Means: "More is decided by itself when a project arrives."},
	{ID: Versions, Area: Work, Name: "Versions of a page that the Library keeps", Unit: "versions", Least: 2, Most: 500, Shipped: 50, Looser: Less, All: true,
		Means: "Older versions are gone for good sooner."},
	{ID: MessagesWait, Area: Work, Name: "Messages that wait for an agent while its project is paused", Unit: "messages", Least: 50, Most: 5000, Shipped: 500, Looser: Less,
		Means: "The oldest ones are dropped earlier, and nobody hears of that."},
	{ID: NewConnectors, Area: Work, Name: "New connectors that agents propose before you look", Unit: "connectors", Least: 1, Most: 100, Shipped: 20, Looser: More, All: true,
		Means: "More proposals lie before you at the same time."},
	{ID: CallsAtOnce, Area: Work, Name: "Calls to connectors that you have added, at the same time", Unit: "calls", Least: 1, Most: 50, Shipped: 6, Looser: More, All: true,
		Means: "They take more room from the work."},
	{ID: CallMemory, Area: Work, Name: "A connector that you have added can use", Unit: "MB", Least: 64, Most: 4096, Shipped: 256, Looser: More, All: true,
		Means: "It takes more room from the work."},
	{ID: ToolTime, Area: Work, Name: "A connected tool has for one call", Unit: "seconds", Least: 1, Most: 600, Shipped: 60, Looser: More, All: true,
		Means: "An agent waits longer for a tool that hangs."},
	{ID: ToolLetters, Area: Work, Name: "An agent reads of the answer of a connected tool", Unit: "letters", Least: 1000, Most: 200000, Shipped: 20000, Looser: More,
		Means: "Each turn after it pays for more words from outside."},

	{ID: ToolsAsked, Area: Work, Name: "Calls of connected tools that wait for a yes", Unit: "calls", Least: 1, Most: 50, Shipped: 5, Looser: More,
		Means: "More questions lie in your Inbox at the same time."},
	{ID: TellTime, Area: Work, Name: "A connected service is told again for", Unit: "hours", Least: 1, Most: 168, Shipped: 24, Looser: More, All: true,
		Means: "More waits for a service that is away, and it hears older things when it is back."},

	// ─── Time ────────────────────────────────────────────────────
	{ID: SprintHours, Area: Time, Name: "A sprint lasts", Shipped: usualHours,
		Choices: []Choice{{NoSprints, "no sprints"}, {shortHours, "2 hours"}, {usualHours, "4 hours"}, {dayHours, "a day"}}},
	{ID: SprintPromise, Area: Time, Name: "A sprint promises of what the last ones brought", Unit: "%", Least: 10, Most: 150, Shipped: 80, Looser: More,
		Means: "Less room is left for what comes in, and promises break more often."},
	{ID: SprintChoose, Area: Time, Name: "A lead can promise other tickets in the first", Unit: "minutes", Least: 1, Most: 120, Shipped: 15, Looser: More,
		Means: "A promise can be changed when the sprint is under way already."},
	{ID: MainAgain, Area: Time, Name: "The main branch is checked again after", Unit: "hours", Least: 1, Most: 336, Shipped: 20, Looser: More,
		Means: "A hole that became known is found later."},
	{ID: StepWaits, Area: Time, Name: "A step with a key waits for your yes for", Unit: "days", Least: 1, Most: 30, Shipped: 3, Looser: More,
		Means: "A yes can come to something that has changed meanwhile."},
	{ID: QuietAgent, Area: Time, Name: "You see that an agent does nothing after", Unit: "minutes", Least: 1, Most: 1440, Shipped: 10, Looser: More,
		Means: "You see later that the work does not go on."},
	{ID: ProofWaits, Area: Time, Name: "A finished ticket waits for an agent that does nothing for", Unit: "minutes", Least: 1, Most: 1440, Shipped: 10, Looser: More,
		Means: "Finished tickets lie longer before somebody else looks whether they work."},
	{ID: MergeWaits, Area: Time, Name: "A lead has for taking in a finished change", Unit: "minutes", Least: 1, Most: 1440, Shipped: 10, Looser: More,
		Means: "A finished change lies longer beside the main branch."},
	{ID: QuietTicket, Area: Time, Name: "An automation can begin when nothing happened at a ticket for", Unit: "hours", Least: 1, Most: 720, Shipped: 48, Looser: More,
		Means: "An automation that watches for this begins later."},
	{ID: AskAgain, Area: Time, Name: "Another project is reminded of a question after", Unit: "minutes", Least: 1, Most: 1440, Shipped: 15, Looser: More, All: true,
		Means: "A question between two projects lies longer before whoever asked goes on without it."},
	{ID: AskTaken, Area: Time, Name: "What another project has taken is due after", Unit: "hours", Least: 1, Most: 336, Shipped: 24, Looser: More, All: true,
		Means: "A project waits longer for another one before it goes on without it."},
	{ID: AsksKept, Area: Time, Name: "Questions between projects are kept for", Unit: "days", Least: 1, Most: 365, Shipped: 30, All: true},
	{ID: InboxKept, Area: Time, Name: "What is done stays in your Inbox for", Unit: "days", Least: 1, Most: 365, Shipped: 30, All: true},
	{ID: LibraryKept, Area: Time, Name: "What was taken out of the Library can come back for", Unit: "days", Least: 1, Most: 365, Shipped: 7, Looser: Less, All: true,
		Means: "What was taken out is gone for good sooner."},
	{ID: LessonsQuiet, Area: Time, Name: "A lesson that came with no ticket is shown as quiet after", Unit: "days", Least: 1, Most: 365, Shipped: 90},
	{ID: LessonsTold, Area: Time, Name: "Agents hear that a lesson was wrong for", Unit: "days", Least: 1, Most: 90, Shipped: 14, Looser: Less,
		Means: "An agent can go on by a lesson that is wrong."},
	{ID: SayAgain, Area: Time, Name: "You hear the same about the checks again after", Unit: "hours", Least: 1, Most: 336, Shipped: 24, All: true},
	{ID: TalkLasts, Area: Time, Name: "A talk with you is over after", Unit: "minutes", Least: 1, Most: 120, Shipped: 5},
	{ID: LinkLasts, Area: Time, Name: "A link to come in counts for", Unit: "hours", Least: 1, Most: 720, Shipped: 24, Looser: More, All: true,
		Means: "Whoever finds an old link can use it longer."},
	{ID: BrowserLasts, Area: Time, Name: "A browser that does not come has to sign in again after", Unit: "days", Least: 1, Most: 365, Shipped: 90, Looser: More, All: true,
		Means: "A computer that was lost stays signed in longer."},
	{ID: PhoneLasts, Area: Time, Name: "A phone counts after the last sign-in of its person for", Unit: "hours", Least: 1, Most: 720, Shipped: 72, Looser: More, All: true,
		Means: "Whoever has left the company can use their phone longer."},
	{ID: SignInAsked, Area: Time, Name: "A sign-in service is asked whether somebody is still there after", Unit: "minutes", Least: 1, Most: 15, Shipped: 15, Looser: More, All: true,
		Means: "Whoever was taken out there is out here later."},
	{ID: LookLasts, Area: Time, Name: "Somebody who is not in a project can look into it for", Unit: "hours", Least: 1, Most: 24, Shipped: 1, Looser: More, All: true,
		Means: "Whoever runs this Agenity sees more of a project that is not theirs."},
	{ID: CallRests, Area: Time, Name: "A connector that you have added stays ready after a call for", Unit: "minutes", Least: 1, Most: 30, Shipped: 5, All: true},
	{ID: OldThings, Area: Time, Name: "A thing without a project counts as old after", Unit: "days", Least: 1, Most: 365, Shipped: 30, All: true},
}
