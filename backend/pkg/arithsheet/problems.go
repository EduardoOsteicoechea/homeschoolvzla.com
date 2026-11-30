package arithsheet

import "math/rand"

// Factors is a two-digit pair. A is the top number, B the bottom number.
type Factors struct {
	A int
	B int
}

// SampleFactors returns one multiplication and one division per arithmetic cell.
// Division is a two-digit dividend over a one-digit divisor (2–9).
func SampleFactors(seed int64) (mult, div []Factors) {
	rng := rand.New(rand.NewSource(seed))
	n := arithGridCols * arithGridRows
	mult = make([]Factors, n)
	for i := range mult {
		mult[i] = Factors{A: twoDigit(rng), B: twoDigit(rng)}
	}
	div = make([]Factors, n)
	for i := range div {
		div[i] = Factors{A: twoDigit(rng), B: 2 + rng.Intn(8)}
	}
	return mult, div
}

// SampleClass is the starter sheet: new two-digit multiplications and exact
// one-digit divisions (both numbers from 2–9, dividend divisible by the divisor).
func SampleClass(seed int64) (mult, div []Factors) {
	rng := rand.New(rand.NewSource(seed))
	n := arithGridCols * arithGridRows
	mult = make([]Factors, n)
	for i := range mult {
		mult[i] = Factors{A: twoDigit(rng), B: twoDigit(rng)}
	}
	div = oneDigitDivisions(rng, n)
	return mult, div
}

func oneDigitDivisions(rng *rand.Rand, n int) []Factors {
	pool := exactOneDigitDivisions()
	out := make([]Factors, 0, n)
	for len(out) < n {
		rng.Shuffle(len(pool), func(i, j int) {
			pool[i], pool[j] = pool[j], pool[i]
		})
		out = append(out, pool...)
	}
	return out[:n]
}

func exactOneDigitDivisions() []Factors {
	out := make([]Factors, 0, 16)
	for b := 2; b <= 9; b++ {
		for a := b; a <= 9; a += b {
			out = append(out, Factors{A: a, B: b})
		}
	}
	return out
}

// SampleWide is the second worksheet. Each multiplication is three digits by
// three digits, five rows on the left. Divisions stay exact one-digit problems,
// eight rows on the right.
func SampleWide(seed int64) (mult, div []Factors) {
	rng := rand.New(rand.NewSource(seed))
	mult = make([]Factors, arithGridCols*wideMultRows)
	for i := range mult {
		mult[i] = Factors{A: threeDigit(rng), B: threeDigit(rng)}
	}
	div = oneDigitDivisions(rng, arithGridCols*wideDivRows)
	return mult, div
}

// SampleTomorrow is the 19 Nov sheet: six three-digit multiplications,
// scrambled facts from the 6–9 tables, and six exact one-digit divisions.
func SampleTomorrow(seed int64) (mult, div, table []Factors) {
	rng := rand.New(rand.NewSource(seed))
	mult = make([]Factors, arithGridCols*tomorrowMultRows)
	for i := range mult {
		mult[i] = Factors{A: threeDigit(rng), B: threeDigit(rng)}
	}
	div = oneDigitDivisions(rng, tomorrowDivs)
	table = tableFacts(rng, tomorrowTableN)
	return mult, div, table
}

// SampleSheet23 is the 23 Nov sheet. Multiplications stay three digits.
// Each division is an exact two-digit dividend over a one-digit divisor.
func SampleSheet23(seed int64) (mult, div, table []Factors) {
	rng := rand.New(rand.NewSource(seed))
	mult = make([]Factors, arithGridCols*tomorrowMultRows)
	for i := range mult {
		mult[i] = Factors{A: threeDigit(rng), B: threeDigit(rng)}
	}
	div = twoDigitDivisions(rng, tomorrowDivs)
	table = tableFacts(rng, tomorrowTableN)
	return mult, div, table
}

func twoDigitDivisions(rng *rand.Rand, n int) []Factors {
	pool := make([]Factors, 0, 80)
	for b := 2; b <= 9; b++ {
		start := b * 2
		if start < 10 {
			start = ((10 + b - 1) / b) * b
		}
		for a := start; a <= 99; a += b {
			pool = append(pool, Factors{A: a, B: b})
		}
	}
	rng.Shuffle(len(pool), func(i, j int) {
		pool[i], pool[j] = pool[j], pool[i]
	})
	if n > len(pool) {
		n = len(pool)
	}
	return pool[:n]
}

func tableFacts(rng *rand.Rand, n int) []Factors {
	pool := make([]Factors, 0, 60)
	for a := 6; a <= 9; a++ {
		for b := 1; b <= 10; b++ {
			pool = append(pool, Factors{A: a, B: b})
		}
	}
	rng.Shuffle(len(pool), func(i, j int) {
		pool[i], pool[j] = pool[j], pool[i]
	})
	if n > len(pool) {
		n = len(pool)
	}
	return pool[:n]
}

func twoDigit(rng *rand.Rand) int {
	return 10 + rng.Intn(90)
}

func threeDigit(rng *rand.Rand) int {
	return 100 + rng.Intn(900)
}
