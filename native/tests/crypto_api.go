// Compare the Go standard library's public interfaces on identical messages.
package main

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/pem"
	"fmt"
	"math/big"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func hashes(message []byte) {
	crypto.RegisterHash(crypto.SHA224, sha256.New224)
	for _, id := range []crypto.Hash{crypto.SHA1, crypto.SHA224, crypto.SHA256} {
		h := id.New()
		h.Write(message)
		fmt.Printf("%s %v %d %t %x\n", id.String(), id.HashFunc(), id.Size(), id.Available(), h.Sum(nil))
	}
	h := sha1.New()
	h.Write(message)
	sum := sha1.Sum(message)
	fmt.Println(bytes.Equal(h.Sum(nil), sum[:]))
	short := sha256.New224()
	short.Write(message[:len(message)/2])
	short.Write(message[len(message)/2:])
	sum224 := sha256.Sum224(message)
	fmt.Printf("%x %t\n", sum224, bytes.Equal(short.Sum(nil), sum224[:]))
	pub, signer, err := ed25519.GenerateKey(nil)
	must(err)
	sig, err := crypto.SignMessage(signer, rand.Reader, message, crypto.Hash(0))
	must(err)
	fmt.Println(ed25519.Verify(pub, message, sig))
}

func derive(message []byte) {
	secret := bytes.Repeat([]byte{0x0b}, 22)
	salt := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	info := "\xf0\xf1\xf2\xf3\xf4\xf5\xf6\xf7\xf8\xf9"
	prk, err := hkdf.Extract(sha256.New, secret, salt)
	must(err)
	out, err := hkdf.Expand(sha256.New, prk, info, 42)
	must(err)
	key, err := hkdf.Key(sha256.New, secret, salt, info, 42)
	must(err)
	fmt.Printf("%x %t\n", out, hmac.Equal(out, key))
	mac := hmac.New(sha256.New, key)
	mac.Write(message)
	fmt.Printf("%x\n", mac.Sum(nil))
	_, err = hkdf.Expand(sha256.New, prk, info, 255*sha256.Size+1)
	fmt.Println(err != nil)
}

func checks() {
	a, b := []byte{1, 2, 3}, []byte{1, 2, 4}
	for _, v := range []int{0, 1} {
		subtle.WithDataIndependentTiming(func() { subtle.ConstantTimeCopy(v, a, b) })
		fmt.Println(a, subtle.ConstantTimeByteEq(a[2], b[2]), subtle.ConstantTimeCompare(a, b),
			subtle.ConstantTimeEq(int32(v), 1), subtle.ConstantTimeLessOrEq(1, v), subtle.ConstantTimeSelect(v, 2, 3))
	}
	dst := make([]byte, len(a))
	n := subtle.XORBytes(dst, a, []byte{8, 16})
	fmt.Println(n, dst)
}

func armor(message []byte) {
	block := &pem.Block{Type: "MESSAGE", Headers: map[string]string{"Format": "text"}, Bytes: message}
	var buf bytes.Buffer
	must(pem.Encode(&buf, block))
	encoded := pem.EncodeToMemory(block)
	decoded, rest := pem.Decode(append(encoded, "tail"...))
	fmt.Println(bytes.Equal(buf.Bytes(), encoded), decoded.Type, decoded.Headers["Format"], string(decoded.Bytes), string(rest))
}

func main() {
	message := []byte("message")
	hashes(message)
	derive(message)
	checks()
	armor(message)
	n, err := rand.Int(rand.Reader, big.NewInt(17))
	must(err)
	p, err := rand.Prime(rand.Reader, 64)
	must(err)
	fmt.Println(n.Sign() >= 0 && n.Int64() < 17, p.BitLen(), p.ProbablyPrime(10), len(rand.Text()))
}
