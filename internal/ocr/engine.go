package ocr

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// engine runs the models. It is a program in WebAssembly that asks for nothing from outside (internal/ocr/engine), and
// one thread at a time uses it.
type engine struct{ module api.Module }

const mostMemory = 1 << 30 // bytes that one engine may take

// Open makes so many readers ready with the files of a folder. Each takes 250 MB while it reads.
func Open(ctx context.Context, dir string, many int) (all []*Reader, closing func(), err error) {
	content := map[string][]byte{}
	for _, f := range Files {
		b, err := os.ReadFile(filepath.Join(dir, f.Name))
		if err != nil {
			return nil, nil, err
		}
		if !f.Is(b) {
			return nil, nil, fmt.Errorf("%s is damaged", f.Name)
		}
		content[f.Name] = b
	}
	// It is not stopped in the middle of a line: to look for that at each turn makes it three times slower.
	r := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2).WithMemoryLimitPages(mostMemory>>16))
	closing = func() { _ = r.Close(context.WithoutCancel(ctx)) }
	defer func() {
		if err != nil {
			closing()
		}
	}()
	code, err := r.CompileModule(ctx, content[engineFile])
	if err != nil {
		return nil, nil, err
	}
	debug.FreeOSMemory() // nobody needs any more what it took to compile it
	var letters [2][]string
	for which, name := range []string{latin: latinLetters, arabic: arabicLetters} {
		if letters[which], err = lettersOf(content[name]); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	for range many {
		m, err := r.InstantiateModule(ctx, code, wazero.NewModuleConfig().WithName(""))
		if err != nil {
			return nil, nil, err
		}
		e := &engine{m}
		one := &Reader{models: e, with: [2]script{{letters: letters[latin], stretch: 1}, {letters: letters[arabic], stretch: 1.4}}}
		for name, nr := range map[string]*uint64{findFile: &one.find, latinFile: &one.with[latin].nr, arabicFile: &one.with[arabic].nr} {
			if *nr, err = e.load(ctx, content[name]); err != nil {
				return nil, nil, err
			}
		}
		all = append(all, one)
	}
	return all, closing, nil
}

func (e *engine) call(ctx context.Context, name string, with ...uint64) (uint32, error) {
	out, err := e.module.ExportedFunction(name).Call(ctx, with...)
	if err != nil || len(out) == 0 {
		return 0, err
	}
	return uint32(out[0]), nil
}

// failed is what the engine says about its last error.
func (e *engine) failed(ctx context.Context, what string) error {
	at, _ := e.call(ctx, "error")
	n, _ := e.call(ctx, "error_length")
	words, _ := e.module.Memory().Read(at, n)
	return fmt.Errorf("%s: %s", what, words)
}

func (e *engine) put(ctx context.Context, content []byte) error {
	at, err := e.call(ctx, "room", uint64(len(content)+3)/4)
	if err != nil {
		return err
	}
	if !e.module.Memory().Write(at, content) {
		return fmt.Errorf("there is no room for %d bytes", len(content))
	}
	return nil
}

// load gives the number of a model.
func (e *engine) load(ctx context.Context, model []byte) (uint64, error) {
	if err := e.put(ctx, model); err != nil {
		return 0, err
	}
	nr, err := e.call(ctx, "load", uint64(len(model)))
	if err == nil && int32(nr) < 0 {
		err = e.failed(ctx, "a model is not taken")
	}
	return uint64(nr), err
}

// layers is a picture as a model takes it: three layers, one after the other.
type layers struct {
	width, height int
	pix           []float32
}

func (e *engine) run(ctx context.Context, model uint64, in layers) error {
	b := make([]byte, 4*len(in.pix))
	for i, v := range in.pix {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(v))
	}
	if err := e.put(ctx, b); err != nil {
		return err
	}
	n, err := e.call(ctx, "run", model, uint64(in.height), uint64(in.width))
	if err == nil && int32(n) < 0 {
		err = e.failed(ctx, "a model does not answer")
	}
	return err
}

func (e *engine) best(ctx context.Context) ([]float32, error) {
	n, err := e.call(ctx, "best")
	if err != nil {
		return nil, err
	}
	return e.answer(ctx, 2*int(n))
}

func (e *engine) answer(ctx context.Context, n int) ([]float32, error) {
	at, err := e.call(ctx, "answer")
	if err != nil {
		return nil, err
	}
	b, ok := e.module.Memory().Read(at, uint32(4*n))
	if !ok {
		return nil, fmt.Errorf("the answer is shorter than %d numbers", n)
	}
	out := make([]float32, n)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return out, nil
}
