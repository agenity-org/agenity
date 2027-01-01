# 0031: Each kind of message has its own way to the person

- Status: accepted, 31 December 2026. Where things stand and what the number counts is [0065](0065-the-inbox-holds-what-needs-a-person.md) now:
  "For you" is the Inbox, and the list is in the database. It builds on [0013](0013-a-yes-is-a-word-in-the-conversation.md), [0018](0018-a-conversation-with-one-agent.md), [0019](0019-agenity-itself.md),
  [0022](0022-a-closed-phone-waits-for-a-bell.md) and [0028](0028-a-lead-decides-and-goes-on.md)
- Patterns: a decision function in the daemon, not in the prompt; one source of the number (derived, never counted along); compare-and-set for the one answer
  (two devices); idempotent by meaning (the same question is one); choreography over the events of the page that are there already; at most one bell for each
  thing that calls

## The problem

Agents write much, and all of it came to the person in the same way: a number that went up and a phone that rang. A report that a file is written, a thank you, a
question that held up the work and an answer that the person had waited for looked alike. So the number said nothing, and the one message that needed them was among
thirty that did not. What a person wants to know first is how the project stands, and after that whether somebody needs them.

## The decision

**1. A message to the person has a kind.** The agent names it, in the field `kind` of `agenity.send_to_session` (and of `agenity.alert_human`, which is the same thing):

| Kind | The number | The bell | Where it stands |
|---|---|---|---|
| `question`: only the person can answer it | up | once | "For you" on the first page, and in the chat: with why, answers to choose from, and what goes on meanwhile |
| `answer`: to what the person asked or wanted | no | when they have not read it after two seconds | in the chat, under what they asked |
| `decision`: made for them | no | no | a line of the project, with "Take back" |
| `look`: something to look at or to keep | one of its own, not red | no | "To look at" |
| `finished`: a piece of the work | no | no | what is new on the first page |
| `problem`: the agents solve it | no | no | what is new on the first page. One that only the person can solve is a question |
| `progress` | no | no | never a message to them: the last step of the agent, and the team room |

**2. The number is the count of the open questions, and nothing else.** It is counted each time from one list (`internal/foryou`), so the
page, the phone and the icon cannot differ. What nobody has read yet has a number of its own at its chat, as in a messenger, and that one is not red.

**3. The agent names the kind, and the daemon holds the rule** (`internal/mcpserver/person.go`):

- A question has to say why nobody else can answer it. Without that nothing is sent, and the tool says what to do instead: look it up, or decide it. The second time the
  same words come without a reason they go into the chat as words without a kind, so that a weak model does not turn in a circle.
- A helper does not ask the person. Its question goes to the lead of its project, with the request to look first and to decide what is theirs. The lead asks the
  person in its own name when nobody else can answer. When no lead is there who could hear it, the helper asks. When the person has written to the helper itself, what it asks
  back is an answer in that conversation.
- The same question is there once. Two are the same when all words that carry weight are the same, in whatever order. An answer that the person gave counts for the same
  question for one hour, and the agent gets it without asking them again.

**4. A model forgets fields, and that breaks nothing.** A message without a kind, and the last words of a turn, stand in the chat as before. They raise nothing and ring for
nothing. The tool says so in its answer, so the next one is better. The fields are read in every form that models write (`"#12"`, one text instead of a list).

**5. A question ends when it has its answer, on whichever way.** Under the question on the page or on the phone. In the chat: the page says which question a message
answers, and when an older app does not, it is the only open one of that agent, unless the person asks something themselves. By voice: Agenity itself sees the open questions
beside the projects, and names the one that is answered when it passes the words on. When a message did not answer it after all, the agent asks in the same words, and the
question has waited all the time. Of two devices the first answer counts, and the second one reads it.

**6. It also ends without the person,** and says why: its ticket is closed (looked at each minute, also when somebody closed it at the Git server), the lead has found the
answer (`agenity.close_question`), or the agent is gone.

**7. Agenity itself passes on questions and answers, not the rest.** To somebody who speaks with it, it tells what a lead asks and answers, and the first word about what
they wanted, whatever kind that has. What it says about a question is not a second one and does not ring.

**8. The first page of the app is Home** (`GET /api/v1/home`, `internal/runtimehttp/home.go`, `web/src/components/home/`), for each project and above all of them. In this
order: how it stands, in one sentence; the open questions; what there is to look at; who is at work, on which ticket, with the last thing that they said; what is new since the
person was here last (a pause of half an hour ends a visit). No model writes any of it. Each number is taken from where it is counted: the points from the log of
[0032](0032-one-log-and-the-rules-of-counting.md), the questions from the list of point 2. `?at=` gives a moment that is over: what was proven, asked and in work then, looked
up in the course of [0037](0037-every-moment-of-a-project.md), so that Home and the chart cannot say two things. While nobody has sized a ticket it counts tickets. The component `Home.svelte` gets all of it from outside and asks nobody, so that whoever shows an earlier moment gives it that one, and then nothing can be pressed there.

**9. The page does not wait for the Git server.** It gets what is known at once, and the event `course` when there is something newer. When the server gives nothing, the page
says so, and of when the tickets are.

**10. Who asks an agent at work gets a first answer within ten seconds.** An agent in the middle of a step reads nothing, and that can take a quarter of an hour. The daemon
puts together what it knows: the ticket, the last thing that the agent said, the tickets of the project, what it told the person before, and how long its steps take, measured at
the last twenty. Agenity itself makes one or two sentences of that. An answer with a number or a time in it that does not stand there is not shown, because models like to say
"in ten minutes". Then, and where Agenity has no model or says nothing in time, one sentence of the daemon stands there. It is marked as Agenity's, it is no message of the agent,
and it is not given when the agent was faster. The answer of the agent comes later and points to the same question. Agenity passes nothing on in such a turn: the agent has the
question already.

**11. What an agent shows is copied at once, and the person says where it stays.** With the kind `look` the agent names its files (`files`, at most 12, 10 MB each and 30 MB
together). They come from its place with its rights, the same way as a download, and only from its repository: no path and no link leads out of it, and none into `.git`. An
agent goes on changing its files, and its folder goes with it, so what the person sees is the copy (`<state>/to-look-at/`, gone with the message). It is foreign: the page
shows it in the frame that runs nothing, and the daemon gives it out as a download only. Then there are three answers:

- **Keep for the project:** one commit for each file into `docs/kept/` of the repository, over the API of its Git server, with who made it, from which ticket, what the agent said
  about it and in which message, so that the Library finds it and leads back there ([0036](0036-what-a-project-knows.md), 10). The same file twice is
  one, and another file with a name that is there already gets a number. Nothing is written over. When the main branch takes nothing without a pull request, the person reads that, and
  it still waits.
- **Keep for me:** a folder of its own for each thing in `<state>/kept-for-me/`, with its files under their names and with `about.json`, which says who made it, when and in which
  project. Whoever keeps the things of a person later can take the folder over without this program. The page says that it lies there, lists it and deletes it.
- **No:** it is over, and nothing is kept.

The agent hears nothing of it. That would be one more turn for each of them, and nothing follows from it.

## What we did not take

- **A model that sorts the messages.** It costs for each one, it can be wrong, and then nobody knows why a question did not come. The agent knows what it wants.
- **To refuse a message without a kind.** Open models forget fields each day. The work would stand still for a form.
- **To guess the kind from the words.** "Shall I go on?" at the end of a turn is a habit of models and no question that only the person can answer.
- **A table in the database.** The list has some hundred lines, one process writes it, and the messages themselves are in the database. A file that is written at once, as
  the marks of what was read, is enough, and it needs no migration in two databases. (Changed by 0065: more parts of Agenity write there now, and it keeps what was done.)
- **To collect questions for a minute before the phone rings.** The first one rings at once. What comes within the minute after it goes into the notes of the phone without a sound.
- **To make a pull request for what is kept.** It would wait for a review that only the person can give, and they have just given it. Where the project wants one, the lead makes it.
- **To interrupt the agent for each question.** The step is lost, and the work with it. Who wants that says so, and Agenity interrupts.

## What follows

- What an agent writes only at the end of a turn does not ring any more, also when it was an answer. The briefing tells each agent to name the kind.
- The number is only as honest as the reasons that agents give. How many questions came on a day and how long they waited is measured in the same list, and stands on the first
  page: it has to fall.
