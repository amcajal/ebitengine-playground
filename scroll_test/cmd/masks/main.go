package main

import (
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"scroll_playground/compose"
)

func main() {
	assetsDir := filepath.Join(moduleRoot(), "assets")
	siciliaPath := filepath.Join(assetsDir, "sicilia.png")
	parmaPath := filepath.Join(assetsDir, "parma.png")
	maskPath := filepath.Join(assetsDir, "gradient-fade-out-mask.png")
	outPath := filepath.Join(filepath.Dir(currentFile()), "out.png")

	sicilia, err := loadPNG(siciliaPath)
	if err != nil {
		log.Fatal(err)
	}
	parma, err := loadPNG(parmaPath)
	if err != nil {
		log.Fatal(err)
	}
	maskImg, err := loadPNG(maskPath)
	if err != nil {
		log.Fatal(err)
	}

	b := sicilia.Bounds()
	if parma.Bounds() != b {
		log.Fatalf("size mismatch: sicilia %v, parma %v", b, parma.Bounds())
	}
	if maskImg.Bounds() != b {
		log.Fatalf("size mismatch: sicilia %v, mask %v", b, maskImg.Bounds())
	}

	out := compose.FadeOverlay(parma, sicilia, maskImg)

	f, err := os.Create(outPath)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	if err := png.Encode(f, out); err != nil {
		log.Fatal(err)
	}

	fmt.Println("wrote", outPath)
}

func loadPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}

func moduleRoot() string {
	return filepath.Clean(filepath.Join(filepath.Dir(currentFile()), "..", ".."))
}

func currentFile() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		log.Fatal("runtime.Caller failed")
	}
	return file
}
