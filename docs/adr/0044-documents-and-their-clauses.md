# 0044: Documents, an address for each clause, and how documents belong together

- Status: accepted, 31 December 2026. It builds on [0036](0036-what-a-project-knows.md), whose index, rights and search it uses as they are
- Patterns: a reader for each format behind one form (adapter); reading is a function of the bytes alone; what comes from outside is not trusted (limits on size, time and depth,
  hidden text stays out); late binding of names, so that a reference to a text that is not there yet closes by itself

## The problem

Contracts, laws, price lists and minutes lie in the repository as Word, Excel, web pages and PDF. The Library knows of them only that they exist. Who asks "what did we agree about late delivery?" gets
"nothing", though it stands in clause 7.3. And documents live from each other: one amends another, uses its terms, names the same company. People carry these relations in their heads.

## The decision

**1. The original format is read, and no model takes part.** A Word file says itself what is a heading, a number, a footnote, a deleted sentence. So:

| Format | Read | Not read, and said so |
|---|---|---|
| Word (`.docx`) | Headings, paragraphs, tables, footnotes, links. Numbers that Word makes itself ("7.3", "(b)", "ب") are counted as Word does, because people cite them | Hidden text, deleted sentences, comments, headers and footers, pictures |
| Excel (`.xlsx`) | Each sheet that is seen, with its head row, and the values as they were last calculated | Hidden sheets, rows and columns; formulas; charts |
| Web page | As in 0036, 10, now with the numbers of ordered lists | As there |
| PDF with text | See 7 | |

They are read wherever they lie in the repository, but not in the folders of tests and of other people's programs. A file is at most 32 MB, its unpacked parts together 100 MB. One that is larger, broken or behind a
password is named with its reason, and the rest is read.

A sentence that somebody has added in Word and nobody has accepted yet is read, one that is marked as deleted is not. The opened text says how many such changes there are, for the document is then not agreed.

**2. The address of a clause** is that of 0036, and its place is written as in Akoma Ntoso, the standard for laws: `file:docs/lease.docx@a7b7d26b#art_7__para_3__point_b`.

- The names of the parts are `annex`, `part`, `title`, `chp`, `sec`, `art`, `para`, `point`, and `item` below a point. In a contract the first number of "7.3" counts as an article, for that is how both are cited. A part above an article stands in the address only when the number of the article is there twice.
- They are read from the words that begin a paragraph: "Article 7", "§ 7", "Madde 7", "المادة السابعة", "7.3", "(b)". English, German, Turkish and Arabic are known. The number **as it is printed** stays in the text.
- A document gets such places when at least two of its paragraphs begin like a clause. In any other one the paragraphs are counted (`p_12`), as in a web page. A paragraph without a number belongs to
  the clause above it.
- Laws and contracts often set the numbers in a table, the number in one cell and its text in the next. That is read as a list and not as a table. A list of contents is left out: it says again what comes, and the address belongs to the clause and not to its line in the list.
- A cell of a sheet has the name that Excel gives it: `file:docs/prices.xlsx#Prices!A4:D9`. Each passage has the head row, and who opens the sheet reads it once.
- An address is never guessed. When two clauses of one document have the same number and nothing tells them apart, the second one gets `~2`.

One passage of the search is one numbered paragraph with its points, so what is found is a clause and not a page. Its headings go with it.
Two words that stand together in the question and in a passage count more than two that stand somewhere ("days off", "part of the shop"). Clauses are short, and there the order of the words is what tells them apart.

**3. Documents point to each other, by rules.** Three kinds are new; `refers`, `replaces` and `based-on` stay as they are.

| Kind | From words such as | To |
|---|---|---|
| `refers`, now with the clause | "Article 6(1)(b) of Regulation (EU) 2016/679", "clause 7.3", "§ 5 Abs. 2", "المادة (12) من القانون رقم 35 لسنة 2003" | The clause of that document, or of the same one |
| `amends` | "Article 6 is replaced by", "wird wie folgt geändert", "يستبدل بنص المادة" | The same |
| `defines` | "“Supplier” means", "bezeichnet", "يقصد بـ" | A term |
| `names` | "ACME Bakery GmbH", "Contract No. C-2027-04" | A name |

**What was amended says so.** A clause that another document has changed is marked where it is found and where it is opened, and the words of the other document stand before it. The clause itself stays as it was signed:
what holds is the two of them together, and nobody here writes a third text out of them.

**Whose article** is harder than which one. "Of this Agreement" and no word at all mean the same document; a number of a law or of a contract and a title in quotes mean another one. When it stays open, there is no relation:
a wrong one costs more than one that is missing.

**4. A name binds late.** A document says how it is called: its number ("Regulation (EU) 2016/679") and its title. Others point to that name (`name:eu%202016/679`), and not to a file; a word that a document explains is `term:supplier`. So it does
not matter which one comes first, a reference to a document that is not here is a gap that can be shown, and two versions of one text both answer to its name. A company or a contract that is in no file at
all is such a name too, and leads from each document that has it to all others.

**5. "Speaks of the same" is counted, not judged.** For a document the Library shows at most three others with a passage that shares at least four rare words with a passage here, both places, and the words. Rare is a word that at most eight other passages of the project have, or one in two hundred. Whole texts are not compared: the first try did, and the longest record of our own came up beside every other one. When most paragraphs of two
documents are the same letter for letter, it says that instead, with the number. Neither is stored, neither is called a relation, and no percentage stands on the page.

**6. Rights** are those of the source (0036, 4). A name has none of its own: whoever asks for it sees the documents that they may read, and of all others nothing, not even that there are any.

**7. PDF with text** comes after the others, because it needs a program that reads PDF, and that is a choice of its own. What is settled: it runs without rights, apart from the memory of Agenity; the text layer
counts only where it agrees with what is seen; and a page without text is named as one that nobody has read. For Arabic the layer of many PDFs is wrong letter by letter, so such a page is not called surely read.

## What we did not take

- **A converter for all formats** (Docling, Tika, pandoc). Each brings Python, Java or a program beside Agenity, and turns "7.3" that Word made into a bullet. Two readers of a few hundred lines keep the numbers.
- **Clauses cut by length.** That is how a search returns half a sentence with the "not" on the other side.
- **A table for names and terms.** They are targets of relations, as a missing file is.
- **Relations that a model finds.** They come later as "perhaps", never beside these (`checked`).

## Measured

On the build host, over made-up contracts (`clauses_exam_test.go`: three in English, one in German, one in Turkish; four Word files, one web page).

| What | Result |
|---|---|
| Fifty questions by hand, each with one right clause | 44 lead to it at once. For five of the other six the clause is among what "comes near"; those ask in words that the clause does not have ("more expensive", "tomorrow"), which needs meaning |
| Six questions whose answer stands nowhere | At most one gets a guess |
| The 47 questions of 0036 over our own decisions | 39 at the top (34 before the order of the words counted), 44 among five |

Not measured: Word files that Word itself has written. Those of the tests are made by hand after its format.
