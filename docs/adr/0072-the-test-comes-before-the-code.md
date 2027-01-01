# 0072: The test comes before the code, and somebody else writes it

- Status: accepted, 1 January 2027. It adds to [0049](0049-no-agent-weakens-its-own-judge.md) (a yes for a change of what says whether the work is good), to
  [0070](0070-a-ticket-does-not-go-round-in-circles.md) (one more reason for a red round) and to [0071](0071-a-ticket-begins-a-new-conversation.md) (a next ticket that waits)
- Patterns: separation of duties; a process manager with its state in one file (`Tests` of a project in `rounds.json`); a lease of 20 minutes instead of a lock;
  an idempotent hand-over to the builder, which comes first, and a message to the writer at most once
- Builds on: the rounds (`internal/delivery`), the rows of the agents (`internal/runtime`), the page of a ticket (`internal/mcpserver/page.go`)

## The problem

Whoever builds a ticket and then writes its test writes what the code does, not what the ticket asks for. A test that somebody else has written first, and that
was red, says from the beginning when the work is done.

## The decision

**1. When.** A story or a bug with "Proven when", in a project whose checks have passed once, given to a helper that its lead has started. Other kinds, a lead that
works alone, and a helper that a person has started go on without this step: the last one begins no new conversation for a ticket (0071). Agenity begins it with the giving of the ticket, and no model is asked for it. The answer of `agenity.write_ticket` says it in one sentence.

**2. Who.** A helper of the same lead that is idle and can begin a new conversation. If all work, one of them as soon as it is idle, for at most five minutes. Then the lead.
Nobody new is started for it, and it is never whoever builds the ticket.

**3. What they read.** One page: "Proven when", the text of the ticket, and five steps. They push the test alone on the branch `test-<number>`.

**4. Red is seen, not said.** The round of that branch lays everything that is no test back as the main branch has it, and runs the new tests alone; where that is not possible, the
whole check. A test that cannot be built counts as red. Such a round is neither green nor red for the ticket, and the Git server shows nothing good or bad.

**5. Then the builder begins.** Its page names the test and has the command that brings it. It goes on upon the branch of the test, so there is one pull request. If something
else was pushed there, it takes the files of the test alone.

**6. The test is asked first.** In each round of the builder it runs before the check. A red one ends the round there. If it says something else now or is gone, that
needs the yes of 0049. That it was red because something was missing is no proof that it looks at anything: then the round breaks the program on purpose, as for every new test.

**7. Nothing waits for it longer than 20 minutes.** A test that is green from the beginning goes back once. After the second time, after 20 minutes, when nobody is left to write it, or with the
comment "Only by eye: <why>" of the writer, the ticket goes on without one, and the card and the lead say so in one line. After a start of Agenity the step
goes on where it was.

## What it costs

Measured with the scripted agents of `TestTheTestOfATicketComesBeforeItsCode`: the writer reads 1,450 characters, and the page of the builder is 345 characters longer.
The round of the test, of a small Go project, took less than a second. A red round that ends at the test of the ticket saves the whole check.
