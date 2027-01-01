# 0085: What is costly is read a second time

- Status: accepted, 1 January 2027. It gives the step "Second reader" of [0082](0082-the-whole-way-of-a-ticket.md) its life
- Patterns: segregation of duties (who has written does not read); a lease on the reading (one reader, 30 minutes, then somebody else); a state machine on disk that is
  noted first and told after, so each step can be done again; a circuit breaker, the one of [0070](0070-a-ticket-does-not-go-round-in-circles.md); dependency inversion at the seam
  (`delivery.Readers`: the rounds say what they need, the running agents give it); an anti-corruption layer for the reviews of a Git server (`internal/board/reviews.go`)
- Builds on: the round of each push ([0030](0030-each-push-is-checked-in-a-round.md)), a new conversation for each ticket ([0071](0071-a-ticket-begins-a-new-conversation.md)), and who does what ([0075](0075-a-person-sets-the-rules.md))

## The problem

Checks say that a program does what its tests say. They do not say that a sign-in lets in the wrong one, that an amount is counted twice, or that a migration throws
something away which nobody can bring back. A second pair of eyes finds that. To read everything again is the other mistake: each reading is paid for, and each
waits for somebody. Measured on four changes of about 300 lines in this repository: 28,000 to 37,000 characters go to the reader, which is 12,000 to 16,000 tokens, each time.

## The decision

**1. Two lists say what is read a second time:** labels of a ticket, and paths of the files that a change touches. They come with few entries: the labels security, access,
payments and migration, and folders for sign-in, permissions, secrets, payments and migrations. A person changes them on the page Rules, at the line "Read it a second time", for
all projects or for one. Two empty lists: nobody reads. At a ticket a person says yes or no for that one, and this goes before both lists.

**2. Everything else goes as before.** No call, no message, no wait. Its step is a dash, "not needed for this kind". Which files a change touches is asked only when a list names paths, and only when
its checks are green.

**3. Whoever the rules name reads, and never one who has written at the ticket:** not who pushed the branch, not who had the ticket, not who worked at it by the log. It is somebody of the same
project who has nothing to do, in a conversation of its own. When all of them work, Agenity waits five minutes for one. When there is nobody, the lead is told once to start one with the role
that does it, and that one ends with its answer. When nobody leads, nobody has come after 30 minutes, or the rules name the person, it stands in the Inbox. A person can read it at the ticket at any time.

**4. One tool, `agenity.read_change`.** Without an answer it gives the ticket and the difference of the branch, never the whole code, and at most 40,000 characters in one piece. Files that a program
has written are only named. With an answer it says passed, or what is wrong: at most five points, each with its file and line. Only the one who was asked can answer.

**5. An answer holds for one commit,** the one that the reader was given. After a new push the same reader gets what has changed since and nothing else. When only the main branch was merged into it without a conflict,
the answer stays: `git merge-tree` makes the same merge again and says whether the tree is the same.

**6. What is given back goes to who built it, as one message, and counts for the brake** as a red round does. The third one stops the ticket, and a person says how it goes on.

**7. Nobody merges it before.** The status at the commit waits until it is passed, and is red when it was given back, so the Git server holds it too where a project wants the check. The
tool that merges refuses, and its answer is one sentence that says what is missing and who does it. It stands in no text that an agent is told beforehand.

**8. What a person says about the pull request at the Git server counts as well:** approved, or changes wanted, for exactly that commit, by somebody who may write there and is not its author. It is read
when the pull request has changed, and once more when somebody wants to merge. It is not read in the round of each minute.

## Where it lies

`internal/rules/second_reader.go` has the two lists; they lie in the same file of the project as the other rules. `internal/delivery/second_reader.go` has the state, in `rounds.json` beside the rounds, and
`second_reader_words.go` what each one is told. `internal/runtime/second_reader.go` finds who reads, `cmd/second_reader.go` joins the two. `web/src/components/board/SecondReader.svelte` is the step at the ticket,
`web/src/components/rules/Twice.svelte` the two lists. What came out is `review.passed` or `review.returned` in the log. There is no new table.

## What was not chosen

- **Everything is read.** It makes each ticket slower and dearer, and who reads much reads badly.
- **A model that decides what is costly.** It costs a call for every ticket, and nobody can see or change why it said so.
- **The whole code for the reader.** It has the folder of the project, and opens there what it needs.
- **Several readers with a vote.** They mostly find the same, at the price of each.
- **A lock on the branch while somebody reads.** Who builds can push; then what is new is read.

## What this does not do

- At GitLab an approval does not name the commit, so it does not count here. At Gitea only reviews count that are official by the rule of the branch.
- With a Git server of somebody else a person can press "Merge" there. What holds it is the status at the commit, where the project asks for it. No agent closes the ticket until it is read.
- A label that comes after the checks were green is seen when somebody wants to merge, not before.
- To see whether only the main branch came in needs git 2.38. An older one shows the whole change once more.
