# 0095: Connectors is one line for each job

- Status: accepted, 2 January 2027. It takes the place of point 7 of [0082](0082-the-whole-way-of-a-ticket.md) (the table of the page Places) and of the order of the page Connectors in
  [0077](0077-every-service-is-a-connector.md); what a connector is stays as it was. A job that is `fixed` in point 2 becomes a choice, one after the other: [0096](0096-what-agenity-brings-along-is-a-connector-too.md), [0101](0101-who-looks-for-what-is-not-safe-is-a-connector.md), [0103](0103-how-a-project-is-built-and-tested-comes-from-connectors.md)
- Patterns: one reason for one page; progressive disclosure (a line, the job beside it, one service beside it); dependency inversion (which jobs there are, and who does those that are built
  in, says the daemon); a view that is put together at the page from several answers, where one that is missing harms only its own line (graceful degradation); addresses that are moved and
  never broken
- Builds on: registers instead of lists in the code ([0002](0002-registers-instead-of-lists-in-the-code.md)), a page for each reason ([0064](0064-a-page-for-each-reason.md)), the one filter at the
  top ([0074](0074-one-filter-at-the-top.md))

## The problem

"Who does this for me, and how do I take another one?" had two pages. Connectors showed services by kind, each as a tile, with an "Add" at each kind, and was three screens long. Places showed
the parts of the work in a table with the choices beside them, and a choice led to Connectors, or to a part below the same line. Code, models and voice stood on both. What is built in, such as the map of
the code, stood on neither, so nobody knew that it is there.

## The decision

**1. Connectors is a list of jobs,** seventeen of them (eighteen since [0099](0099-who-reads-pdf-files-and-scans-is-a-choice.md)), in the order in which one meets them. Each takes one row: its sign, its name, who does it now with the number of accounts, and one control at the
right. All of it stands on one screen. Places is no page any more.

**2. The daemon says which jobs there are** (`jobs` in `GET /api/v1/connectors`): the kinds that a connector can have, what Agenity does itself, and who does that. A job is `fixed` when nothing can take its place
today. Its line says who does it and "built in", and has no control. So the page holds no name of a provider and no promise, and a job that becomes a kind of connector gets its control without a change of the page.

**3. A job that nobody has set up takes no line.** One line at the end names them all, each the way to it.

**4. "Change" opens the job beside the list:** first what there is to choose, with the one in use marked, and one click takes another one; then the connected services with their accounts, each the way to its own
sheet; then the way to connect another one. What is no connector, such as a place that is ticked or a cluster that runs the checks, is set there too. One thing is set at one place.

**5. A project in the filter asks the same page for itself.** Code, release, documents, tools and events can differ by project, and their lines say what this one uses. Tools and events are ticked for it there. The
others say "for all projects". The code of a project stays on its server, so the choice there is for a new one.

**6. What is wrong stands in its line.** A sign-in that has ended, a service that does not answer, a cluster without a line. An answer that cannot be had makes one line say "Not known now" with the reason, and the
others stand.

**7. Old addresses lead on.** `#/places` and each of its lines lead to the job that took their place, and `#/places/about` to the person's own pages, where "About Agenity" stands now.

## What this does not do

- Models and releases are not chosen on this page. Which role thinks with which model stands under Rules, and where a project is released at its pipeline. The sheet leads there.
- A sign-in that the installation has put in front of Agenity is named there and cannot be changed here.

## Where it lies

| What | Where |
|---|---|
| The jobs | `internal/runtimehttp/connector_jobs.go` |
| What each line says | `web/src/lib/jobs.svelte.js` |
| The page and the sheet of a job | `web/src/components/connectors/Connectors.svelte`, `Job.svelte` |
| The addresses of before | `web/src/lib/address.js` (`PARTS`) |
| The proof | `web/tests/places.spec.ts`, `connectors.spec.ts`, `address.spec.ts`; `TestEachKindOfConnectorHasItsJob` and `TestThePagesConnectors` in `internal/runtimehttp` |
