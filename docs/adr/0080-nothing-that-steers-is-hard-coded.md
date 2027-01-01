# 0080: Nothing that steers the work is hard-coded

- Status: accepted, 1 January 2027. It extends [0075](0075-a-person-sets-the-rules.md) and [0079](0079-a-person-changes-the-roles.md) (the rules of a person), and replaces
  one point of 0079 (a model for a role). The places where such a number or text could be set before are gone
- Patterns: layered configuration (the project over all projects over what is shipped, and only what differs is kept); dependency inversion at the seam (the register is a leaf
  that every package reads, and who reads a limit gets the reader given); the policy is decided in one place, the server, and a change that loosens it needs an acknowledged
  consequence; an architecture fitness test (the guard); a level-triggered reconcile between a rule and what follows it; a read model in Git; a tombstone for a skill that was
  taken away; a strangler for the old places, each taken over once
- Builds on: the circle before a ticket ([0070](0070-a-ticket-does-not-go-round-in-circles.md)), the steps with a key ([0059](0059-a-step-with-a-key-runs-on-a-yes.md)), and what
  each role does ([0075](0075-a-person-sets-the-rules.md))

## The problem

Who does what and which roles there are could be read and changed on the page Rules. What steers the work beside that stood in the program: after how many red checks a ticket
stands still, how long a builder waits for a test, how many agents work at once, what every agent reads before it begins. A person could not see most of it. Of the few numbers
that could be set, each had a place of its own: a tab of Places, a sheet of the Board, a sheet of Quality. And nothing stopped the next version from bringing another number
with no place at all.

## The decision

**1. One register for the numbers.** `internal/limits` has each number that steers the work: its name, its unit, the smallest and the largest value, what is shipped, which way
loosens it, and in one sentence what that means for the person. There are 100, in four areas: quality, tokens, work and time. The program asks for a limit at the moment at which it
counts, so a change holds at once, also for a ticket that is on its way.

**2. One register for the texts.** `internal/texts` has each text that an agent reads before it works, as a file, with who reads it, how much room there is, and its marks: `{number}` is
filled in when somebody reads it, `{red-checks}` is the limit as it holds. A text that lacks a mark it cannot do without, or has one that is none, is refused. The texts of the roles
and of the skills belong to them. The two messages that change what may begin, when much work is done again and when nothing new begins at a place (ADR 0081), and what is asked of who writes a
connector, are texts here too.

**3. What differs is a rule.** The areas `limits`, `texts` and `library` lie in the same store as the roles, with who changed it and when. The project wins over all projects, and
that over what is shipped. What is shipped is not copied, so a better value in a new version reaches everyone who has not changed it.

**4. Who loosens one reads first what it means.** The server compares, and refuses with 409 and that sentence until the person says that they know it. So no page and no script
can forget to ask. What tightens a limit holds at once. To go back can loosen too, and asks the same.

**5. Only a person changes them.** Who may set up Agenity does so for all projects, who owns a project does so there. No agent reaches these addresses, and a test asks each of
them as one. Each change stands in the records.

**6. A number without a place is red.** A test reads the code. A number with a name is a limit, or it stands in `technical.tsv` with its value and what it is, or the test fails and
says which one. So does a technical one whose value is another one now, and a limit that nothing reads. The technical ones, about a thousand, steer no work: the size of a
packet, the pause between two tries. They can be read on the page, folded, and nobody changes them there.

**7. One place for each.** Where a number of the register or a text could be set on another page, that page has the value as a link to its row. The old addresses lead there. What was set
is taken over once.

**8. The steps with a key show who may ask.** The tab Keys has each step, what its key is called, which agents may ask for it and whether anybody is asked before it runs. The key
itself is shown nowhere. What decides is record 0059; this is its page.

**9. A person writes skills.** A name, when it helps, a text, and the roles that it comes with. It begins as tried and lives like the others. It is the same in all projects, as
what is measured of it is. One that Agenity brings cannot be removed, only taken from every role.

**10. A role can think with one model.** As shipped the size of the ticket decides. What a person chooses for a role holds for each agent that a lead starts with it from then on, and is where a
new lead begins. A choice at the start of one agent wins over it. Record 0079 left that out because a second place would hide why: so the reason stays with the agent, and the
ticket says "because of the role". Where the model cannot be used, the work runs on what the lead has named, and the lead hears why.

**11. They lie in Git too.** `.agenity/rules/limits.md` and `texts.md` show what differs in a project, next to `who-does-what.md` and `roles.md`. They are copies to read; the page counts.

## The page

Rules has the tabs Limits, Texts and Keys. A limit is a row: its name, its number with less and more, who changed it, and the way back. What is asked stands in the same row. Several
steps with the finger are one change. The filter at the top has the area, and the project that it holds for. An open text has an address, its room is counted while one writes, and
what is not yet saved stays while the page is open. Each limit has an address too, and a link from another page opens the list at its row.

## When a text is heard

What comes with a ticket holds from the next ticket. What an agent reads at its start holds from its next start, and the page says so beside the text. A running agent is not told a
new text in the middle of its work: that would cost it a turn for each change, and it would have both.

## What was not chosen

- **Files in Git as the truth.** Who may push to a repository could loosen what an agent there may do, and agents push.
- **A limit for each number in the program.** A person would look for the ten that matter among a thousand, and could break a protocol.
- **A guard for every number in the code.** One without a name (the 2 of a half) would be red a thousand times, and nobody would read it.
- **The texts that answer a tool, and the reminders in between.** They say what has just happened, and change with the code around them.
- **The rule in the database of the log.** The length of a sprint has to stand in the log too, because an old sprint is read with the length that it had. So the log follows the rule, and
  looks at it again at each round of the clock.

## Consequences

- There is no new table and no new step of the database.
- `POST /api/v1/teams/{name}/flow` and the fields `together` and `ask_first` of `/api/v1/setup` are gone. So are `POST`, `PATCH` and `DELETE /api/v1/skills` and their import:
  `/api/v1/rules/limits`, `/texts` and `/library` are their place. `GET /api/v1/skills` stays.
- Who may change the length of a sprint is who may change a rule. Before, everybody who may order work could.
- The folder `skills-registry` is read once, at the first start, and called `skills-registry.taken` after that.
- Whoever adds a number with a name to the program decides in the same change which of the two it is.
