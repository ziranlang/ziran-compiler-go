package main

import (
	"fmt"
	"image"
	"image/color"
)

func main() {
	p, q := image.Pt(-3, 4), image.Pt(2, -3)
	r := image.Rect(-2, -2, 4, 3)
	crop := image.Rect(0, 0, 10, 10)
	fmt.Println(p.Add(q), p.Sub(q), p.Mul(3), p.Div(2), p.Eq(q), p.In(r), p.Mod(r), p.String())
	reversed := image.Rectangle{Min: r.Max, Max: r.Min}
	fmt.Println(r.Add(q), r.Sub(q), r.Bounds(), r.Size(), r.Dx(), r.Dy(), r.String(), r.Empty(), reversed.Empty(), reversed.Canon().Eq(r))
	fmt.Println(r.In(crop), r.Inset(1), r.Union(crop), r.Intersect(crop), r.Overlaps(crop), r.ColorModel().Convert(color.White), r.At(3, 1), r.RGBA64At(4, 1))
	c := color.NRGBA{R: 99, G: 160, B: 42, A: 191}
	d := color.RGBA64{R: 0x1234, G: 0x4321, B: 0x3210, A: 0xabcd}
	u := image.NewUniform(c)
	fmt.Println(u.RGBA())
	fmt.Println(u.ColorModel().Convert(color.Black), u.At(-4, 10), u.RGBA64At(2, 2), u.Bounds(), u.Opaque(), u.Convert(color.White))
	// Each crop intersects the source and retains its original stride.
	{
		m := image.NewAlpha(r)
		m.Set(-1, -1, c)
		m.SetRGBA64(0, 0, d)
		view := m.SubImage(crop)
		m.SetAlpha(1, 1, color.Alpha{A: 17})
		fmt.Println(m.Bounds(), m.PixOffset(1, 1), m.Opaque(), m.ColorModel().Convert(c), m.At(-1, -1), m.RGBA64At(0, 0))
		fmt.Println(m.AlphaAt(1, 1), view.Bounds(), view.At(1, 1), m.At(4, 3))
	}
	{
		m := image.NewAlpha16(r)
		m.Set(-1, -1, c)
		m.SetRGBA64(0, 0, d)
		view := m.SubImage(crop)
		m.SetAlpha16(1, 1, color.Alpha16{A: 1030})
		fmt.Println(m.Bounds(), m.PixOffset(1, 1), m.Opaque(), m.ColorModel().Convert(c), m.At(-1, -1), m.RGBA64At(0, 0))
		fmt.Println(m.Alpha16At(1, 1), view.Bounds(), view.At(1, 1), m.At(4, 3))
	}
	{
		m := image.NewGray(r)
		m.Set(-1, -1, c)
		m.SetRGBA64(0, 0, d)
		view := m.SubImage(crop)
		m.SetGray(1, 1, color.Gray{Y: 31})
		fmt.Println(m.Bounds(), m.PixOffset(1, 1), m.Opaque(), m.ColorModel().Convert(c), m.At(-1, -1), m.RGBA64At(0, 0))
		fmt.Println(m.GrayAt(1, 1), view.Bounds(), view.At(1, 1), m.At(4, 3))
	}
	{
		m := image.NewGray16(r)
		m.Set(-1, -1, c)
		m.SetRGBA64(0, 0, d)
		view := m.SubImage(crop)
		m.SetGray16(1, 1, color.Gray16{Y: 0xcafe})
		fmt.Println(m.Bounds(), m.PixOffset(1, 1), m.Opaque(), m.ColorModel().Convert(c), m.At(-1, -1), m.RGBA64At(0, 0))
		fmt.Println(m.Gray16At(1, 1), view.Bounds(), view.At(1, 1), m.At(4, 3))
	}
	{
		m := image.NewCMYK(r)
		m.Set(-1, -1, c)
		m.SetRGBA64(0, 0, d)
		view := m.SubImage(crop)
		m.SetCMYK(1, 1, color.CMYK{C: 11, M: 23, Y: 41, K: 59})
		fmt.Println(m.Bounds(), m.PixOffset(1, 1), m.Opaque(), m.ColorModel().Convert(c), m.At(-1, -1), m.RGBA64At(0, 0))
		fmt.Println(m.CMYKAt(1, 1), view.Bounds(), view.At(1, 1), m.At(4, 3))
	}
	{
		m := image.NewRGBA(r)
		m.Set(-1, -1, c)
		m.SetRGBA64(0, 0, d)
		view := m.SubImage(crop)
		m.SetRGBA(1, 1, color.RGBA{R: 21, G: 42, B: 63, A: 87})
		fmt.Println(m.Bounds(), m.PixOffset(1, 1), m.Opaque(), m.ColorModel().Convert(c), m.At(-1, -1), m.RGBA64At(0, 0))
		fmt.Println(m.RGBAAt(1, 1), view.Bounds(), view.At(1, 1), m.At(4, 3))
	}
	{
		m := image.NewRGBA64(r)
		m.Set(-1, -1, c)
		m.SetRGBA64(0, 0, d)
		view := m.SubImage(crop)
		m.SetRGBA64(1, 1, color.RGBA64{R: 2000, G: 4000, B: 6000, A: 16000})
		fmt.Println(m.Bounds(), m.PixOffset(1, 1), m.Opaque(), m.ColorModel().Convert(c), m.At(-1, -1), m.RGBA64At(0, 0))
		fmt.Println(m.RGBA64At(1, 1), view.Bounds(), view.At(1, 1), m.At(4, 3))
	}
	{
		m := image.NewNRGBA(r)
		m.Set(-1, -1, c)
		m.SetRGBA64(0, 0, d)
		view := m.SubImage(crop)
		m.SetNRGBA(1, 1, color.NRGBA{R: 246, G: 15, B: 42, A: 16})
		fmt.Println(m.Bounds(), m.PixOffset(1, 1), m.Opaque(), m.ColorModel().Convert(c), m.At(-1, -1), m.RGBA64At(0, 0))
		fmt.Println(m.NRGBAAt(1, 1), view.Bounds(), view.At(1, 1), m.At(4, 3))
	}
	{
		m := image.NewNRGBA64(r)
		m.Set(-1, -1, c)
		m.SetRGBA64(0, 0, d)
		view := m.SubImage(crop)
		m.SetNRGBA64(1, 1, color.NRGBA64{R: 52148, G: 1024, B: 512, A: 2048})
		fmt.Println(m.Bounds(), m.PixOffset(1, 1), m.Opaque(), m.ColorModel().Convert(c), m.At(-1, -1), m.RGBA64At(0, 0))
		fmt.Println(m.NRGBA64At(1, 1), view.Bounds(), view.At(1, 1), m.At(4, 3))
	}
	{
		m := image.NewPaletted(r, color.Palette{color.Transparent, color.Black, color.White, c})
		m.Set(-1, -1, c)
		m.SetRGBA64(0, 0, d)
		view := m.SubImage(crop)
		m.SetColorIndex(1, 1, 2)
		fmt.Println(m.Bounds(), m.PixOffset(1, 1), m.Opaque(), m.ColorModel().Convert(c), m.At(-1, -1), m.RGBA64At(0, 0))
		fmt.Println(m.ColorIndexAt(1, 1), view.Bounds(), view.At(1, 1), m.At(4, 3))
	}
	for _, ratio := range []image.YCbCrSubsampleRatio{image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio411} {
		y := image.NewYCbCr(r, ratio)
		i, j := y.YOffset(1, 1), y.COffset(1, 1)
		y.Y[i], y.Cb[j], y.Cr[j] = 140, 115, 94
		fmt.Println(ratio.String(), i, j, y.Bounds(), y.ColorModel().Convert(c), y.Opaque(), y.At(1, 1), y.RGBA64At(1, 1), y.YCbCrAt(1, 1), y.SubImage(crop).At(1, 1))
		a := image.NewNYCbCrA(r, ratio)
		a.Y[i], a.Cb[j], a.Cr[j], a.A[a.AOffset(1, 1)] = 120, 123, 143, 200
		fmt.Println(a.ColorModel().Convert(c), a.Opaque(), a.At(1, 1), a.RGBA64At(1, 1), a.NYCbCrAAt(1, 1), a.SubImage(crop).At(1, 1))
	}
}
