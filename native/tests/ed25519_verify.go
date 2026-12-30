package main

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
)

// Exercise single-use, repeated and replaced public keys. Check the RFC 8032
// empty-message vector separately from the cross-compiler comparisons.
func main() {
	seed, err := hex.DecodeString("9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60")
	if err != nil {
		panic(err)
	}
	key := ed25519.NewKeyFromSeed(seed)
	pub := key.Public().(ed25519.PublicKey)
	checkKeys(seed, key, pub)
	checkOptions(key, pub)
	sig := ed25519.Sign(key, nil)
	if hex.EncodeToString(sig) != "e5564300c360ac729086e2cc806e828a84877f1eb8e5d974d873e065224901555fb8821590a33bacc61e39701cf9b46bd25bf5f0595bbe24655141438e7a100b" {
		panic("vector")
	}
	for range 3 {
		if !ed25519.Verify(pub, nil, sig) {
			panic("empty message")
		}
	}
	digest := sha256.New()
	for _, i := range []byte{1, 2, 3, 1, 4, 5} {
		s := sha256.Sum256([]byte{i})
		k := ed25519.NewKeyFromSeed(s[:])
		p := k.Public().(ed25519.PublicKey)
		for j := 0; j < 12; j++ {
			m := make([]byte, 1+j*j*3)
			m[0] = byte(j)
			signature := ed25519.Sign(k, m)
			digest.Write(signature)
			if !ed25519.Verify(p, m, signature) {
				panic("valid signature rejected")
			}
			m[0]++
			if ed25519.Verify(p, m, signature) {
				panic("wrong message accepted")
			}
			m[0]--
			signature[j%32] ^= 1
			if ed25519.Verify(p, m, signature) {
				panic("wrong signature accepted")
			}
			signature[j%32] ^= 1
			if ed25519.Verify(p, m, signature[:63]) {
				panic("short signature accepted")
			}
		}
		copy(pub, p)
		if ed25519.Verify(pub, nil, sig) {
			panic("wrong public key accepted")
		}
	}
	fmt.Println(hex.EncodeToString(digest.Sum(nil)))
}

func checkKeys(seed []byte, key ed25519.PrivateKey, pub ed25519.PublicKey) {
	p, k, err := ed25519.GenerateKey(bytes.NewReader(seed))
	if err != nil || !k.Equal(key) || !p.Equal(pub) || k.Equal(p) || p.Equal(k) {
		panic("key derivation or equality")
	}
	if _, _, err := ed25519.GenerateKey(bytes.NewReader(seed[:len(seed)-1])); err == nil {
		panic("short key input")
	}
	// Neither exported byte slice may alias the private key.
	exported := k.Seed()
	if !bytes.Equal(exported, seed) {
		panic("seed")
	}
	exported[0] ^= 1
	k.Public().(ed25519.PublicKey)[0] ^= 1
	if !k.Equal(key) || !k.Public().(ed25519.PublicKey).Equal(pub) {
		panic("shared private key storage")
	}
	generated, private, err := ed25519.GenerateKey(nil)
	if err != nil || !generated.Equal(private.Public()) || !private.Equal(ed25519.NewKeyFromSeed(private.Seed())) {
		panic("generated key round trip")
	}
}

func checkOptions(key ed25519.PrivateKey, pub ed25519.PublicKey) {
	message := []byte{0, 1, 0xff, 0, 2}
	digest := sha512.Sum512(message)
	for _, opts := range []*ed25519.Options{{}, {Context: "test"}, {Hash: crypto.SHA512}, {Hash: crypto.SHA512, Context: "test"}} {
		data := message
		if opts.HashFunc() == crypto.SHA512 {
			data = digest[:]
		}
		sig, err := key.Sign(nil, data, opts)
		if err != nil || ed25519.VerifyWithOptions(pub, data, sig, opts) != nil {
			panic("signature with options")
		}
		// Compare deterministic signatures byte-for-byte with stock Go.
		fmt.Println(hex.EncodeToString(sig))
		other := *opts
		other.Context += "!"
		if ed25519.VerifyWithOptions(pub, data, sig, &other) == nil {
			panic("context mismatch")
		}
	}
	for _, bad := range []*ed25519.Options{{Hash: crypto.SHA256}, {Hash: crypto.SHA512}, {Context: string(make([]byte, 256))}} {
		if _, err := key.Sign(nil, message, bad); err == nil {
			panic("invalid signing options")
		}
		if ed25519.VerifyWithOptions(pub, message, ed25519.Sign(key, message), bad) == nil {
			panic("invalid verification options")
		}
	}
}
