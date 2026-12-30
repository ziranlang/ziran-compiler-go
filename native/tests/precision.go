package main

import (
	"fmt"
	"math/big"
)

// Forward the scanner and formatter states supplied by fmt, including the
// width, precision and verb, to the corresponding arbitrary-precision type.
type number struct {
	i big.Int
	r big.Rat
	f big.Float
}

func (n *number) Scan(s fmt.ScanState, verb rune) error {
	switch verb {
	case 'd':
		return n.i.Scan(s, verb)
	case 'v':
		return n.r.Scan(s, verb)
	default:
		return n.f.Scan(s, verb)
	}
}
func (n *number) Format(s fmt.State, verb rune) {
	if verb == 'x' {
		n.i.Format(s, verb)
	} else {
		n.f.Format(s, verb)
	}
}

func fractions() {
	a, b := big.NewRat(-22, 7), big.NewRat(5, 8)
	fmt.Println(a.String(), a.RatString(), a.FloatString(8), a.Num(), a.Denom(), a.Sign(), a.Cmp(b), a.IsInt())
	fmt.Println(a.Float32())
	fmt.Println(b.Float64())
	fmt.Println(a.FloatPrec())
	fmt.Println(b.FloatPrec())
	var z big.Rat
	fmt.Println(z.Abs(a).String(), z.Neg(b).String(), z.Inv(a).String())
	fmt.Println(z.Add(a, b).RatString(), z.Sub(a, b).RatString(), z.Mul(a, b).RatString(), z.Quo(a, b).RatString())
	fmt.Println(z.SetInt64(-1).String(), z.SetUint64(1<<63).String(), z.SetInt(big.NewInt(4)).RatString())
	fmt.Println(z.SetFrac64(6, -8).String(), z.SetFrac(big.NewInt(2), big.NewInt(8)).String(), z.SetFloat64(.125).String())
	fmt.Println(z.SetString("-1.2345e2"))
	fmt.Println(z.Set(&z).RatString())
	raw, err := a.GobEncode()
	fmt.Println(err, z.GobDecode(raw), z.Cmp(a))
	raw, err = b.MarshalText()
	fmt.Println(string(raw), err, z.UnmarshalText(raw), z.Cmp(b))
	fmt.Println(a.AppendText([]byte("r=")))
}
func invalid() {
	defer func() { fmt.Println(recover().(big.ErrNaN).Error()) }()
	new(big.Float).Mul(big.NewFloat(0), big.NewFloat(0).SetInf(true))
}
func floating() {
	x, base, err := big.ParseFloat("0x1.8p+2", 0, 80, big.ToNearestEven)
	fmt.Println(x.String(), base, err, x.MinPrec(), x.Prec(), x.Mode().String(), x.IsInt())
	var z big.Float
	fmt.Println(z.SetPrec(12).SetMode(big.ToNegativeInf).SetRat(big.NewRat(1, 3)), z.Acc().String(), z.Sign(), z.Signbit())
	fmt.Println(z.Float32())
	fmt.Println(z.Float64())
	fmt.Println(z.Uint64())
	fmt.Println(z.Int64())
	fmt.Println(z.Int(nil))
	fmt.Println(z.Rat(nil))
	y := new(big.Float).Copy(&z)
	fmt.Println(y.Cmp(&z), y.Text('g', 10), string(y.Append([]byte("f="), 'e', 5)))
	fmt.Println(z.Add(x, y).String(), z.Sub(x, y).String(), z.Mul(x, y).String(), z.Quo(x, y).String(), z.Sqrt(x).String())
	fmt.Println(z.Neg(x).String(), z.Abs(&z).String(), z.SetInf(true).IsInf(), z.Signbit())
	fmt.Println(z.SetInt64(-7).String(), z.SetUint64(2).String(), z.SetInt(big.NewInt(11)).String(), z.SetFloat64(.75).String())
	mant := new(big.Float)
	exponent := x.MantExp(mant)
	fmt.Println(mant, exponent, z.SetMantExp(mant, exponent))
	fmt.Println(z.Parse("3.14159265", 10))
	fmt.Println(z.SetString("-2.125"))
	fmt.Println(z.Set(x).String())
	raw, err := y.GobEncode()
	var back big.Float
	fmt.Println(err, back.GobDecode(raw), back.Cmp(y), back.Prec(), back.Mode())
	raw, err = x.MarshalText()
	fmt.Println(string(raw), err, back.UnmarshalText(raw), back.Cmp(x))
	fmt.Println(x.AppendText([]byte("x=")))
	invalid()
}
func main() {
	var n number
	fmt.Println(fmt.Sscanf("123456789012345678901234 2/7 3.125", "%d %v %f", &n, &n, &n))
	fmt.Printf("%#x %s %10.4f\n", &n, n.r.String(), &n)
	fractions()
	floating()
}
