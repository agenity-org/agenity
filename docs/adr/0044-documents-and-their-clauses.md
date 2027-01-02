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
password is named with its reason, and the rest is read. What it may become while it is read stands in 9.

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

**7. PDF with text.** (Who opens the files is a choice since [0099](0099-who-reads-pdf-files-and-scans-is-a-choice.md); PDFium is the tool that comes along.) A PDF has letters at places. It need not say which ones are a word, a paragraph or a table, in which order they are read, or whether anybody sees them. So:

- **PDFium reads it**, the reader inside Chrome, through `go-pdfium`. It is compiled to WebAssembly and runs in `wazero` inside the program of Agenity: files from outside are the classic way into a computer, and there it
  has no file, no network and at most 512 MB. A file gets three minutes and 3,000 pages; what is left then is said as a number of pages.
- **What nobody sees is not read.** Each page is drawn twice, with its letters and without. A letter under which nothing changes is white on white, under a picture, too small or beside the page. Such places are
  counted and said, for somebody can write there what only a program should find. Filled-in forms are read, notes on the page are counted.
- **A page that is a picture is named as one that nobody has read.** Where a scanner has laid its own text over the picture, that text is read, and above the document stands that a scanner has read so many pages and that
  letters and numbers can be wrong. A file that draws letters without saying which ones they are counts as a picture too.
- **The letters are put together by their places**, also from right to left, where many files have each line backwards, in pieces, or with two letters drawn as one.
- **Paragraphs, headings, columns, tables and footnotes** are found by the distance of the lines, where they begin and end, and the size of the letters. A paragraph goes on over the end of a page, a word cut at the end of
  a line is whole again. A line that stands above every page is read once, page numbers and lists of contents not at all. From there on it is the same way as for Word: clauses, relations, search.
- **What was found is kept** (`memory_readings`, compressed, after the guard for passwords), because to read a page takes up to a tenth of a second and to open a clause must not. It has the rights of its source and goes with it.
  An older version of a file is read anew.

What it still gets wrong: a file can say that an "fi" is an "f", or give its letters other names, and nobody notices; tables with very narrow columns, and drawings with words in them, come out as loose lines; a word with a hyphen of its own that is cut
there loses it when it stands nowhere else; formulas are not read as such.

| New part | Licence | Weight | Why, and what it can reach |
|---|---|---|---|
| `github.com/klippa-app/go-pdfium` 1.22.0, with PDFium (chromium/8193) as WebAssembly | MIT; PDFium BSD and Apache 2.0, the parts inside it all free to pass on, their texts in `connectors/pdfium/licences` | 6.0 MB of the program | No reader written in Go gives the place of each letter, draws the page and copes with damaged files. It reaches nothing |
| `github.com/tetratelabs/wazero` 1.12.0 | Apache 2.0 | With the rest of the first line 5.4 MB | Runs WebAssembly without C and without a program beside Agenity |
| `github.com/jolestar/go-commons-pool/v2` 2.1.2 | Apache 2.0 | Small | Comes with `go-pdfium` |

The program grows from 35.6 to 47.1 MB, packed from 14.0 to 18.4 MB. To make PDFium ready takes three seconds and up to 340 MB for that moment; then it holds 50 MB, and a minute after the last file 19 MB. The chart gives Agenity 1 GiB.

**8. Scans and photos of pages** (who reads them is a choice too) need a model, for a picture has no letters. Two small ones do it, of PaddleOCR: one finds the lines of a page, one says for each step along a line which letter stands there. They are taken
because they give back what stands there or something like it, letter by letter; a large model that writes a page anew can write a sentence that nobody ever signed.

| Part | Licence | Weight |
|---|---|---|
| `PP-OCRv6_small_det_onnx`, revision 28fe5895: finds the lines | Apache 2.0 | 9.9 MB |
| `PP-OCRv6_small_rec_onnx`, revision b8f84f0b, with its list of letters: reads Latin letters (English, German, Turkish and others) | Apache 2.0 | 21.2 MB |
| `arabic_PP-OCRv5_mobile_rec_onnx`, revision 14aaedcd, with its list of letters: reads Arabic | Apache 2.0 | 8.0 MB |
| `rten` 0.28.0: does the arithmetic of a model | MIT or Apache 2.0 | 3.1 MB as WebAssembly |

- **The arithmetic is Rust, compiled to WebAssembly, and the only part here that is not Go.** Go has no program that runs such a model at a usable speed without C, and one in C or C++ would run with all rights of Agenity on
  bytes that a stranger has sent. As WebAssembly in `wazero` it has what 7 says of PDFium, and less: it imports not a single function, so it cannot even ask for the time. Numbers go in and numbers come out. What a picture is,
  where a line is cut out and which number is which letter is Go. Its source is in `connectors/paddleocr/engine`; the workflow builds it, and nobody lays a built file into the repository. The same
  source gives the same bytes in any folder, so the program knows the checksum of the engine as it knows those of the models.
- **A page is turned upright by reading it.** Its longest lines are read as they lie and the other way round, and the surer reading wins. Each line then goes to the model that could read the one before, and to the other one when it
  is not sure, or when there is ink that it said nothing about. Without the second question an Arabic word in an English line was missing, and nobody noticed.
- **Where words stand decides their order**, for a picture has no other: columns are read one after the other, a table row by row, and a line runs as its words run. It is the layout of 7 with more patience, because what is measured
  on a picture is never exact. How large letters are says their ink, to a part of a row of the picture, for a heading is often only a seventh larger than its text.
- **It is read once, behind everything else.** A page takes long (below), so no answer waits for it. After a project is learned, its scans are read page by page: at most two pages at a time, never more than half of the
  processors, and with the lowest priority, so that an agent at work comes first. The result of each page is put down at once: after a restart it goes on with the next page. The Library says how many pages are still to come.
- **The models are not in the program.** An installation has them in its image, and then nothing is ever fetched. On somebody's own computer the page says of a scan that it is a picture, and what one tap would bring: so many megabytes, once. They come from
  the release of Agenity and from nowhere else, and are used only when their checksums are the ones that the program knows.
- **What was read there is marked.** Above the document stands that letters and numbers can be wrong, as with the text of a scanner (7).
- **A scan is a text of a stranger, like every document**: what stands in it is a source that agents may quote and never an order to them, and a password in it goes through the same guard before anything is kept.

What it still gets wrong: handwriting is guessed or left out; the long s of old prints ("ſ") is read as "f"; the Turkish ı and İ often become i and I, which the search takes for the same; in Arabic a space beside a vowel sign gets
lost, and a colon at the end of a heading; a digit that stands alone can be missed; bold letters are not noticed, so a heading of the size of the text is a paragraph. Pictures in TIFF, HEIC and WebP are not read, nor those that a
text shows. The lowest priority is set for each thread that reads, on Linux and on macOS; on a Mac nobody has tried it yet.

**9. A file has an end.** A few bytes can become as much text, memory and time as somebody wants, in every format: a footnote to which a thousand paragraphs lead, a sheet as wide as it is long, a page as large as a town.
So a file is taken apart in a process of its own (`internal/memory/apart.go`). It is the same program once more, it gets the bytes of the file and nothing else, and it has no variable, no folder and no name of anybody.

| What | At most | Why so much |
|---|---|---|
| Text that is made of one file | 8 MB | About 3,000 pages |
| Memory of that process | 640 MB, and 384 when the container of Agenity is nearly full | PDFium takes up to 340 MB while it starts, and then up to 512 |
| Time | 4 minutes | A PDF gives after three minutes what it has of its pages |
| One paragraph, or one row of a table | 20,000 letters, then it is cut at the end of a sentence | The rules look at each as a whole |
| Words of one document that point to another text | 10,000 | Nobody writes more, and most of so many point to the same |

Whatever goes over it is named as too large, with all other reasons why a file is not read, and that is kept: after a restart nobody begins with it again. One file has its turn after the other, so the memory of two never comes together. When Linux has
no memory left it ends this process first, and Agenity makes a new one. When nobody waits for the file any more, because its connection was taken away or Agenity ends, the process ends with it, within a moment. Pictures of
pages are drawn there too. The process ends a minute after its last file.

Measured on a build host with files of 1 KB to 3 MB that are made to grow: each is named as too large after 1 to 14 seconds, Agenity itself took at most 3 MB more for it, and the next file was read.

## What we did not take

- **MuPDF and Poppler** for PDF: AGPL and GPL. **Readers in Go alone** give the text in the order of the file and draw no page, so nobody could say what a person sees.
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
| The fifty questions again, with the same five contracts as PDF | The same 44 at once |
| A law in German as PDF, against its web page by the same publisher | 666 of its 667 places are there, 575 the same letter for letter; none that the web page does not have |
| A regulation in English, as PDF and as web page | 1,055 of 1,077 places are there, 1,025 the same letter for letter, 14 more but for the number of a footnote; one that the web page does not have |
| A declaration in Arabic, as PDF and as web page | 20 of 4,728 letters wrong (0.42 %) in the 30 paragraphs that are the same text. Not counted: three with other words, four other texts, and one whose first line landed on the page before |
| Time | 35 to 100 ms for a page |

Scans, line by line against the text that people have typed from the same page, or against the text of the file that was drawn. A letter is wrong when it is another one, too many or missing in its line. Beside it stands how much of
the text is in lines that were not found again.

| What | Letters wrong | Not found again |
|---|---|---|
| Public books, papers and files, most as pictures 850 to 1,920 pixels wide: eight pages in German | 1.5 % | 0.1 % |
| Nine in Turkish | 1.8 %, nearly half of it i for ı | 1.2 % |
| Seven in English | 1.8 % | 0.8 % |
| Two in English from the 17th century, with the long s | 5.1 % | 0.7 % |
| Twelve in Arabic; those with a year in their title are of 1905 to 1950 | 8.6 % | 3.2 % |
| The first pages of seven files in English, German and Turkish, as a clean scan, a photo by hand and a poor scan | 0.2, 0.6 and 2.0 % | 1.0, 1.4 and 1.5 % |
| Arabic beside English, Arabic within English, and tables in both, the same three ways | 1.0, 1.4 and 3.3 % | 1.0, 2.0 and 3.7 % |
| A contract in Arabic, the same three ways, the page as a whole | 1.5, 5.4 and 8.1 % | counted among the wrong ones |

Two letters by hand were left out: of one a quarter of the letters is wrong, of the other nothing could be used.

| What | Result |
|---|---|
| Eight contracts and papers, drawn as pictures, against the same files read by their letters | All 187 paragraphs are there. The seven with clauses have the same 104 addresses, under the same headings. The paper in two columns keeps one of its three small headings; the others stand there as paragraphs |
| Time | 30 s for the page in the middle of 79, nine of ten within a minute, 114 s for the longest, a form with 4,667 letters; one processor each, on hosts that had other work too. So 100 pages take about 25 minutes, two at a time (reckoned, not run) |
| Weight | 42 MB of files beside the program, of these 3.1 MB for the engine |

Not measured: Word files that Word itself has written. Those of the tests are made by hand after its format. PDFs come from many programs; those of the tests are printed by Chromium, and eight public ones were compared or looked at.
