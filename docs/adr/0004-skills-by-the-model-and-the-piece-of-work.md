# 0004: Skills by the model and the piece of work

- Status: accepted, 27 December 2026. Point 1 is replaced by [0016](0016-skills-are-measured-by-model.md): the version of each skill is measured, there is no number any more
- Patterns: configuration as data (registers); policy apart from judgement; graceful degradation

## The problem

A skill is a text that says how a kind of work is done well. Agenity has a library of them, and each role names some. Only the first
one of a role ever reached its agent: the page sent all of them, and the daemon left them out without a word. A lead that starts a
helper could not give any.

Whether a skill helps depends on the model. The newest Claude models do as well or better with only the rules of the work: their maker
took more than 80 % of the instructions out of its own program and advises to do the same with skills. Other models gain a lot. In
SkillsBench, a public comparison, Kimi, GLM, DeepSeek, Qwen and MiniMax solved 18 to 25 more of 100 tasks with fitting skills, and up to
three helped more than many.

## The decision

**1. The register of the models says how many skills help a model** (`skills`, a number, in the entry of the model). No number means
none. It stands there because it is a fact about the model, like its price, and changes with the next one.

**2. The lead chooses which.** `agenity.choices` names the skills of the library with what each is for. The lead names them in its plan
for each kind of helper, the person sees them there, and `agenity.spawn` takes them. The daemon refuses a name that is not in the
library and more than three; whether a skill fits is the judgement of the lead.

**3. The daemon loads what was chosen, all of it.** The names are kept with the agent, the texts are read from the library at each start,
so a corrected skill reaches an agent when it starts again. Claude Code gets each as a file that it opens when it needs it, every other
program in its instructions. A skill that is gone meanwhile is left out and the log of the daemon says so: the agent starts without it.

**4. What an agent has to know about its environment is no skill.** It comes from the tools (MCP servers) and the files of the
repository, for every model.

## What follows

- The numbers come from a public comparison of the models with other skills than ours. Nobody has measured ours yet. Our own
  comparison, with and without skills, replaces them.
- A role that a person chooses by hand still brings its own skills, for every model.

Sources: [The new rules of context engineering](https://claude.dev/blog/the-new-rules-of-context-engineering-for-claude-5-generation-models),
[SkillsBench, the paper](https://arxiv.org/abs/2602.12670), [SkillsBench, the results by model](https://www.vals.ai/benchmarks/skillsbench).
