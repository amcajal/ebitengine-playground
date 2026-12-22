package main

import (
	"fmt"
	"image"
	_ "image/png"
	"log"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: OpaquePixelCounter <path-to-png>")
	}

	f, err := os.Open(os.Args[1])
	if err != nil {
		log.Fatalf("could not open file: %v", err)
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		log.Fatalf("could not decode image: %v", err)
	}

	bounds := img.Bounds()
	total := bounds.Dx() * bounds.Dy()
	opaque := 0

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a > 0 {
				opaque++
			}
		}
	}

	fmt.Printf("Total pixels:  %d\n", total)
	fmt.Printf("Opaque pixels: %d\n", opaque)
}
