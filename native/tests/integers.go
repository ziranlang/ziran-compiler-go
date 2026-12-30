package main

import (
	"fmt"
	"math/big"
	"math/rand"
)

func invalidMode() {
	defer func() { fmt.Println(recover()) }()
	new(big.Int).Divide(big.NewInt(3), big.NewInt(2), nil, big.AwayFromZero)
}

func main() {
	invalidMode()
	x, ok := new(big.Int).SetString("123456789012345678901234567890", 10)
	y := big.NewInt(-17)
	fmt.Println(ok, x.String(), x.Text(36), x.Sign(), x.BitLen(), x.TrailingZeroBits(), x.Bit(65), x.Cmp(y), x.CmpAbs(y))
	fmt.Println(x.IsInt64(), x.IsUint64(), y.Int64(), x.Uint64())
	fmt.Println(x.Float64())
	var z, r big.Int
	fmt.Println(z.Set(x).String(), z.SetInt64(-42).String(), z.SetUint64(1<<63).String())
	fmt.Println(z.Abs(y).String(), z.Neg(x).String(), z.Add(x, y).String(), z.Sub(x, y).String(), z.Mul(x, y).String())
	fmt.Println(z.Binomial(100, 35).String(), z.MulRange(3, 25).String(), z.Exp(big.NewInt(12), big.NewInt(24), nil).String(), z.Sqrt(x).String())
	fmt.Println(z.GCD(nil, nil, big.NewInt(96), big.NewInt(36)))
	// Compare rounding and signed remainders for positive and negative divisors.
	for _, d := range []*big.Int{big.NewInt(4), big.NewInt(-4)} {
		fmt.Println(z.Div(y, d).String(), z.Mod(y, d).String(), z.Quo(y, d).String(), z.Rem(y, d).String())
		fmt.Println(z.DivMod(y, d, &r))
		fmt.Println(z.QuoRem(y, d, &r))
		for _, mode := range []big.RoundingMode{big.Trunc, big.Floor, big.Round, big.Ceil} {
			fmt.Println(z.Divide(y, d, &r, mode))
		}
	}
	fmt.Println(z.And(x, y).String(), z.AndNot(x, y).String(), z.Or(x, y).String(), z.Xor(x, y).String(), z.Not(y).String())
	fmt.Println(z.Lsh(x, 65).String(), z.Rsh(y, 2).String(), z.SetBit(x, 128, 1).Text(16))
	fmt.Println(z.SetBits(x.Bits()).Cmp(x))
	var bytes big.Int
	fmt.Println(x.Bytes(), x.FillBytes(make([]byte, 20)), bytes.SetBytes(x.Bytes()).Cmp(x))
	fmt.Println(string(x.Append([]byte("hex="), 16)))
	fmt.Println(y.AppendText([]byte("y=")))
	buf, err := y.GobEncode()
	fmt.Println(err, r.GobDecode(buf), r.Cmp(y))
	buf, err = x.MarshalText()
	fmt.Println(string(buf), err, r.UnmarshalText(buf), r.Cmp(x))
	buf, err = y.MarshalJSON()
	fmt.Println(string(buf), err, r.UnmarshalJSON(buf), r.Cmp(y), r.UnmarshalJSON([]byte("no")) != nil)
	// Small fixed inputs keep these public API comparisons reproducible.
	a, p := big.NewInt(4), big.NewInt(11)
	fmt.Println(a.ProbablyPrime(0), p.ProbablyPrime(0), big.Jacobi(a, p), r.ModInverse(a, p).String(), r.ModSqrt(a, p).String())
	fmt.Println(r.Rand(rand.New(rand.NewSource(123)), big.NewInt(100)))
}
