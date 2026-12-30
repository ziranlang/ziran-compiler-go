// Exercise the installed Go RSA implementation with a fresh in-memory key.
// Compare success, key identity, recovered data and signature verification.
package main

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"fmt"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	must(err)
	must(key.Validate())
	key.Precompute()
	pub := key.Public().(*rsa.PublicKey)
	private, err := x509.ParsePKCS1PrivateKey(x509.MarshalPKCS1PrivateKey(key))
	must(err)
	public, err := x509.ParsePKCS1PublicKey(x509.MarshalPKCS1PublicKey(pub))
	must(err)
	fmt.Println(key.Equal(private), pub.Equal(public), public.Size())
	_, err = rsa.GenerateMultiPrimeKey(rand.Reader, 1, 2048)
	fmt.Println(err)

	msg := []byte("signed test record")
	digest := sha256.Sum256(msg)
	other := sha256.Sum256([]byte("other record"))
	opts := &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA256}
	pss, err := rsa.SignPSS(rand.Reader, private, opts.HashFunc(), digest[:], opts)
	must(err)
	must(rsa.VerifyPSS(pub, crypto.SHA256, digest[:], pss, opts))
	fmt.Println(len(pss), rsa.VerifyPSS(pub, crypto.SHA256, other[:], pss, opts) == rsa.ErrVerification)
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	must(err)
	must(rsa.VerifyPKCS1v15(public, crypto.SHA256, digest[:], sig))
	signed, err := private.Sign(rand.Reader, digest[:], crypto.SHA256)
	must(err)
	fmt.Println(bytes.Equal(signed, sig), rsa.VerifyPKCS1v15(public, crypto.SHA256, other[:], sig) == rsa.ErrVerification)

	label := []byte("record")
	oaep := &rsa.OAEPOptions{Hash: crypto.SHA256, Label: label}
	encrypted, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, public, msg, label)
	must(err)
	plain, err := key.Decrypt(rand.Reader, encrypted, oaep)
	must(err)
	fmt.Println(bytes.Equal(plain, msg))
	encrypted, err = rsa.EncryptOAEPWithOptions(rand.Reader, pub, msg, oaep)
	must(err)
	plain, err = rsa.DecryptOAEP(sha256.New(), rand.Reader, private, encrypted, label)
	must(err)
	fmt.Println(bytes.Equal(plain, msg))

	// Interoperate with Go's legacy PKCS #1 v1.5 session key APIs.
	session := make([]byte, 32)
	_, err = rand.Read(session)
	must(err)
	wrapped, err := rsa.EncryptPKCS1v15(rand.Reader, pub, session)
	must(err)
	recovered, err := rsa.DecryptPKCS1v15(rand.Reader, private, wrapped)
	must(err)
	dest := make([]byte, len(session))
	_, err = rand.Read(dest)
	must(err)
	must(rsa.DecryptPKCS1v15SessionKey(rand.Reader, key, wrapped, dest))
	fmt.Println(bytes.Equal(session, recovered), bytes.Equal(dest, session))
}
