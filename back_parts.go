package main

import (
	"image"
	"math"
)

// The moving versions of the premade backgrounds are put together in the editor from the pieces below.
// They come from the same formulas as the still pictures, so both look the same.

type backPart struct {
	clear bool // has see-through places
	make  func(a spotAt) (rgb, float64)
}

func solid(f func(a spotAt) rgb) backPart {
	return backPart{false, func(a spotAt) (rgb, float64) { return f(a), 1 }}
}

// light is a piece that is added to what lies under it, so black means nothing.
func light(col uint32, k func(a spotAt) float64) backPart {
	return solid(func(a spotAt) rgb { return rgb{}.add(hx(col), k(a)) })
}

var backParts = map[string]backPart{
	"marble-gold": {true, func(a spotAt) (rgb, float64) {
		return hx(0xffd766), math.Pow(goldVein(a, clouds(a.p*2.2, a.q*2.2, 11, 5)), .35) // a wider vein than the still one
	}},
	"carbon-flat":  solid(func(a spotAt) rgb { return carbonAt(a, 0) }),
	"carbon-lit":   solid(func(a spotAt) rgb { return carbonAt(a, 1) }),
	"hex-plain":    solid(func(a spotAt) rgb { return hexAt(a, 0) }),
	"topo-plain":   solid(func(a spotAt) rgb { return topoAt(a, 0) }),
	"nebula-gas":   solid(func(a spotAt) rgb { return nebulaAt(a, 0) }),
	"nebula-stars": light(0xfff7ed, func(a spotAt) float64 { return stars(a.x, a.y, 40, 3) + .7*stars(a.x, a.y, 15, 5) }),
	"planet-sky":   solid(func(a spotAt) rgb { return planetAt(a, false) }),
	"planet-ring": {true, func(a spotAt) (rgb, float64) {
		x, y := (a.p-a.w/a.h*.7)/.34, (a.q-.56)/.34
		tx, ty := x*.94+y*.34, (-x*.34+y*.94)/.22
		if ty <= 0 {
			return hx(0xe6c9a0), 0
		}
		t := math.Hypot(tx, ty)
		return hx(0xe6c9a0), .8 * smooth(1.35, 1.42, t) * smooth(2.15, 2.05, t) * (.35 + .65*noise(t*26, 1, 6))
	}},
	"aurora-sky": solid(auroraSky),
	"aurora-hills": {true, func(a spotAt) (rgb, float64) {
		far, near := hill(a, rgb{}, .2, 1.9, 71, rgb{1, 1, 1}).r, hill(a, rgb{}, .1, 3.1, 77, rgb{1, 1, 1}).r
		return hx(0x08151f).to(hx(0x030a10), near), math.Max(far, near)
	}},
	"sunset-clear": solid(func(a spotAt) rgb { return sunsetAt(a, 0) }),
	"sunset-clouds": {true, func(a spotAt) (rgb, float64) {
		c, k := sunsetCloud(a.q, clouds(a.p*1.5, a.q*7, 21, 5))
		return c, k * smooth(.7, .66, a.q)
	}},
	"ocean-deep":       solid(func(a spotAt) rgb { return ramp(a.v, hx(0x3fc6de), hx(0x1583b5), hx(0x0a4a80), hx(0x04264d)) }),
	"ocean-rays":       light(0xbff6ff, oceanRays),
	"ocean-web":        light(0xc9ffff, oceanWeb),
	"forest-sky":       solid(forestSky),
	"mountains-sky":    solid(func(a spotAt) rgb { return ramp(a.v*1.35, hx(0x3d5a99), hx(0x8fa7d6), hx(0xf3c9b7), hx(0xffe3b5)) }),
	"mountains-clouds": light(0xffffff, func(a spotAt) float64 { return .3 * smooth(.55, .85, clouds(a.p*1.7, a.q*6, 15, 5)) }),
	"desert-sky":       solid(desertSky),
	"snow-sky":         solid(snowSky),
	"city-sky":         solid(citySky),
	"synthwave-plain":  solid(func(a spotAt) rgb { return synthAt(a, 0) }),
	"lava-cool":        solid(func(a spotAt) rgb { return lavaAt(a, .7) }),
	"lava-hot":         solid(func(a spotAt) rgb { return lavaAt(a, 1.35) }),
	"bokeh-plain":      solid(func(a spotAt) rgb { return bokehAt(a, 0) }),
}

func init() {
	for name, l := range map[string]struct {
		n    int
		make func(spotAt, int) (rgb, float64)
	}{"forest": {5, forestLayer}, "mountains": {5, mountainsLayer}, "desert": {4, desertLayer}, "snow": {4, snowLayer}, "city": {3, cityLayer}} {
		for i := 0; i < l.n; i++ {
			backParts[name+"-"+string(rune('0'+i))] = backPart{true, func(a spotAt) (rgb, float64) { return l.make(a, i) }}
		}
	}
}

// piece paints one part of a background, or nothing when there is no such part.
func piece(name string, w, h int) (img *image.NRGBA, clear bool) {
	p, ok := backParts[name]
	if !ok {
		return nil, false
	}
	return paintBack(w, h, p.make), p.clear
}
