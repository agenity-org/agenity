package paddleocr

import (
	"errors"

	"gopkg.in/yaml.v3"

	"github.com/agenity-org/agenity/internal/pinned"
)

const (
	engineFile    = "ocr-engine.wasm"
	findFile      = "ocr-find.onnx"
	latinFile     = "ocr-latin.onnx"
	latinLetters  = "ocr-latin.yml"
	arabicFile    = "ocr-arabic.onnx"
	arabicLetters = "ocr-arabic.yml"

	makers = "https://huggingface.co/PaddlePaddle/" // Apache 2.0
)

// Files are what it takes to read, see ocr.Tool. The engine comes out the same from every build of its source (engine/build.sh).
var Files = []pinned.File{
	{Name: engineFile, Size: 3137691, Sum: "171bedb929db511419b5dc1333a680e449aba3079798c31db039073222c30709"},
	{Name: findFile, Size: 9880512, Sum: "d73e0058b7a8086bbd57f3d10b8bcd4ff95363f67e06e2762b5e814fe9c9410e", From: makers + "PP-OCRv6_small_det_onnx/resolve/28fe5895c24fd108c19eb3e8479f4ab385fbfc62/inference.onnx"},
	{Name: latinFile, Size: 21159378, Sum: "5435fd747c9e0efe15a96d0b378d5bd157e9492ed8fd80edf08f30d02fa24634", From: makers + "PP-OCRv6_small_rec_onnx/resolve/b8f84f0b80c529de40b4fbb3544b84fa7233a513/inference.onnx"},
	{Name: latinLetters, Size: 150579, Sum: "ab078671bb49f06228eadccd34f1bb501e157f7a047095ffb943ba81512c77d1", From: makers + "PP-OCRv6_small_rec_onnx/resolve/b8f84f0b80c529de40b4fbb3544b84fa7233a513/inference.yml"},
	{Name: arabicFile, Size: 7998947, Sum: "799113ebf267fbe742deb99eb36e8d42c9ddc5291ceacf92add41b4d52a59110", From: makers + "arabic_PP-OCRv5_mobile_rec_onnx/resolve/14aaedcd75825982689ecf5cd64ab33ee083215a/inference.onnx"},
	{Name: arabicLetters, Size: 6165, Sum: "21368419e6c016c31db55d316d59e11c128e1913e6e6fe10287084710043d3a6", From: makers + "arabic_PP-OCRv5_mobile_rec_onnx/resolve/14aaedcd75825982689ecf5cd64ab33ee083215a/inference.yml"},
}

// lettersOf are the letters of a model by its numbers: none, those that its maker lists, and a space.
func lettersOf(content []byte) ([]string, error) {
	var says struct {
		PostProcess struct {
			Letters []string `yaml:"character_dict"`
		} `yaml:"PostProcess"`
	}
	if err := yaml.Unmarshal(content, &says); err != nil {
		return nil, err
	}
	if len(says.PostProcess.Letters) == 0 {
		return nil, errors.New("it lists no letters")
	}
	return append(append([]string{""}, says.PostProcess.Letters...), " "), nil
}
