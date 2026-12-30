package main

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func decodeGzip(r io.Reader) (image.Image, error) {
	z, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	return png.Decode(z)
}
func configGzip(r io.Reader) (image.Config, error) {
	z, err := gzip.NewReader(r)
	if err != nil {
		return image.Config{}, err
	}
	defer z.Close()
	return png.DecodeConfig(z)
}
func main() {
	image.RegisterFormat("gzip-png", "\x1f\x8b", decodeGzip, configGzip)
	pic := image.NewRGBA(image.Rect(0, 0, 13, 9))
	for y := 0; y < 9; y++ {
		for x := 0; x < 13; x++ {
			pic.SetRGBA(x, y, color.RGBA{R: uint8(x * 17), G: uint8(y * 28), B: uint8(x + y), A: 255})
		}
	}
	var p, j, fast, z bytes.Buffer
	must(png.Encode(&p, pic))
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	must(enc.Encode(&fast, pic))
	must(jpeg.Encode(&j, pic, &jpeg.Options{Quality: 90}))
	w, err := gzip.NewWriterLevel(&z, gzip.BestSpeed)
	must(err)
	_, err = w.Write(p.Bytes())
	must(err)
	must(w.Flush())
	must(w.Close())
	for _, data := range [][]byte{p.Bytes(), fast.Bytes(), j.Bytes(), z.Bytes()} {
		cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
		must(err)
		m, name, err := image.Decode(bytes.NewReader(data))
		must(err)
		fmt.Println(kind, name, cfg.Width, cfg.Height, m.Bounds(), m.At(7, 5))
		_, _, err = image.Decode(bytes.NewReader(data[:len(data)/2]))
		fmt.Println(err != nil)
	}
	a, err := jpeg.DecodeConfig(bytes.NewReader(j.Bytes()))
	must(err)
	b, err := jpeg.Decode(bytes.NewReader(j.Bytes()))
	must(err)
	fmt.Println(a.Width, a.Height, b.At(1, 5), jpeg.FormatError("header").Error(), jpeg.UnsupportedError("mode").Error())
	pc, err := png.DecodeConfig(bytes.NewReader(p.Bytes()))
	must(err)
	pm, err := png.Decode(bytes.NewReader(p.Bytes()))
	must(err)
	fmt.Println(pc.Width, pc.Height, pm.At(1, 5), png.FormatError("header").Error(), png.UnsupportedError("mode").Error())
	var stream bytes.Buffer
	writer := gzip.NewWriter(&stream)
	for _, value := range []string{"first", "second"} {
		writer.Reset(&stream)
		_, err = writer.Write([]byte(value))
		must(err)
		must(writer.Close())
	}
	r, err := gzip.NewReader(&stream)
	must(err)
	r.Multistream(false)
	var h [2]byte
	n, err := r.Read(h[:])
	must(err)
	tail, err := io.ReadAll(r)
	must(err)
	fmt.Println(string(h[:n]), string(tail))
	must(r.Reset(&stream))
	rest, err := io.ReadAll(r)
	must(err)
	must(r.Close())
	fmt.Println(string(rest))
}
