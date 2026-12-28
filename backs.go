package main

import (
	"image"
	"math"
	"sync"
)

// The premade backgrounds. Each one is a formula for the color at a place, so it is sharp at any size.
// The editor and the mini screens use the same pictures.

type rgb struct{ r, g, b float64 }

func hx(v uint32) rgb {
	return rgb{float64(v>>16&255) / 255, float64(v>>8&255) / 255, float64(v&255) / 255}
}
func (a rgb) to(b rgb, t float64) rgb {
	t = clamp(t, 0, 1)
	return rgb{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}
func (a rgb) add(b rgb, k float64) rgb { return rgb{a.r + b.r*k, a.g + b.g*k, a.b + b.b*k} }
func (a rgb) times(k float64) rgb      { return rgb{a.r * k, a.g * k, a.b * k} }

func ramp(t float64, cs ...rgb) rgb {
	t = clamp(t, 0, 1) * float64(len(cs)-1)
	i := min(int(t), len(cs)-2)
	return cs[i].to(cs[i+1], t-float64(i))
}

func smooth(a, b, x float64) float64 {
	t := clamp((x-a)/(b-a), 0, 1)
	return t * t * (3 - 2*t)
}

func hash(x, y int, seed uint32) float64 {
	h := uint32(x)*374761393 + uint32(y)*668265263 + seed*2246822519
	h = (h ^ h>>13) * 1274126177
	h = (h ^ h>>16) * 2654435761
	return float64((h^h>>15)&0xffffff) / 0x1000000
}

func noise(x, y float64, seed uint32) float64 {
	fx, fy := math.Floor(x), math.Floor(y)
	i, j := int(fx), int(fy)
	u, v := x-fx, y-fy
	u, v = u*u*(3-2*u), v*v*(3-2*v)
	a, b := hash(i, j, seed), hash(i+1, j, seed)
	c, d := hash(i, j+1, seed), hash(i+1, j+1, seed)
	return (a+(b-a)*u)*(1-v) + (c+(d-c)*u)*v
}

// clouds is soft noise with detail at several sizes, from 0 to 1.
func clouds(x, y float64, seed uint32, detail int) float64 {
	s, k, t := 0.0, 0.5, 0.0
	for i := 0; i < detail; i++ {
		s += noise(x, y, seed+uint32(i)*17) * k
		t += k
		k *= 0.5
		x, y = x*2.03+7.1, y*2.03+3.7
	}
	return s / t
}

// stars gives the brightness of a starry sky. size is the space between stars.
func stars(x, y, size float64, seed uint32) float64 {
	i, j := int(math.Floor(x/size)), int(math.Floor(y/size))
	b := 0.0
	for dj := -1; dj <= 1; dj++ {
		for di := -1; di <= 1; di++ {
			h := hash(i+di, j+dj, seed)
			if h < 0.55 {
				continue
			}
			sx, sy := (float64(i+di)+hash(i+di, j+dj, seed+1))*size, (float64(j+dj)+hash(i+di, j+dj, seed+2))*size
			r := 0.5 + 1.1*math.Pow((h-0.55)/0.45, 5)
			d := math.Hypot(x-sx, y-sy)
			b = math.Max(b, (0.35+0.65*hash(i+di, j+dj, seed+3))*(smooth(r+0.7, r-0.4, d)+0.25*math.Exp(-d*d/(r*r*7))))
		}
	}
	return b
}

// ridge is the height of a mountain line at x, from 0 to 1.
func ridge(x float64, seed uint32, detail int) float64 {
	s, k, t := 0.0, 1.0, 0.0
	for i := 0; i < detail; i++ {
		s += (1 - math.Abs(2*noise(x, float64(i)*9.3, seed)-1)) * k
		t += k
		k *= 0.48
		x *= 2.1
	}
	return s / t
}

// pines is the height of a line of trees at x.
func pines(x float64, seed uint32) float64 {
	h := 0.0
	for _, k := range [2]float64{1, 1.7} {
		i := math.Floor(x * k)
		for d := -1.0; d <= 1; d++ {
			c := hash(int(i+d), int(k*10), seed)
			u := math.Abs(x*k-i-d-0.3-0.4*c) * 2.2
			if u < 1 {
				z := (1 - u) * (0.55 + 0.45*c)
				h = math.Max(h, z-0.05*math.Abs(math.Mod(z*9, 1)-0.5)) // steps like branches
			}
		}
	}
	return h
}

func vignette(u, v, k float64) float64 { return 1 - k*((u-.5)*(u-.5)+(v-.5)*(v-.5))*2 }

func lines(x, gap, width float64) float64 {
	d := math.Abs(x - math.Round(x/gap)*gap)
	return smooth(width+0.5, width-0.5, d)
}

// at is one place in the picture: x, y in pixels, u, v from 0 to 1, p, q in picture heights.
type spotAt struct{ x, y, u, v, p, q, w, h float64 }

type back struct {
	light bool
	make  func(a spotAt) rgb
}

var premade = map[string]back{
	"dots": {true, func(a spotAt) rgb {
		c := ramp((a.u+a.v)/2, hx(0xffffff), hx(0xf1f4fb))
		d := math.Hypot(a.x-math.Round(a.x/24)*24, a.y-math.Round(a.y/24)*24)
		return c.to(hx(0xb4bfd4), smooth(1.9, 0.9, d))
	}},
	"paper": {true, func(a spotAt) rgb {
		c := hx(0xf7f0e0).times(0.965 + 0.05*clouds(a.x/90, a.y/90, 3, 4))
		c = c.times(0.985 + 0.03*noise(a.x/1.3, a.y/2.6, 5))
		if y := a.y - 40; y > 0 {
			c = c.to(hx(0x9db9d8), 0.5*lines(y, 28, 0.6))
		}
		return c.to(hx(0xe08a8a), 0.6*smooth(1.3, 0.3, math.Abs(a.x-56)))
	}},
	"marble": {true, func(a spotAt) rgb {
		w := clouds(a.p*2.2, a.q*2.2, 11, 5)
		v := math.Abs(math.Sin((a.p*2.4 + a.q*1.4 + w*4.2) * math.Pi))
		c := hx(0xfbfaf8).to(hx(0xd9dbe2), 0.7*clouds(a.p*3+w, a.q*3, 23, 5))
		c = c.to(hx(0x7d8494), 0.75*math.Pow(1-v, 9))
		return c.to(hx(0xc9a45c), 0.8*goldVein(a, w))
	}},
	"grid": {false, func(a spotAt) rgb {
		c := ramp(a.v, hx(0x1f57a3), hx(0x123768)).times(vignette(a.u, a.v, .35))
		c = c.times(0.97 + 0.06*clouds(a.x/140, a.y/140, 2, 3))
		m := math.Max(lines(a.x, 24, .5), lines(a.y, 24, .5)) * .13
		m = math.Max(m, math.Max(lines(a.x, 120, .8), lines(a.y, 120, .8))*.3)
		return c.to(hx(0xffffff), m)
	}},
	"carbon": {false, func(a spotAt) rgb {
		return carbonAt(a, math.Exp(-math.Pow((a.u+a.v*.6-.55)*3.2, 2)))
	}},
	"hex": {false, func(a spotAt) rgb {
		return hexAt(a, 1)
	}},
	"topo": {false, func(a spotAt) rgb {
		return topoAt(a, 1)
	}},
	"night": {false, func(a spotAt) rgb {
		c := ramp(a.v, hx(0x060a1f), hx(0x131b47), hx(0x33305f), hx(0x5d4a7c))
		band := math.Exp(-math.Pow((a.p*.55+a.q-.95+.25*clouds(a.p*2, a.q*2, 5, 3))*3.2, 2))
		c = c.add(hx(0x8f8fd8), .42*band*clouds(a.p*4, a.q*4, 9, 5))
		s := stars(a.x, a.y, 34, 1) + (.35+.8*band)*stars(a.x, a.y, 13, 7)*.8
		mx, my := a.w*.8, a.h*.2
		r := a.h * .055
		d := math.Hypot(a.x-mx, a.y-my)
		moon := smooth(r+.8, r-.8, d) * smooth(r*.94-1, r*.94+1, math.Hypot(a.x-mx+r*.45, a.y-my-r*.2))
		c = c.add(rgb{1, 1, 1}, s*(1-smooth(r+1, r-1, d))*(1-.7*a.v)).add(hx(0xb9c4ff), .16*math.Exp(-d/r/1.9))
		c = c.to(hx(0xfff6dc), moon)
		return hill(a, c, .16, 2.3, 4, hx(0x0a0d20))
	}},
	"nebula": {false, func(a spotAt) rgb {
		return nebulaAt(a, 1)
	}},
	"planet": {false, func(a spotAt) rgb { return planetAt(a, true) }},
	"aurora": {false, func(a spotAt) rgb {
		c := auroraSky(a)
		for i := 0; i < 3; i++ {
			f := float64(i)
			base := .3 + .13*f + .16*(clouds(a.p*1.1+f*5, f, uint32(60+i), 3)-.5)*2
			t := (base - a.q) / (.34 - .04*f) // 0 at the lower edge, 1 at the top
			if t < -.12 || t > 1 {
				continue
			}
			ray := .35 + .65*clouds(a.p*16+f*3, a.q*.7, uint32(70+i), 3)
			k := smooth(-.1, .06, t) * math.Pow(1-math.Max(0, t), 1.7) * ray * (1 - .22*f)
			c = c.add(ramp(math.Max(0, t)*1.25, hx(0x4dffb0), hx(0x24c9a0), hx(0x7a52e0), hx(0xc048c8)), .95*k)
		}
		c = hill(a, c, .2, 1.9, 71, hx(0x08151f))
		return hill(a, c, .1, 3.1, 77, hx(0x030a10))
	}},
	"sunset": {false, func(a spotAt) rgb {
		return sunsetAt(a, 1)
	}},
	"ocean": {false, func(a spotAt) rgb {
		c := ramp(a.v, hx(0x3fc6de), hx(0x1583b5), hx(0x0a4a80), hx(0x04264d))
		c = c.add(hx(0xbff6ff), oceanRays(a)).add(hx(0xc9ffff), oceanWeb(a))
		b := math.Pow(math.Max(0, stars(a.x, a.y, 70, 12)-.2), 1.2)
		return c.add(rgb{.7, .95, 1}, .35*b)
	}},
	"forest": {false, func(a spotAt) rgb {
		c := forestSky(a)
		for i := 0; i < 5; i++ {
			c = c.to(forestLayer(a, i))
		}
		return c
	}},
	"mountains": {false, func(a spotAt) rgb {
		c := mountainsSky(a)
		for i := 0; i < 5; i++ {
			c = c.to(mountainsLayer(a, i))
		}
		return c
	}},
	"desert": {false, func(a spotAt) rgb {
		c := desertSky(a)
		for i := 0; i < 4; i++ {
			c = c.to(desertLayer(a, i))
		}
		return c
	}},
	"snow": {false, func(a spotAt) rgb {
		c := snowSky(a)
		for i := 0; i < 4; i++ {
			c = c.to(snowLayer(a, i))
		}
		k := 0.0
		for i, s := range []float64{26, 52, 110} {
			x, y := a.x+math.Sin(a.y/60+float64(i))*8, a.y
			gi, gj := math.Floor(x/s), math.Floor(y/s)
			px, py := (gi+.2+.6*hash(int(gi), int(gj), uint32(150+i)))*s, (gj+.2+.6*hash(int(gi), int(gj), uint32(160+i)))*s
			r := s * .045
			k = math.Max(k, smooth(r*1.6, r*.5, math.Hypot(x-px, y-py))*.9)
		}
		return c.to(rgb{1, 1, 1}, k)
	}},
	"city": {false, func(a spotAt) rgb {
		c := citySky(a)
		for i := 0; i < 3; i++ {
			c = c.to(cityLayer(a, i))
		}
		return c
	}},
	"synthwave": {false, func(a spotAt) rgb {
		return synthAt(a, 1)
	}},
	"lava": {false, func(a spotAt) rgb {
		return lavaAt(a, 1)
	}},
	"bokeh": {false, func(a spotAt) rgb {
		return bokehAt(a, 34)
	}},
}

func goldVein(a spotAt, w float64) float64 {
	return math.Pow(1-math.Abs(math.Sin((a.p*1.1-a.q*1.7+w*3)*math.Pi)), 34)
}

func carbonAt(a spotAt, shine float64) rgb {
	i, j := math.Floor(a.x/6), math.Floor(a.y/6)
	s := mod(a.y, 6) / 6
	if mod(i+j, 4) < 2 {
		s = mod(a.x, 6) / 6
	}
	g := 0.085 + 0.1*math.Sin(s*math.Pi)*(0.75+0.25*hash(int(i), int(j), 4))
	return rgb{g, g * 1.03, g * 1.1}.times(0.85 + 0.9*shine)
}

func hexAt(a spotAt, lit float64) rgb {
	const r = 26.0
	q, s := a.x*(2.0/3)/r, (-a.x/3+math.Sqrt(3)/3*a.y)/r
	i, j := math.Round(q), math.Round(s)
	k := math.Round(-q - s)
	di, dj, dk := math.Abs(i-q), math.Abs(j-s), math.Abs(k+q+s)
	if di > dj && di > dk {
		i = -j - k
	} else if dj > dk {
		j = -i - k
	}
	cx, cy := r*1.5*i, r*math.Sqrt(3)*(j+i/2)
	dx, dy := math.Abs(a.x-cx), math.Abs(a.y-cy)
	e := math.Max(dy, dx*math.Sqrt(3)/2+dy/2) / (r * math.Sqrt(3) / 2)
	h := hash(int(i), int(j), 8)
	glow := smooth(.62, .8, clouds(cx/260, cy/260, 6, 3)) + smooth(.93, 1, h)
	glow *= lit
	c := hx(0x0c1524).to(hx(0x16263f), h*.8+.2*(1-e))
	c = c.to(hx(0x1fb6ff), .5*glow*(1.1-e*.6))
	return c.to(hx(0x050a13), smooth(.88, .97, e)).add(hx(0x2aa8ff), .22*glow*smooth(.8, .9, e)*smooth(1, .93, e))
}

func topoAt(a spotAt, ink float64) rgb {
	f := func(x, y float64) float64 { return clouds(x*1.7, y*1.7, 31, 4) * 22 }
	z := f(a.p, a.q)
	e := 1 / a.h
	grad := math.Hypot(f(a.p+e, a.q)-z, f(a.p, a.q+e)-z) + 1e-9
	d := math.Abs(z-math.Round(z)) / grad
	wide, k := 0.6, .5
	if mod(math.Round(z), 5) == 0 {
		wide, k = 1.1, .95
	}
	c := ramp(z/22, hx(0x10231f), hx(0x1c4238), hx(0x35674c), hx(0x6d8a56))
	return c.to(hx(0xd9e8bf), ink*k*.7*smooth(wide+.7, wide-.4, d))
}

func nebulaAt(a spotAt, shine float64) rgb {
	wx, wy := clouds(a.p*1.8, a.q*1.8, 41, 4), clouds(a.p*1.8+9, a.q*1.8+4, 43, 4)
	n := clouds(a.p*1.6+wx*2.2, a.q*1.6+wy*2.2, 47, 6)
	m := clouds(a.p*2.1-wy*2, a.q*2.1+wx*2, 53, 5)
	c := hx(0x05050f).to(hx(0x3a1464), smooth(.3, .65, n))
	c = c.to(hx(0xc2327f), .85*smooth(.5, .78, n)*smooth(.3, .7, m))
	c = c.add(hx(0x1c8fd6), .75*smooth(.52, .8, m)*smooth(.7, .35, n))
	c = c.add(hx(0xffd9a0), .8*smooth(.68, .9, n*.6+m*.45))
	dark := smooth(.35, .6, clouds(a.p*4+wx*3, a.q*4, 59, 5))
	return c.times(.85+.75*dark).add(rgb{1, .97, .93}, shine*(stars(a.x, a.y, 40, 3)+.7*stars(a.x, a.y, 15, 5)))
}

func sunsetAt(a spotAt, cloudy float64) rgb {
	const sea = .7
	q := a.q
	wave := 0.0
	if q > sea { // the sea is the sky upside down, shaken by waves
		dd := (q - sea) / (1 - sea)
		wave = (noise(a.p*9/(dd+.15), q*170/(dd*2+.5), 5) - .5) * .11 * (dd + .25)
		q = sea - (q-sea)*1.6 + wave
	}
	c := ramp(q/sea, hx(0x2a2158), hx(0x6b2f77), hx(0xd0526b), hx(0xf98b55), hx(0xffd27a))
	cl := clouds(a.p*1.5+wave*3, q*7, 21, 5)
	col, k := sunsetCloud(q, cl)
	if a.q <= sea {
		k *= cloudy
	}
	c = c.to(col, k)
	d := math.Hypot(a.p-a.w/a.h*.5, q-.58)
	c = c.add(hx(0xffa95c), .55*math.Exp(-d*5))
	if a.q <= sea {
		return c.to(hx(0xfff3cf), smooth(.077, .072, d))
	}
	z := (a.q - sea) / (1 - sea)
	c = c.times(.72).to(hx(0x3a1f55), .35*z)
	path := math.Exp(-math.Pow((a.p-a.w/a.h*.5)/(.05+.13*z), 2)) // the sun glittering on the water
	c = c.add(hx(0xffd08a), .9*path*smooth(.42, .75, noise(a.p*11/(z+.15), a.q*190/(z*2+.5), 6)))
	return c
}

func sunsetCloud(q, cl float64) (rgb, float64) {
	return hx(0xffb48a).to(hx(0x7a3868), clamp(1.1-q*1.3, 0, 1)), .7 * smooth(.5, .78, cl) * smooth(.62, .3, q)
}

func lavaAt(a spotAt, gain float64) rgb {
	w := clouds(a.p*2.5, a.q*2.5, 191, 4)
	best, second := 9.0, 9.0
	x, y := a.p*5+w*1.6, a.q*5+w*1.2
	for j := -1.0; j <= 1; j++ {
		for i := -1.0; i <= 1; i++ {
			gx, gy := math.Floor(x)+i, math.Floor(y)+j
			d := math.Hypot(gx+hash(int(gx), int(gy), 192)-x, gy+hash(int(gx), int(gy), 193)-y)
			if d < best {
				best, second = d, best
			} else if d < second {
				second = d
			}
		}
	}
	e := second - best
	rock := hx(0x1c1412).to(hx(0x3b2a26), clouds(a.p*14, a.q*14, 194, 4)).times(.6 + .8*smooth(0, .5, e))
	heat := smooth(.17, 0, e) * (.65 + .5*w) * gain
	return rock.add(hx(0xff4a10), .5*gain*math.Exp(-e*6)*w).to(ramp(heat, hx(0x8a1605), hx(0xff5a12), hx(0xffd24a), hx(0xfff5c2)), smooth(.02, .5, heat))
}

func synthAt(a spotAt, grid float64) rgb {
	const hz = .6
	cx := a.w / a.h / 2
	if a.q > hz {
		z := 1 / (a.q - hz + .012)
		x := (a.p - cx) * z
		fw := z / a.h
		g := math.Max(smooth(fw*1.6, fw*.3, math.Abs(x*1.1-math.Round(x*1.1))), smooth(fw*z*.12+.02, 0, math.Abs(z*.55-math.Round(z*.55)))*clamp(3-z*.05, 0, 1))
		c := hx(0x12042e).to(hx(0x2b0a52), (a.q-hz)*2)
		return c.add(hx(0xff3fd0), grid*.9*g*clamp(1.25-z*.022, .15, 1)).add(hx(0xff5fa8), .5*math.Exp(-(a.q-hz)*22))
	}
	c := ramp(a.q/hz, hx(0x0b0326), hx(0x2c0a5a), hx(0x7d1d8a), hx(0xff5a9d)).add(rgb{1, 1, 1}, .9*stars(a.x, a.y, 30, 8)*(1-a.q/hz))
	d := math.Hypot(a.p-cx, a.q-.4)
	c = c.add(hx(0xff4f9a), .45*math.Exp(-math.Max(0, d-.2)*8))
	cut := 1.0
	if t := (a.q - .36) / .24; t > 0 {
		cut = smooth(.1, .16, math.Abs(mod(t*6, 1)-.5)*(1.55-t))
	}
	c = c.to(ramp((a.q-.2)/.4, hx(0xffe66b), hx(0xff9a4a), hx(0xff3f8e)), smooth(.202, .199, d)*cut)
	m := hz - .17*ridge(a.p*2.3+1.3, 180, 4)*smooth(.12, .55, math.Abs(a.p-cx))
	if a.q > m {
		e := smooth(.006, 0, a.q-m)
		c = hx(0x1a0638).add(hx(0x35e0ff), .85*e+.12*lines((a.p*1.2+a.q)*a.h, 16, .5)+.12*lines((a.p*1.2-a.q)*a.h, 16, .5))
	}
	return c
}

func bokehAt(a spotAt, n int) rgb {
	c := ramp((a.u+a.v)/2, hx(0x1b1140), hx(0x3b1d5e), hx(0x12305c)).times(.8 + .4*clouds(a.p*2, a.q*2, 3, 3))
	for i := 0; i < n; i++ {
		r := .025 + .085*math.Pow(hash(i, 1, 201), 1.6)
		d := math.Hypot(a.p-hash(i, 2, 201)*a.w/a.h, a.q-hash(i, 3, 201))
		if d > r*1.1 {
			continue
		}
		col := ramp(hash(i, 4, 201), hx(0xffc86b), hx(0xff6fa8), hx(0x8f7bff), hx(0x57d5ff))
		c = c.add(col, (.2+.4*hash(i, 5, 201))*smooth(r+.004, r-.004, d)*(.65+.35*smooth(r*.75, r, d)))
	}
	return c
}

// planetAt without whole leaves out the planet and the part of the ring in front of it.
func planetAt(a spotAt, whole bool) rgb {
	c := ramp(a.v, hx(0x03040d), hx(0x0c1030)).add(hx(0x4a3b8f), .3*clouds(a.p*1.5, a.q*1.5, 3, 4)*a.u)
	c = c.add(rgb{1, 1, 1}, stars(a.x, a.y, 36, 4)+.6*stars(a.x, a.y, 14, 9))
	r := .34
	cx, cy := a.w/a.h*.7, .56
	x, y := (a.p-cx)/r, (a.q-cy)/r
	d := x*x + y*y
	ring := func() {
		tx, ty := x*.94+y*.34, (-x*.34+y*.94)/.22
		t := math.Hypot(tx, ty)
		k := smooth(1.35, 1.42, t) * smooth(2.15, 2.05, t) * (.35 + .65*noise(t*26, 1, 6))
		if tx > .1 && d < 1.05 {
			k *= .9
		}
		c = c.to(hx(0xe6c9a0), .8*k)
	}
	front := (-x*.34 + y*.94) > 0
	if !front {
		ring()
	}
	if d < 1.03 && whole {
		z := math.Sqrt(math.Max(0, 1-d))
		lat := y*.94 - x*.34 + .07*clouds(x*3+z, y*6, 8, 4)
		p := ramp(clouds(lat*5+3, .5, 12, 4)*1.3-.15, hx(0x8a4b2d), hx(0xd98b4e), hx(0xf2cf9a), hx(0xb0603c))
		light := clamp(-x*.62-y*.45+z*.65, 0, 1)
		c = c.to(p.times(.05+1.05*light), smooth(1.015, .985, math.Sqrt(d)))
	}
	if front && whole {
		ring()
	}
	return c.add(hx(0xffb070), .14*math.Exp(-math.Max(0, math.Sqrt(d)-1)*7)*clamp(.6-x*.5, 0, 1))
}

func auroraSky(a spotAt) rgb {
	return ramp(a.v, hx(0x040b1c), hx(0x0a2036), hx(0x134052)).add(rgb{1, 1, 1}, stars(a.x, a.y, 30, 6)*(1-a.v))
}

func oceanRays(a spotAt) float64 {
	ray := clouds(math.Atan2(a.p-a.w/a.h*.35, a.q+.45)*9, 1, 31, 3)
	return .55 * smooth(.45, .85, ray) * math.Pow(1-a.v, 1.6)
}

func oceanWeb(a spotAt) float64 {
	x, y := a.p*7+clouds(a.p*4, a.q*4, 33, 2)*2, a.q*7
	web := math.Abs(noise(x, y, 35)-.5) + math.Abs(noise(x*1.6+4, y*1.6, 36)-.5)
	return .4 * smooth(.16, .0, web) * math.Pow(1-a.v, 2.2)
}

func forestSky(a spotAt) rgb {
	c := ramp(a.v, hx(0xf6e7c4), hx(0xcfe0c6), hx(0x9dc3a8))
	d := math.Hypot(a.p-a.w/a.h*.66, a.q-.22)
	c = c.add(hx(0xffe6a6), .45*math.Exp(-d*4.5))
	return c
}

// forestLayer is the color of layer i, counted from the back, and how much of it covers this place.
func forestLayer(a spotAt, i int) (rgb, float64) {
	f := float64(i)
	y := .36 + .14*f - .09*(clouds(a.p*1.4+f*7, f, uint32(80+i), 3)-.5)
	scale := 15 - 2.4*f
	top := y - pines(a.p*scale+f*3.3, uint32(90+i))*(.075+.028*f)
	col := ramp(f/4, hx(0x9fc4ad), hx(0x6c9f86), hx(0x3f7560), hx(0x1f4c3d), hx(0x0d2a22))
	fog := smooth(y+.16, y-.02, a.q) * .1 * (4 - f)
	return col.to(hx(0xe3ecd2), fog+.35*smooth(y, y+.2, a.q)*(1-f/4)), smooth(top-.0015, top+.0015, a.q)
}

func mountainsSky(a spotAt) rgb {
	c := ramp(a.v*1.35, hx(0x3d5a99), hx(0x8fa7d6), hx(0xf3c9b7), hx(0xffe3b5))
	c = c.add(hx(0xffffff), .3*smooth(.55, .85, clouds(a.p*1.7, a.q*6, 15, 5)))
	return c
}

// mountainsLayer is the color of layer i, counted from the back, and how much of it covers this place.
func mountainsLayer(a spotAt, i int) (rgb, float64) {
	f := float64(i)
	x := a.p*(1.15+.35*f) + f*4.7
	h := ridge(x, uint32(100+i), 6-min(i, 2))
	top := .34 + .135*f + (.62-h)*(.42-.045*f)
	col := ramp(f/4, hx(0x9aa9d0), hx(0x6f80b3), hx(0x495a90), hx(0x2c3a68), hx(0x161f42))
	if i < 3 { // snow on the high peaks, brighter on the sunny side
		side := ridge(x+.01, uint32(100+i), 5) - h
		snow := smooth(.05, .0, a.q-top) * smooth(.52, .6, h)
		col = col.to(hx(0xf6f4fb).times(.82+clamp(side*9, -.2, .2)), .85*snow*smooth(.3, .5, noise(a.p*60, a.q*40, 7)+.25))
	}
	col = col.to(hx(0xf0d3c6), (.5-.1*f)*smooth(top, top+.3, a.q))
	return col, smooth(top-.0012, top+.0012, a.q)
}

func desertSky(a spotAt) rgb {
	c := ramp(a.v*1.7, hx(0x2f6fa8), hx(0x86bfd9), hx(0xf6dfb0))
	d := math.Hypot(a.p-a.w/a.h*.24, a.q-.2)
	c = c.add(hx(0xfff1c4), .6*math.Exp(-d*7)).to(hx(0xfffbea), smooth(.052, .047, d))
	return c
}

// desertLayer is the color of layer i, counted from the back, and how much of it covers this place.
func desertLayer(a spotAt, i int) (rgb, float64) {
	f := float64(i)
	x := a.p*(.8+.25*f) + f*2.9
	n := noise(x, f, 120)
	top := .47 + .14*f - .16*n
	slope := noise(x+.03, f, 120) - n
	col := ramp(f/3, hx(0xf0c98d), hx(0xe3a862), hx(0xc97f41), hx(0x9c5630))
	col = col.times(1 + clamp(slope*5, -.24, .16))
	t := (a.q - top) * 60
	col = col.times(1 + .06*math.Sin(t*(1+.4*f)+noise(a.p*9, a.q*5, 13)*9)*smooth(0, 6, t))
	return col, smooth(top-.0015, top+.0015, a.q)
}

func snowSky(a spotAt) rgb {
	c := ramp(a.v*1.2, hx(0x6f8fc0), hx(0xa9c1e2), hx(0xe5ecf7))
	return c
}

// snowLayer is the color of layer i, counted from the back, and how much of it covers this place.
func snowLayer(a spotAt, i int) (rgb, float64) {
	f := float64(i)
	y := .5 + .13*f - .1*(noise(a.p*1.3+f*5, f, 130)-.5)
	ground, k := hx(0xffffff).to(hx(0xc9d8ee), .25*f*smooth(y, y+.2, a.q)+.12*noise(a.p*3, a.q*8, 9)), smooth(y-.002, y+.004, a.q)
	if i == 3 {
		return ground, k
	}
	top := y - pines(a.p*(12-2*f)+f*4, uint32(140+i))*(.09+.03*f)
	tree := ramp(f/2, hx(0x8fa8cb), hx(0x5f7ea8), hx(0x35557f))
	tree = tree.to(hx(0xffffff), .75*smooth(.018, .002, a.q-top))
	t := smooth(top-.0015, top+.0015, a.q)
	cover := 1 - (1-t)*(1-k) // the ground lies over the trees
	return tree.to(ground, k/math.Max(cover, 1e-9)), cover
}

func citySky(a spotAt) rgb {
	c := ramp(a.v, hx(0x0a1030), hx(0x2a2660), hx(0x8a3f7a), hx(0xf08a5d)).add(rgb{1, 1, 1}, .8*stars(a.x, a.y, 34, 2)*math.Max(0, 1-a.v*2.2))
	return c
}

// cityLayer is the color of layer i, counted from the back, and how much of it covers this place.
func cityLayer(a spotAt, i int) (rgb, float64) {
	f := float64(i)
	bw := .05 + .022*f
	b := math.Floor((a.p + f*.37) / bw)
	h := hash(int(b), i, 170)
	top := .72 - .34*h*(1-.16*f) + .1*f
	l := a.p + f*.37 - b*bw
	if hash(int(b), i, 171) > .6 { // a thinner top floor
		if l > bw*.25 && l < bw*.75 {
			top -= .035
		}
	}
	if hash(int(b), i, 172) > .75 && math.Abs(l-bw/2) < .0012 {
		top -= .1
	}
	if a.q < top {
		return rgb{}, 0
	}
	col := ramp(f/2, hx(0x4a3a72), hx(0x241f4a), hx(0x0c0e25))
	wx, wy := l/(.0082+.002*f), (a.q-top)/(.0135+.003*f)
	ix, iy := math.Floor(wx), math.Floor(wy)
	if fx, fy := wx-ix, wy-iy; fx > .3 && fx < .82 && fy > .3 && fy < .8 && wy > 1 && l > .004 && l < bw-.004 {
		if o := hash(int(ix)+int(b)*31, int(iy)+i*97, 173); o > .55 {
			col = col.to(hx(0xffd98a).to(hx(0x9fd8ff), smooth(.9, .93, o)), .35+.3*f)
		}
	}
	return col, 1
}

// hill lays a dark ridge over the bottom of a picture.
func hill(a spotAt, c rgb, height, wide float64, seed uint32, col rgb) rgb {
	top := 1 - height*(.45+.75*ridge(a.p*wide, seed, 5))
	return c.to(col, smooth(top-.0015, top+.0015, a.q))
}

var backCache struct {
	sync.Mutex
	m map[backKey]*image.RGBA
}

type backKey struct {
	name string
	w, h int
}

// backdrop paints a premade background, or takes it from the last few that were painted.
// The picture is shared, so it must not be changed.
func backdrop(name string, w, h int) *image.RGBA {
	k := backKey{name, w, h}
	backCache.Lock()
	defer backCache.Unlock()
	if img := backCache.m[k]; img != nil {
		return img
	}
	b, ok := premade[name]
	if !ok {
		return nil
	}
	img := (*image.RGBA)(paintBack(w, h, func(a spotAt) (rgb, float64) { return b.make(a), 1 }))
	if len(backCache.m) >= 12 || backCache.m == nil {
		backCache.m = map[backKey]*image.RGBA{}
	}
	backCache.m[k] = img
	return img
}

func byte8(v float64) uint8 { return uint8(clamp(v, 0, 1)*255 + .5) }

// paintBack fills a picture from a formula for color and cover. The color is not multiplied by the cover.
func paintBack(w, h int, at func(spotAt) (rgb, float64)) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	fw, fh := float64(w), float64(h)
	split(h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := 0; x < w; x++ {
				fx, fy := float64(x)+.5, float64(y)+.5
				c, k := at(spotAt{fx, fy, fx / fw, fy / fh, fx / fh, fy / fh, fw, fh})
				n := (hash(x, y, 77) - .5) / 255 // hides the steps in soft gradients
				i := img.PixOffset(x, y)
				img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = byte8(c.r+n), byte8(c.g+n), byte8(c.b+n), byte8(k)
			}
		}
	})
	return img
}
