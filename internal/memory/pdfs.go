package memory

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/pdf"
	"github.com/agenity-org/agenity/internal/persistence"
)

// Who reads PDF files is chosen, for all projects or for one (docs/adr/0099).

// PDFs gives who reads them now, or an error that says why nobody does. nil is the tool that is part of the image.
type PDFs func() (pdf.Reader, error)

func (by PDFs) now() (pdf.Reader, error) {
	if by == nil {
		return connectors.Here.PDFs("")
	}
	return by()
}

// Nobody is why a file is not read when nobody does that here, or whoever does it did not answer. It is read as soon as somebody does.
const Nobody = "nobody"

var errNobody = errors.New(Nobody)

// ErrNobody says that the name of a document was taken, and that it is worth to bring it again.
var ErrNobody = fmt.Errorf("%w reads this document now", errNobody)

func noPDFs() (pdf.Reader, error) { return pdf.Reader{}, errNobody }

func isPDF(name string) bool { return strings.EqualFold(path.Ext(name), ".pdf") }

// pdfs is who reads the PDF files of a project.
func (k *Keeper) pdfs(project string) PDFs {
	if k.o.PDF == nil {
		return nil
	}
	return func() (pdf.Reader, error) { return k.o.PDF(project) }
}

// given are pages that a tool elsewhere has read already.
type given struct {
	Title string
	Count int
	Pages []pdf.Page
}

func (g *given) read(_ context.Context, _ []byte, each func(pdf.Page)) (string, int, error) {
	for _, p := range g.Pages {
		each(p)
	}
	return g.Title, g.Count, nil
}

// goesTo says who opens the PDF file of a job. A tool of the image does it in the process that takes documents apart. One elsewhere is
// asked from here, for that process reaches nobody, and gets only the pages.
func (j *job) goesTo(ctx context.Context, by PDFs) error {
	tool, err := by.now()
	if err != nil {
		return errNobody
	}
	if tool.Built {
		j.By = tool.ID
		return nil
	}
	var its given
	its.Title, its.Count, err = tool.Tool.Read(ctx, j.Content, func(p pdf.Page) { its.Pages = append(its.Pages, p) })
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, pdf.ErrPassword):
		return errPassword
	case errors.Is(err, pdf.ErrBroken):
		return errBroken
	case err != nil:
		return noAnswer(err)
	}
	j.Given, j.Content = &its, nil
	return nil
}

// once is for one file that is put together again after each of its pages: a tool elsewhere gets it only the first time.
func (by PDFs) once() PDFs {
	var its *oneFile
	return func() (pdf.Reader, error) {
		tool, err := by.now()
		if err != nil || tool.Built {
			return tool, err
		}
		if its == nil || its.of != tool.ID {
			its = &oneFile{Tool: tool.Tool, of: tool.ID}
		}
		tool.Tool = its
		return tool, nil
	}
}

type oneFile struct {
	pdf.Tool
	of string
	is *given
}

func (k *oneFile) Read(ctx context.Context, content []byte, each func(pdf.Page)) (string, int, error) {
	if k.is == nil {
		var is given
		var err error
		if is.Title, is.Count, err = k.Tool.Read(ctx, content, func(p pdf.Page) { is.Pages = append(is.Pages, p) }); err != nil {
			return "", 0, err
		}
		k.is = &is
	}
	return k.is.read(ctx, nil, each)
}

func noAnswer(err error) error {
	fmt.Fprintf(os.Stderr, "memory: a PDF file waits: %v\n", err)
	return errNobody
}

// reads is how the pages of a PDF file come, see pdf.Tool.
type reads func(ctx context.Context, content []byte, each func(pdf.Page)) (title string, pages int, err error)

func (j job) opens() reads {
	if j.Given != nil {
		return j.Given.read
	}
	tool, _ := pdf.Built.Of(j.By) // the same program has found it there
	return tool.Read
}

// canRead says whether somebody reads PDF files of a repository now that nobody has read before.
func (k *Keeper) canRead(ctx context.Context, project string) (bool, error) {
	if _, err := k.pdfs(project).now(); err != nil {
		return false, nil // nobody does, and that is no error
	}
	ids, err := k.everything(ctx, project)
	if err != nil {
		return false, err
	}
	all, err := k.o.Store.Sources(ctx, ids, persistence.MemorySourceQuery{Kinds: []string{Unread + Nobody}})
	for _, s := range all {
		if addressOf(s).Kind == File {
			return true, err
		}
	}
	return false, err
}

// whyUnread is what somebody reads who opens a file that is not read.
func (k *Keeper) whyUnread(project, why string) string {
	switch why {
	case "scan":
		return "The pages of this file are pictures, and none of them is read yet. Agenity reads them behind everything else, so ask again later, or open the file itself."
	case Nobody:
		tool, err := k.pdfs(project).now()
		if err != nil {
			return "Nobody reads PDF files for this project, so only the name of this one is known: " + err.Error() + ". A person can choose who does it, under Connectors."
		}
		return tool.Name + " has not read this file yet. Agenity asks it again every few minutes."
	}
	return "Agenity cannot read this file, so it knows only its name (" + why + ")."
}
