# 0088: A maker of models brings all of its own

- Status: accepted, 2 January 2027. It goes on with [0077](0077-every-service-is-a-connector.md) for the connectors of the kind `models`
- Patterns: dependency inversion (a coding program asks the register for a maker that it knows, and names none); a published language (the file of a connector) with an
  anti-corruption layer at the one place where a call goes out (the answer of a maker becomes a status that every program understands); data instead of code for facts
- Builds on: the way of the agents to their models through Agenity ([0003](0003-a-lead-decides-a-person-approves-once.md)), the skills by model
  ([0016](0016-skills-are-measured-by-model.md)), and the plans that take part in the shifts ([0017](0017-every-plan-takes-part-in-the-shifts.md))

## The problem

Since 0077 a maker of models is one file. What was known of a maker beside its address and its prices still stood in the program: which program reads its key, with which of
its models an agent begins, how its models are written, how much they have to be told, what it takes for its cache. So a maker that somebody added was second to those that
came with Agenity, and a new one of ours needed a change at five places.

## The decision

**1. A fact about a maker stands in its file.** These fields are new:

| Field | What it says | Who can say it |
|---|---|---|
| `programs` | the coding programs that read the key of this maker from the variable `env` | the installation |
| `models.starts` | its place among the models with which an agent begins when nobody chose one; 1 is the first | the installation |
| `models.price.written` | what input costs that the maker puts into its cache; without it a quarter more than other input | everybody |
| `knows.names` | how the ID of a model is written for a person | everybody; a person for the models of this source |
| `knows.fits` | how much a model has to be told of a skill, and why | everybody; a person for the models of this source |
| `faults.words`, `faults.means` | a piece of its answer, and what an agent does then: `limit` or `sign-in` | everybody |

A maker with a subscription also says in `visitors.json` beside its file what people call it (`plan`), and the page for visitors lists those.

What only the installation can say is refused in a file that a person adds, because it names a variable of this computer. This is the rule of 0077 and does not change.

**2. An open form is no maker.** `openai-chat`, `anthropic-messages`, `gemini` and `openai-audio` are named for the form and stay. The forms in which a plan says how full
it is are `percents` and `counts` now. Files with the names that they had before are read.

**3. A coding program is a kind of its own.** Its command, its files and its variables stand in `internal/register/shipped/programs.yaml` and `internal/runtime/agentpatterns`.
Where such a variable carries the name of a maker, it is the program's: it means any server with that form. A program that knows no maker says with which arguments it
takes an address and the name of a variable (`model.address`, `model.key`), and gets both from the connector of the model. So the two small coders have no list of makers.

**Who reads which key** is decided at one place, `keysOf` in `internal/register`. A program whose own file names `keys` gets those and no more. Any other one gets the keys
of the makers that name it under `programs`, and a key goes only together with its address: to a program that can be told one, or that knows the maker by itself. The latter
is known of the makers that come with Agenity; of another one the file of the program says it. A file of the installation that replaces a maker with the same account and says nothing of
`programs` or `starts` keeps what was there. Two makers can use one variable: an agent has the key of its chosen maker in it. Where nobody chose one, `CHEPHERD_DEFAULT_MODEL`
counts before a model that Agenity finds. Where no choice is left that fits, the agent does not start and the message names the makers that do.

**4. The words of a maker become a status.** An answer that is no good one is compared with the faults of its connector: the status, the code in it, or the words. `limit`
becomes 429 and `sign-in` 401, before anything reacts to it. From there on everything is as with any other maker: the plan is asked, the person hears that the key
is no good, the program of the agent waits or stops. A connector has at most 50 faults, and the words are looked for in the first 64 KB of an answer. An agent that calls its maker without Agenity in between and speaks ACP is stopped by the same words. What the maker
wrote reaches the agent unchanged, without the key.

**5. How much a model has to be told: the word of a person counts most,** then what was measured in this installation, then what a connector says. The page says
who it was, and whether the connector is one that comes with Agenity.

**6. The test of 0077 holds this too.** The list of files that still name a provider has no line of a maker of models any more; those left are of Git services. Words that have to stay are rows in `internal/connectors/names_test.go`: each
with its files and its reason, and a row that finds nothing is red. `TestAMakerOfOneFile` adds a made-up maker with one file and asks for all of the above.
`scripts/without-providers.sh` takes the folders of two makers away as well. Those that tests need are in `testdata/tests-need.txt`.

## What was not chosen

- **A language for the answer about a plan,** so that a new maker with a form of its own needs no code. The two forms that exist have three shapes, and a mapping that can
  read them is longer than the two functions. A maker with one of these forms needs no code, and for another one its limits are seen in its answers.
- **Words for the makers that come with Agenity.** Their statuses are understood already, and no sentence of them was measured for this record.
- **Variables of a maker for each program.** A program reads one variable for a maker, so a list of programs is enough.

## Consequences

- A new maker of ours is a folder and no change of the program.
- The order in which agents without a chosen model begin is spread over the files of the makers. Two with the same number go by the order of the register.
- Words can be found in an answer that means something else. They only count when the answer is no good one, and the file should name a piece that is long enough.
