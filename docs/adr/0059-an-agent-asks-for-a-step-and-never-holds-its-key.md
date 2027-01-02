# 0059: An agent asks for a step that needs a key, and never holds the key

- Status: accepted, 31 December 2026. Since [0098](0098-nobody-waits-for-a-yes-by-default.md) accepting a step is the yes to its runs, within its limits. Point 5 holds where a person wants to be asked
- Patterns: a broker between who asks and what holds the secret (the agent never has it); a request with an approval bound to a digest of what was approved; separation of duties (who asks, who says yes, what runs);
  at-most-once with an honest "unknown"; a mutex for each place; two boxes, build without a key and publish without foreign code; an allow-list for values, hosts and tools; compare-and-set for the one answer
- Builds on: [0031](0031-each-kind-of-message-has-its-own-way.md) (the question), [0032](0032-one-log-and-the-rules-of-counting.md) (the log), [0039](0039-each-round-has-a-box-of-its-own.md) (a box, its line and its gate),
  [0046](0046-each-change-is-looked-through.md) (programs fetched by their sum), [0011](0011-a-person-signs-in-at-the-git-server.md) and 0053 (logins at the Git server)

## The problem

Building, testing and merging need no secret. A release, a version on a server, a look into the log of a live system do. Until now no agent could do any of it, and there was no way to ask. So a person did each by hand,
or gave an agent the key, and an agent that a web page has misled then holds it.

## What others do, and what is taken from them

| Read on 31 December 2026 | Taken | Not taken |
|---|---|---|
| [GitHub, environments](https://docs.github.com/en/actions/reference/workflows-and-actions/deployments-and-environments): secrets of an environment reach a job only after a reviewer has said yes; branches may be limited | The key exists nowhere near the work before the yes. "Only from main" | The program there is a file of the commit that is being published, so whoever writes the commit writes what gets the key. Here it is fixed when a person reads it |
| [Rundeck, job options](https://docs.rundeck.com/docs/manual/jobs/job-options.html): values from a list or a pattern; they reach a script as text of a command or as variables | Lists and patterns | Values as text of a command. The page itself warns of command injection |
| [AWS Systems Manager, documents](https://docs.aws.amazon.com/systems-manager/latest/userguide/documents-syntax-data-elements-parameters.html): `allowedValues`, `allowedPattern`, and `ENV_VAR`, which hands a value over as a variable | Exactly that: a value is a variable of the process, and never a part of a text that a shell reads | Patterns that a person has to write. Four kinds of value are enough |
| [Teleport, access requests](https://goteleport.com/docs/identity-governance/access-requests/): access for a while after others said yes; nobody says yes to themselves | An end for each yes; a reason; who asks never says yes | To give the *asker* access for a while. An agent would hold it then |
| [Vault, response wrapping](https://developer.hashicorp.com/vault/docs/concepts/response-wrapping): a secret behind a token that opens once, so a second reader is noticed | The pass of a box opens its line once (0039), and the key goes over that line and is in no order, no file and no environment on the way | Another service that everybody would have to run |
| [GitHub, secure use](https://docs.github.com/en/actions/reference/security/secure-use): "automatic redaction is not guaranteed", and structured secrets defeat it | A key is taken out in its other forms too, and a structured one piece by piece | To promise more than that, see "What this cannot prevent" |

## The decision

**1. A step is a thing with a name, and a person has accepted all of it.** `internal/steps`. It has one sentence, a program (bash; a text kept here, or a file of the repository at a commit, copied when it is accepted), values, settings, keys, tools,
hosts, a place, a time, and which step it undoes. All that decides what happens is put into one sum (SHA-256). The sum is what a yes counts for. An agent can propose a step; a proposal runs nothing, holds no key, and says so.
That a person has read the program is what protects the key, so it is a text in which they see everything: a sign that no page shows, or that turns the order of the others around, is refused with its line. The same holds for each word that is shown before a yes: the sentence, the place, the way back, what a value and a setting are called. Each of them is one line without quotation marks.
A proposal under the name of a step that is there says that it replaces it, and shows what is different: the program line by line, hosts, keys, settings, place, time. Until somebody accepts it the one from before stays as it is.

**2. A value is chosen and never written.** There are four kinds: one of a list; a version (`1.4.2`, `v2.0.0-rc.1`); a whole number between two; the commit, which Agenity fills in itself. A value with anything else in it is refused before anybody is asked. What passes
reaches the program as a variable of its process. What the person fixes themselves (the name of a server) is a setting: the asker sees it and cannot change it.

**3. It runs in a box of its own, or not at all.** The box of 0039: podman on a computer, a Pod in a cluster, a Pod in a cluster that calls home (0045), by the same order. No folder and no socket of the computer, no network but the hosts of this step by name and port. The hosts that every
round reaches are *not* open here. The program, its values and its keys go over the line into the memory of the first process of the box, which nobody of the same user can read, and from there into that one process: as a variable, or as a file in memory. So a key is in no order for a container, in no
Pod, and in no file of a disk. Before the key leaves the vault the box is tried once without it, so that one that cannot begin has seen nothing. *As long as one agent has no container of its own, no step runs,* wherever the others are, and the page says why: whoever runs beside Agenity is the same user, and could read the vault itself. That is looked at when a step is asked for, and once more before the key leaves the vault, and from then on until the run is over nobody starts beside Agenity, not by the word of a person either.
*As long as there is a key of a step, no agent comes to run beside Agenity by the word of an agent or by itself:* not as a helper, by a hand-over to another subscription, by a shift, after a restart, by a move back, or as one of Agenity's own. It waits or is refused, with the reason. A person can do it, and reads right there that this agent could then read the keys, and that no step runs from then on. It is one question in one place (`internal/runtime/no_agent_reads.go`), which every start goes through; it asks whether there is something that no agent may read, and knows nothing of steps. A vault that cannot be read counts as one with a key. The same holds where nobody signs in to Agenity (`AGENITY_AUTH_MODE=none`): an agent could say yes in the name of the person.

**4. What is published is finished before the key comes.** Where a step needs the work of the project, Agenity takes the newest commit of main, and only when its round is green. When something has to be built, a first box does that, with the code of the project and without any key. Its files go into the second box, which has the
key and runs no line of the project: only the program that the person has read, and tools that Agenity has fetched by their sum (Helm, crane; since [0101](0101-who-looks-for-what-is-not-safe-is-a-connector.md) a connector brings each, and it can be another one). Of the first box only the files named in the step come over, and no link: one to `/proc/self/environ` would lead the program to its own key, and it would publish that.
*Green* is what Agenity saw itself: the round of this commit, or of one with the same files, because a pull request that is merged at the Git server is a new commit that nobody has checked (`git merge-tree` says what the files would be). When there is neither, the round begins now, and whoever asked hears so. *Against:* one box for both, as most pipelines have it. Then each library of the project can read the key.

**5. Who says yes.** For each step: never, a person each time (so it begins), or by itself within limits. It is an approval in the Inbox (0065) that Agenity itself asks, so it stays when the agent goes, with: what will happen, the values, what is different from the last time (values, program, the commits between), how one gets back, and how the last one there ended when that was not well. Answers: "Yes, run it once",
"Yes from now on, within ...", "No", "No, because ...". The person who accepted the step is asked, and nobody else can say yes, nor they themselves when they do not order work in that project any more (0062). The yes counts once, for this run, and it carries what stood there: the sum of the step, and what the Inbox has shown. What they write in a chat, and what Agenity itself passes on for them in the words of a model, is never one, also when it names the question.

The Inbox of the page and the Home of the phone app show the same before the yes: the values, the settings, the cluster by its name, each key by the name that it has in the vault, the hosts, the time. What the agent gives as its reason stands apart, under its name. A version or a commit that is older than what is there now is named as that, first of all. There is no yes where all this does not stand: not in a chat, and a note on a closed phone says that somebody asks and has one button, "Open". "Yes from now on" is said on the page only. The steps of a project, and what ran, stand on the Board under Pipeline; what ran for a ticket stands at the ticket too.

- *A yes counts for one run*: this sum, these values, this commit, for an hour until it begins. It is a compare-and-set, so two devices give one answer. When two of them wait for one place and the first one ends badly, the second asks again and says why: its yes was given before that was known.
- *A yes from now on* is bound to the sum and to the choices of the question ("onto test", "3 copies"), never to "everything". The version and the commit are free in it, and the question says so. It counts only while the newest commit of main is green, for so many runs in 24 hours, at these hours. What is over a limit is asked. A change of the step ends it, and so does taking it back, and so does taking out the person who has said it.
- *It pauses itself* when the last run at the place ended badly or nobody knows how, until a person has said yes there again. The last one is the one that began last, whenever it was asked for.
- *A question ends* after three days, when a newer run for the same choices was asked for and began, and when the person whom it asks is gone. Whoever asked hears so and can ask again.
- *A step is somebody's.* It, its open questions and each yes stay with the person who gave them. When another person becomes the first one of this Agenity they move with the human or end, and nobody comes to them by becoming the first. A step of which nobody can say whose it is asks nobody and does not run until a person has accepted it.
- *All of it is asked again right before the key is given*, because the work before that takes minutes, and a place can be busy: whether the step is still the same, whether agents may ask for it, whether whoever said yes still answers for it, and for a yes from now on its hours, its number and how the last run there ended. What does not hold any more gets no key: the run is over, says why, and can be asked for again.
- *Time:* the hours of a day can only be read from the clock of the computer. "24 hours" and "an hour" are not: Agenity counts them on the clock that runs since the computer started and that nobody can set, as long as it has not started anew. After a new start a clock that was put back never makes more runs possible.

**6. One at a time for each place, in the order of the yes.** A place has a name (a server, a registry, a release in a cluster), and two steps with the same place wait for each other, also of two projects. What was asked for twice while it is open is one. Before the key leaves the vault, "it runs" is on the disk. When Agenity finds that after a start, the run is
*unknown*: it says so, does not run it again, and asks a person at that place next time. A step that takes too long ends with its box, and the run says that what it had done until then stands.

**7. What it prints goes to the agent and the page without the keys.** Each is taken out in every form that a program makes by habit: as it is, base64 in all three positions and twice over, hex, decimal numbers, in an address (as a browser writes it too), escaped, in capitals, backwards, base32, as `hexdump`, `od` and `xxd` print it (two bytes swapped, octal, and the column of text beside them), and cut by line ends, blanks, line numbers or the signs that colour a terminal. For that both sides are reduced, once to
letters and digits and once to all signs but blanks and quotes, and every stretch of eight that belongs to a form of the key is covered. A key with a structure (a kubeconfig, a file of settings, JSON, a PEM file, an address, a name with its password) is taken apart first, so that the word "cluster" stays readable. Of an address only the host does: who signs in, the password, the path of
a webhook, and what looks made up in the name of the host are parts of the key. A part with fewer than eight signs is covered where it stands alone. The same goes for what is said beside the output, such as the hosts that the program wanted to reach: the program has chosen those. *Where nobody can say whether something is a secret, it is covered.* So a log can have more ••• than it has keys, and that is meant so.
A key with fewer than eight signs is refused, and so is a file in which a field with a name like "password" or "token" has fewer. The log on the disk is the covered one; there is no other.

**8. Keys.** A key is typed into a field of the page and lies in the vault as a kind of its own, which no agent's environment is made from; no answer has it, and a key that is there for agents cannot be chosen for a step. It is replaced only as what it is: no way of the vault makes one for agents of it. Shorter is better, so there are ways without one:

| From | What it is |
|---|---|
| The vault | Typed once. The template says how to make one that can do only this |
| A mounted file | A folder that the installation names (`AGENITY_STEP_KEYS`), read at each run. So OpenBao or another vault brings it (Secrets Store driver, agent), and a cluster gives the token of a service account that it renews each hour itself (a projected volume): no key at all |
| The Git server | The login that Agenity has for the repository, which only the person whose Agenity it is can give to a step. With 0053 it is made for this one repository and lives an hour |

**9. Everything stands in the log.** The run (who asked, for which ticket and why, values, commit, who said yes, when, what it printed, how it ended) is kept by `internal/steps`; how it ended hears the agent that asked, or whoever has gone on with its work in the same project, and nobody else; the log of 0032 gets `step.asked`, `step.answered`, `step.began`, `step.over` with its number and no words, because no text gets in there. A ticket shows its runs, and a proof can
name one (`run`): then what is shown is what Agenity saw, not what an agent says. A step that undoes another one names it; when the first one ends badly the page offers it, and the agent reads its name.

**10. One tool,** `agenity.step`: without anything it lists the steps of the project with the values to choose from; with `name` and `values` it asks; with `run` it shows one; with `propose` it offers a new one. It takes no other project: the project is the one that the caller works in, looked up by Agenity.

**11. The first ones** are six short programs, two of them the way back of another: a release at GitHub, an image into a registry (crane), a version onto a cluster (Helm), a command on a server (ssh). All but the last lie in the folder of their connector now.

## STRIDE

| | What somebody tries | What stands against it |
|---|---|---|
| S | An agent says yes as the person | The yes is a route of the page and needs their sign-in; no tool has it, and no words that a tool passes on are one. Without a sign-in no step runs |
| S | An agent asks in the name of another project | The project comes from its credential (0014) |
| T | The program is changed after the yes | The sum. The run is over, with that reason, and a standing yes too |
| T | A value holds `; curl ...` | It is refused; and it never is a part of a text for a shell |
| T | The project's code changes what is published, or the tools | It is the green commit of main; the box with the key has none of its programs. What is *in* the work is what everybody saw on main |
| R | "I did not ask for that" | The run says who, when, why |
| I | The key is printed, sent away, or read beside the program | 7; the hosts by name; a box alone, with our first process out of reach |
| I | The question itself carries a key or a lure | An agent writes one sentence there, marked as its words. The rest Agenity writes |
| D | A hundred questions | The same one is there once, and a project has five open at most |
| D | A step that hangs holds the place | Its time ends the box |
| E | The box as a way into the computer | Those walls are of 0039 |

## What this cannot prevent

- **A program that is hostile itself.** Whoever accepts a program gives it the key. It can print the key in a form that nobody knows (encrypted, one sign in each line), or do with it what the key allows at the hosts of the step. What holds then: the person has read it, and it is that text and no other; it reaches no other host;
  the key can do only this one thing; it lives minutes where the other side can do that.
- **A key cut into pieces of a few signs** with others between them, by a program that means to do that, and what is not text. These forms are not covered: packed (gzip) or as UTF-16 and then in base64; the first seven signs alone, or pieces of up to seven signs with other text between them, such as the time in each line; a key of which a program has made a part into `****`; a password under eight signs behind a name when the end of a line cuts it, also in the text beside a dump, when it is printed by `od -c` or one sign in a line, cut short, or directly beside other letters; and the colours of a terminal in their form of eight bits.
- **What was read before.** An agent that ran beside Agenity before there was a key of a step was never kept from the folder of Agenity. Whoever has had one there and is not sure of it makes a new key at the other side.
- **That more is covered than has to be.** A password that is a word is covered wherever that word stands, and so are the name in an address and its path. Readable in a file with a key stay the fields in which nobody keeps one (cluster, context, user, project), the host of an address, and the certificate of a cluster.
- **What an allowed host does.** Who may push to a registry may push something bad there. The commit was on main and green, and somebody said yes.
- **Whoever is root on the computer,** or has the whole state folder of Agenity.

## What we did not take

- **To hand the agent a key that lives for minutes.** Misled for five minutes is enough.
- **The program from the repository, as it is there now.** Then a merge changes what gets the key. The page says when the file is another one by now, and a person reads it again.
- **A model that judges a request.** It can be talked into it, by the same page that has talked to the agent.
- **To run it once more by itself when nobody knows how it ended.** A release twice is worse than one that somebody has to look at.
- **An own language for steps.** Everybody who may say yes to it can read twenty lines of bash.

## What follows

- App stores come by the same way, and need: a Mac or its cloud for the signature of an iPhone app, so the first box is somewhere else than here; for the upload an App Store Connect key (`.p8`, tokens signed with it live 20 minutes at most) or a Google service account with one app; the hosts of each; and a place that stands for "waits for review", which a run cannot see the end of.
- A step does not reach the computer on which Agenity runs, by no name of it: the gate of 0039 refuses that, because other programs listen there without a sign-in. So a cluster or a server on that same computer is not reached. A name for one port of it, which only the first person can allow, would be the way.
- A step reaches what Agenity itself reaches. A server that only a cluster in another building sees is not reached yet: the gate would have to stand there.
- A computer without podman has no steps. That is one more reason to install it, and the page says so.
- Files of the work have 1 GB at most, and what a step prints 2 MB.
