package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"testing"

)

func paginasBaixadas(t *testing.T) []string {
	t.Helper()
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, "Downloads", "downloadedpages")
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Skip("sem C:\\Users\\<user>\\Downloads\\downloadedpages; teste offline pulado")
	}
	re := regexp.MustCompile(`^(\d+)`)
	sort.Slice(ents, func(i, j int) bool {
		ni, _ := strconv.Atoi(re.FindStringSubmatch(ents[i].Name())[1])
		nj, _ := strconv.Atoi(re.FindStringSubmatch(ents[j].Name())[1])
		return ni < nj
	})
	var out []string
	for _, e := range ents {
		out = append(out, filepath.Join(dir, e.Name()))
	}
	return out
}

// TestPipelineOffline usa as 26 paginas reais ja baixadas para conferir que o
// banner so e cortado nas paginas 10, 15 e 25 e que toda pagina sai 1988x3056.
func TestPipelineOffline(t *testing.T) {
	esperadoCorte := map[int]int{10: 1550, 15: 1550, 25: 1551}
	dumpDir := os.Getenv("DUMP_DIR")
	pages := paginasBaixadas(t)
	if len(pages) != 26 {
		t.Fatalf("esperava 26 páginas, achei %d", len(pages))
	}
	for i, p := range pages {
		n := i + 1
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		img, err := decodificar(b)
		if err != nil {
			t.Fatalf("página %d: %v", n, err)
		}
		cortada := removerBanner(img)
		if corte, ok := esperadoCorte[n]; ok {
			if cortada.Bounds().Dy() != corte {
				t.Errorf("página %d: banner cortou para %d, esperava %d", n, cortada.Bounds().Dy(), corte)
			}
		} else if cortada.Bounds().Dy() != img.Bounds().Dy() {
			t.Errorf("página %d: falso positivo do banner (cortou para %d)", n, cortada.Bounds().Dy())
		}
		pngBytes, err := prepararPNG(b)
		if err != nil {
			t.Fatalf("página %d: %v", n, err)
		}
		out, err := png.Decode(bytes.NewReader(pngBytes))
		if err != nil {
			t.Fatalf("página %d: PNG inválido: %v", n, err)
		}
		if out.Bounds().Dx() != larguraPagina || out.Bounds().Dy() != alturaPagina {
			t.Errorf("página %d: saiu %dx%d", n, out.Bounds().Dx(), out.Bounds().Dy())
		}
		if dumpDir != "" && (n == 6 || n == 10 || n == 15 || n == 18 || n == 25 || n == 26) {
			if err := os.WriteFile(filepath.Join(dumpDir, "go_p"+strconv.Itoa(n)+".png"), pngBytes, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}
