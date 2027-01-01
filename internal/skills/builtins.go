package skills

import "time"

// builtinSet are the skills that Agenity brings (docs/adr/0004 and 0014). There are two kinds.
//
// A practice says how a kind of work is done well. What good work has is the same for every
// model and stands in one sentence (Asks). The newest models need no more than that, and do
// worse when they are told more; others gain from a short text or from the whole one. Which
// one gets what is measured (internal/fit, docs/adr/0016).
//
// House knowledge (House) is what no model can know, because it is about Agenity. Whoever
// carries the role that names it gets it, on every model.
func builtinSet() []Skill {
	now := time.Now().UTC()
	order := -1
	mk := func(id, name, icon, desc, text, upstream string, tags ...string) Skill {
		order++
		return Skill{
			ID: id, Name: name, Icon: icon, Description: desc,
			PromptOverride:  text,
			DefaultTools:    []string{},
			AgentTypeCompat: []string{"any"},
			Source:          "chepherd",
			UpstreamSource:  upstream,
			Tags:            tags,
			ReadOnly:        true,
			SortOrder:       order,
			CreatedAt:       now, UpdatedAt: now,
		}
	}
	house := func(s Skill) Skill { s.House = true; return s }
	everybody := func(s Skill) Skill { s.Everybody = true; return s }
	practice := func(s Skill, asks, light string) Skill { s.Asks, s.Light = asks, light; return s }

	return []Skill{
		practice(mk("tdd", "Test first", "TestTube2",
			"The failing test first, then the code that makes it pass.",
			`For every change of behaviour:

1. Write the smallest test that shows what is wanted, and run it. It has to fail, and for the right reason.
2. Write the least code that makes it pass. Run it.
3. Tidy up without changing what it does, and run all tests of the part once more.

A repair of a fault begins with a test that shows the fault. Never change a test to make it pass, unless what it asks for is wrong; then say so.`,
			"addyosmani/agent-skills", "engineering", "quality"),
			`Each change of behaviour has a test that fails without it.`,
			`Write the failing test first, and see it fail for the right reason. Never change a test to make it pass, unless what it asks for is wrong; then say so.`),
		practice(mk("code-review", "Review of a change", "GitPullRequest",
			"Look at a change along five questions, and say whether it can go in.",
			`Read the ticket first, then the whole change, then the code around it. Ask in this order:

1. Does it do what the ticket asks, also with nothing, with too much, and twice at the same time?
2. What else uses what was changed, and does that still work?
3. Do the tests fail without the change? Which case do they not have?
4. Can somebody misuse it: text from outside in a command, a path, a query or a page; a key in a log?
5. Does it get slow with a thousand times as much?

For each finding: file and line, what goes wrong and when, the smallest repair. Leave out what is only taste. End with one line: it can go in, or it cannot because of these findings.`,
			"addyosmani/agent-skills", "quality", "review"),
			`Each finding names the file, the line, the input that shows it and the smallest repair. At the end stands whether the change can go in.`,
			`Run the code in your head with nothing, with one, with many and with a failure in the middle. Name only what gives a wrong result, with the line and the input that shows it.`),
		practice(mk("debugging", "Finding the cause", "Bug",
			"Find the cause of a fault before you change anything.",
			`1. Make it happen again, with as little as possible. Write down the command.
2. Read the first error, not the last one. The later ones mostly follow from it.
3. Say in one sentence what you think is the cause, and find something that would show that you are wrong. Look at that.
4. Change one thing at a time. When it does not help, take it back.
5. Repair the cause, not the place where it shows. Then run the command of step 1, and the tests.

After three wrong ideas stop, write down what you know for certain, and ask.`,
			"agenity", "engineering", "quality"),
			`The cause is shown before anything is changed, and a test shows the fault.`,
			`Make it happen again first. Read the first error, not the last one. Repair the cause, not the place where it shows.`),
		practice(mk("security-review", "Review for safety", "ShieldAlert",
			"Look for what somebody could do who should not.",
			`Go through each place where something comes in from outside: requests, files, addresses, names, answers of other services, text that a model reads.

- Who may do this, and where is that checked? Try it without a sign-in, and as somebody else.
- Does it become part of a command, a query, a path, a page or an address? Try quotes, "..", and an address of the machine itself.
- Which keys are there, who can read them, and do they stand in a log, a message or the repository?
- What does it take from others: packages, images, scripts? Is the version fixed?
- What happens when somebody does it ten thousand times?

For each finding: how one does it, what one gets, how bad it is (serious, middling, small), the smallest repair.`,
			"addyosmani/agent-skills", "quality", "security"),
			`Each finding says how somebody would do it, what they would get, and the smallest repair.`,
			`Follow each thing that comes from outside to where it is used: a command, a query, a path, a page, an address. Ask who may do this, and where that is checked.`),
		practice(mk("planning", "Planning", "ListChecks",
			"Cut a goal into steps that can be checked.",
			`1. Say the goal in one sentence, and how one sees that it is reached.
2. List the steps in the order in which they need each other, at most fifteen. For each one: what is there afterwards, and the command or the look that shows it.
3. Mark the step that is most likely to go wrong, and do it as early as possible.
4. Say what is not part of it.

What fits into one change with one test needs no plan. When a step shows that the plan is wrong, change the plan first.`,
			"affaan-m/ECC", "engineering", "planning"),
			`Each step has something that shows that it is done.`,
			`Put the steps in the order in which they need each other, and do the one that is most likely to go wrong as early as possible.`),
		practice(mk("spec-driven", "Writing down what is wanted", "FileText",
			"Turn a wish into something that can be checked.",
			`1. Write what somebody can do afterwards, in their words.
2. Write how one sees that it works: for each point one line "when ..., then ...". Also what happens when something is wrong or missing.
3. Write what it does not do.
4. Decide what is open as is usual for such a thing, and write down what you decided. Ask only for what nobody but the person can give.

Build only what stands there. When something new comes up, it becomes a point of its own and not a silent part of this one.`,
			"addyosmani/agent-skills", "product", "planning"),
			`What is wanted stands in sentences that somebody can check, also for what is wrong or missing.`,
			`One line for each point: "when ..., then ...". Write down too what it does not do, and what is open.`),
		practice(mk("api-design", "Interfaces", "Plug",
			"Settle an interface before it is built, and keep it afterwards.",
			`Write the interface down before anybody builds: the names, what goes in, what comes out, what each error looks like, with one example each.

- Use what the repository has already: the same words, the same shape of errors.
- What is asked twice does no harm: a name or a number of the caller marks what was done already.
- Lists have an end and a way to the next part.
- Later you only add. What others use you neither take away nor give another meaning; that is a new one beside the old one.

Keep the description in the repository, and a test that compares it with what the program does.`,
			"affaan-m/ECC", "engineering", "api"),
			`The interface is written down before it is built: the names, what goes in, what comes out, each error. Later it is only added to.`,
			`Use the words and the shape of errors that the repository has. What is asked twice does no harm. Lists have an end and a way to the next part.`),
		practice(mk("e2e-testing", "Trying it as a user", "TestTube2",
			"Use the whole thing as a user does, in a real browser and against the real program.",
			`1. Start it as a new user finds it: empty, nothing signed in, nothing left from before.
2. Go the usual way from beginning to end, and look at each page. Take a picture where something is wrong.
3. Then the other ways: nothing typed, far too much typed, back, a reload in the middle, two windows, a phone, no connection.
4. Look at what the page asked of the server and what came back, also when the page looks right.
5. For each fault: what you did, what came, what should have come.

Make a test of each fault and of the usual way. It finds things by what a user reads, and waits for something to appear, never for a time.`,
			"agenity", "quality", "qa"),
			`The usual way and those that go wrong were tried against the real program, as a user tries them.`,
			`Start it as a new user finds it. Go the usual way. Then nothing typed, far too much typed, back, a reload in the middle, a phone, no connection.`),
		house(mk("token-economy", "Token economy", "Coins",
			"Reach the goal with little money and with what the subscriptions still have: which model for which piece, when to change the subscription, what costs too much.",
			"Look with `agenity.economy` before pieces are given out, after each finished piece, and when it says that something is nearly used up. It says for each subscription how full its limits are, when they are fresh again and for how long they last at the speed of now; and for each agent, what it has used: `usd_used` is money, `worth_usd` is what its work on a subscription would cost by use, so that both can be compared.\n\n"+
				`**Which model.** For each kind of work the cheapest one that did well at it. A strong one for what is hard to take back, and for what a cheaper one has failed at. A piece that comes back twice has cost more than the stronger model.

**Which subscription.**
- What is left at a reset is lost. Use first what is fresh again soonest and has room; what has a whole week to go can wait.
- Keep enough of the week for the lead and for the checks, about a fifth.
- First what is paid already, then what is paid by use.
- At a limit nobody has to do anything: from 90 per cent on Agenity lets another agent on a subscription with room go on, the helpers first and the lead last. So do not begin a long piece on a subscription above 80 per cent, and see to it that each agent keeps its ticket and its commits up to date: only that reaches the next one.
- When all of them are nearly full, say to the lead which pieces wait and until when.

**What costs most.**
- Long conversations: every answer reads all of it again. A new piece gets a new helper, and a helper whose piece is done is stopped.
- Many small steps: say in one message what is wanted, with the check. Ask for a result in a file and a few lines about it, not for the whole text.
- Work done twice: one piece, one agent.
- Tools and files that nobody needs in a conversation.

**What you never do.** You leave out no check and make none smaller, and you do not take a second look away from something that cannot be undone. The goal and its quality are fixed; only the way there can be cheaper.

After each part of the work say in two lines what it cost, what a point cost, and the one thing that would have been cheaper.`,
			"agenity", "process", "cost")),
		everybody(house(mk("for-people", "What you make for a person", "Shapes",
			"When you have made something that a person looks at or keeps, such as a page, a picture, a document, a table or a drawing: where it goes, so that it is not lost and has its versions.",
			`Make it a file in your folder, and put it into the Library with `+"`agenity.artifact`"+`. What stays in your terminal or only in a folder, nobody finds again.

- One thing is one call: a page together with its pictures and styles. Give it the title that a person would give it.
- Better files for the same thing are its next version: say what it `+"`replaces`"+`. Do not make a second thing beside the first one.
- Say `+"`asked`"+` when the person has asked for exactly this. Then they see it and say where it stays, and you do not send it to them once more.
- Agenity shows a page without running anything in it. So what it has to say stands there without a script, and its styles and pictures lie in it or beside it and not on another server.
- Not there: the source code of the project, its own documentation, what a test or a build has written, and anything with a password or a key in it.`,
			"agenity", "process"))),
	}
}
