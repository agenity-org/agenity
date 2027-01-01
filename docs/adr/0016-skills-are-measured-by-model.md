# 0016: How much of a skill a model needs is measured

- Status: accepted, 30 December 2026. Its numbers (five per cent, 90 days, ten cents) can be changed by a person since [0079](0079-a-person-changes-the-roles.md). It replaces point 1 of [0004](0004-skills-by-the-model-and-the-piece-of-work.md) and point 4 of [0014](0014-roles-are-not-agents.md)
- Patterns: policy apart from mechanism; configuration as data with a clear order of who counts most; measure before you optimise; graceful degradation

## The problem

The register had one number for each model: how many skills help it. It came from a public comparison with other skills than ours, it was the same for every skill and
for every program around the model, and somebody had to write a new one for each new model. Until then a model that nobody knew got nothing.

Models get better, and new ones come every month. A skill that helped last year is a burden today: it costs tokens in every answer and can make the work worse.
What good work has, on the other hand, does not change with the model.

## The decision

**1. A skill has two parts.** *What good work has* is one sentence, the same for all: "Each finding names the file, the line, the input that shows it and the smallest
repair." Every agent whose role names the skill reads it, on every model. *How to get there* is there in two lengths, a light text and the whole one, and a model gets
the whole one, the light one or neither.

**2. Which one is a line in a table**, by skill, model and program. Whoever said it counts in this order: the person, a measurement of this installation, what Agenity
brings. A model without a line gets the whole text.

**3. The lines are measured, by agents.** Agenity has an exercise for each skill that a program can check: twelve small pieces, nine with one planted
fault and three without. They are pieces of code, tests that prove nothing, plans in the wrong order, wishes written down so that nobody can check them, changes that
break a caller, and walks through a page on which something went wrong.
Three agents do the same one, with nothing, with the light text and with the whole one, and in a second round three others. This works for every program and every kind of account, because it goes the way
of ordinary work and needs no access to the model itself.

**4. The shortest text that is about as good as the best one stays.** The points are the share of the faults that were found, less the share of the pieces with a false
alarm. "About as good" is one fault in a small measurement and five per cent in a big one: one more or less is chance.

**5. It happens by itself.** When an agent begins to use a model that has no line, Agenity measures what the agents on it work with, one skill after the other, if that costs less than ten
cents for a skill, or if the subscription is less than half full. After 90 days it measures again, because makers change models under the same name. A person can switch that off, start it by hand, and choose for each skill.

**6. What a person wrote is never cut**, and neither is what is about Agenity itself: no model can know that.

## What our own measurement said

576 answers of five open models to the exercise for reviews (29 December 2026): without any text they found 92 % of the faults, with the light one 91 %, with the whole
one 93 %. The light one gave half as many false alarms (9 % of the pieces, against 17 % and 20 %). So three of the five get the light text, two get none, and none gets the
whole one.

## What we did not take

- **Learning from the real work alone**, how often a piece comes back. Pieces differ more than texts do; it would take hundreds of them before one can tell anything.
- **A judge that is a model.** It would have to be measured itself.
- **Texts that a model writes for another one.** Possible later, on the same table.

## What follows

- A model without a line keeps the whole text of a skill until somebody has worked with that skill on it.
- Good models find nearly all in the exercises, with every text and without. So these say when a model needs help, and not which of two good ones is the better.
- Twelve pieces are few. A measurement can be wrong by one step, and the next one corrects it.
- The agents of a measurement are ordinary ones, in a team of their own (`skill-check`). For some minutes a person sees them in the list.
