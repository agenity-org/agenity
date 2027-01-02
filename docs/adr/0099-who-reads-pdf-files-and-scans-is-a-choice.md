# 0099: Who reads PDF files and scans is a choice

- Status: accepted, 2 January 2027. It goes the way of [0096](0096-what-agenity-brings-along-is-a-connector-too.md) for two more jobs
- Patterns: ports and adapters (the package that needs the pages owns the interface); dependency inversion at that seam; strategy (who reads is data, for all projects or for one); an anti-corruption layer (what a tool
  elsewhere says is checked before anything believes it); bulkhead (a tool of the image runs in a process with an end for memory and time); graceful degradation (without a tool a file keeps its name and waits);
  at-least-once (what nobody could read comes again, and what was read does not)
- Builds on: documents and their clauses ([0044](0044-documents-and-their-clauses.md), 7 to 9), one line for each job ([0095](0095-one-line-for-each-job.md))

## The problem

Two tools were written into the program. One opens PDF files, one reads the pages that are pictures. The page named the second one without a way to change it, and the first one stood nowhere at all. Whoever has a better reader
for their papers, or may not have them read here, could do nothing. The names of both tools stood in the memory, the command line, the image and the scripts.

## The decision

**1. Two kinds, `pdf` and `scans`, because they are two jobs.** A PDF file says which letters it has and where they stand, and nobody has to guess. A picture has to be read by a model. Most tools do one of them, some do both:
such a tool has one file with two gifts, and is chosen for each. So Connectors has one line more, "PDF files", after "Scanned documents".

**2. What a tool says is letters and where they stand.** `pdf.Tool` reads a file and draws a page of it; `ocr.Tool` reads a picture (`internal/pdf/port.go`, `internal/ocr/port.go`). Everything after that is Agenity's own and is
the same for each tool: the order in which a page is read, paragraphs, headings, columns, tables and clauses, what nobody sees, the guard for passwords, the search. A tool that gives finished text in a format of
its own would be less work to connect, and every contract would lose its clauses.

**3. Who reads is chosen for all projects or for one.** Papers are often the reason why one project may use a service and another one may not. The choice lies where 0096 keeps it. Files of a repository, of a folder that somebody
has connected, and what an agent has made go to the tool of their project. What belongs to no project goes to the tool for all.

**4. A tool of the image stays in its cage.** It runs in the process that takes documents apart (0044, 9), which has no network, no folder and no variable. A tool elsewhere cannot run there, because that process reaches
nobody. So Agenity asks it, checks the answer (sizes, places, how many words, how many bytes), and gives the pages to that process, where the rest is done with the same limits. The file itself does not go in again.

**5. Nobody is no error, and no dead end.** With nobody, a tool that is switched off or gone, or one that does not answer, a PDF file is known by its name, and the kind of the file says so (`unread:nobody`). Whoever opens it reads
one sentence that says why. It is read by itself as soon as somebody does it: after a change at once, else within minutes. One that does not answer is asked once in a round, not once for each file. An answer that says something
about the file ("damaged", "locked", 400, 413, 415, 422) is final until the file changes.

**6. What was read stays.** After a change of the tool only new and changed files go to the new one. To read all of them anew would send every paper of a project to a service for which somebody only wanted the next one, and would
take days for scans. The sheet says it where one chooses.

**7. The files of a tool are the tool's.** What a tool of the image takes beside the program (models, an engine) it names itself, with size, checksum and where it comes from. The Library offers the download of whoever reads the
scans of that project, and no download where nobody does or where it happens elsewhere. `scripts/scan-files` gathers them for the image and the release from all tools that are there.

## The smallest addition to the way of 0096

0096 has a tool that keeps something of its own, and is asked. Here the tool is asked once and the memory keeps the answer, so a change of the choice has to call the memory: a job can name what follows its change
(`connector_jobs.go`), and for these two it is "read again what waits". Nothing else was added.

## What goes on after an update

Nothing is read or fetched again. The stored readings, the pages that were read of a scan and the pages that still wait have the same form; the files for scans keep their folder, their names and their checksums, and so do the two
variables that name the folder. The engine is built from its new folder to the same bytes.

## What this does not do

- No second tool that helps when the first one could not read a page, and no comparison of two.
- No "read everything again with this one". A file that changes is read by the tool of that day.
- Whoever takes a tool out of Agenity for good also takes its stage out of `Containerfile` and its steps out of the workflows. To switch it off needs neither.

## Where it lies

| What | Where |
|---|---|
| The ports, and what Agenity does with the pages | `internal/pdf/`, `internal/ocr/`, `internal/memory/pdfs.go`, `internal/memory/scans.go` |
| The tools of the image | `connectors/pdfium/`, `connectors/paddleocr/` with its `engine/` |
| A tool elsewhere, over an address or through an adapter | `internal/connectors/pages.go`, its calls in [PLUGINS.md](../PLUGINS.md) |
| Who does it for a project | `internal/runtime/doers.go` |
| The proof | `internal/e2e/pages_of_others_test.go` (a made-up tool does both jobs for one project, and nobody for another), `internal/connectors/pages_test.go` (through an adapter), `internal/memory/pdfs_test.go`, `internal/sources/sources_test.go`, `web/tests/places.spec.ts`, `scripts/without-providers.sh` |
