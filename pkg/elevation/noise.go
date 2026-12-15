package elevation

import "math"

// noise3D provides deterministic, zero-allocation 3D gradient noise (Perlin-style)
// supporting seamless cylindrical/toroidal wrapping as well as standard 2D fields (z=0).
type noise3D struct {
	perm [512]uint8
}

func newNoise3D(seed int64) *noise3D {
	var p [256]uint8
	for i := range 256 {
		p[i] = uint8(i)
	}
	// SplitMix64 shuffle for deterministic seed decorrelation.
	state := uint64(seed) + 0x9e3779b97f4a7c15
	next := func() uint64 {
		state += 0x9e3779b97f4a7c15
		z := state
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
		z = (z ^ (z >> 27)) * 0x94d049bb133111eb
		return z ^ (z >> 31)
	}
	for i := 255; i > 0; i-- {
		j := int(next() % uint64(i+1))
		p[i], p[j] = p[j], p[i]
	}
	n := &noise3D{}
	for i := range 256 {
		n.perm[i] = p[i]
		n.perm[i+256] = p[i]
	}
	return n
}

func fade(t float64) float64 {
	return t * t * t * (t*(t*6-15) + 10)
}

func lerp(t, a, b float64) float64 {
	return a + t*(b-a)
}

func grad3(hash uint8, x, y, z float64) float64 {
	h := hash & 15
	u := y
	if h < 8 {
		u = x
	}
	v := z
	if h < 4 {
		v = y
	} else if h == 12 || h == 14 {
		v = x
	}
	res := u
	if (h & 1) != 0 {
		res = -u
	}
	if (h & 2) != 0 {
		res -= v
	} else {
		res += v
	}
	return res
}

// Eval3 returns smooth gradient noise in approximately [-1, 1].
func (n *noise3D) Eval3(x, y, z float64) float64 {
	xi := int(math.Floor(x))
	yi := int(math.Floor(y))
	zi := int(math.Floor(z))

	xf := x - float64(xi)
	yf := y - float64(yi)
	zf := z - float64(zi)

	X := xi & 255
	Y := yi & 255
	Z := zi & 255

	u := fade(xf)
	v := fade(yf)
	w := fade(zf)

	p := &n.perm
	A := int(p[X]) + Y
	AA := int(p[A]) + Z
	AB := int(p[A+1]) + Z
	B := int(p[X+1]) + Y
	BA := int(p[B]) + Z
	BB := int(p[B+1]) + Z

	return lerp(w,
		lerp(v,
			lerp(u, grad3(p[AA], xf, yf, zf), grad3(p[BA], xf-1, yf, zf)),
			lerp(u, grad3(p[AB], xf, yf-1, zf), grad3(p[BB], xf-1, yf-1, zf)),
		),
		lerp(v,
			lerp(u, grad3(p[AA+1], xf, yf, zf-1), grad3(p[BA+1], xf-1, yf, zf-1)),
			lerp(u, grad3(p[AB+1], xf, yf-1, zf-1), grad3(p[BB+1], xf-1, yf-1, zf-1)),
		),
	)
}

// FBM evaluates multi-octave fractional Brownian motion in [-1, 1].
func (n *noise3D) FBM(x, y, z float64, octaves int, lacunarity, gain float64) float64 {
	if octaves < 1 {
		octaves = 1
	}
	sum := 0.0
	amp := 1.0
	freq := 1.0
	norm := 0.0
	for range octaves {
		sum += amp * n.Eval3(x*freq, y*freq, z*freq)
		norm += amp
		amp *= gain
		freq *= lacunarity
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

// RidgedFBM evaluates ridged multifractal noise in [0, 1] for sharp mountain spines.
func (n *noise3D) RidgedFBM(x, y, z float64, octaves int, lacunarity, gain float64) float64 {
	if octaves < 1 {
		octaves = 1
	}
	sum := 0.0
	amp := 1.0
	freq := 1.0
	norm := 0.0
	for range octaves {
		v := 1.0 - math.Abs(n.Eval3(x*freq, y*freq, z*freq))
		v *= v
		sum += amp * v
		norm += amp
		amp *= gain
		freq *= lacunarity
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}
