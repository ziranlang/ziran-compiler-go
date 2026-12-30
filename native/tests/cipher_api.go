// Check the installed Go cipher implementations on identical test inputs.
package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"fmt"
	"io"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func stream(enc, dec cipher.Stream, message []byte) {
	var buf bytes.Buffer
	w := cipher.StreamWriter{S: enc, W: &buf}
	for _, part := range [][]byte{message[:7], message[7:]} {
		n, err := w.Write(part)
		must(err)
		fmt.Println(n)
	}
	must(w.Close())
	fmt.Printf("%x\n", buf.Bytes())
	r := cipher.StreamReader{S: dec, R: &buf}
	out := make([]byte, len(message)+1)
	n, err := r.Read(out[:11])
	must(err)
	m, err := r.Read(out[n:])
	must(err)
	_, err = r.Read(out[n+m:])
	fmt.Println(n, m, bytes.Equal(out[:n+m], message), err == io.EOF)
}

func authenticated(a cipher.AEAD, err error) {
	must(err)
	msg, header := []byte("sample message"), []byte("header")
	nonce := bytes.Repeat([]byte{byte(a.Overhead())}, a.NonceSize())
	sealed := a.Seal(nil, nonce, msg, header)
	opened, err := a.Open(nil, nonce, sealed, header)
	must(err)
	fmt.Println(a.NonceSize(), a.Overhead(), len(sealed), bytes.Equal(opened, msg))
	if len(nonce) > 0 {
		fmt.Printf("%x\n", sealed)
	}
	_, err = a.Open(nil, nonce, sealed, []byte("wrong"))
	fmt.Println(err != nil)
}

func main() {
	block, err := aes.NewCipher(make([]byte, 16))
	must(err)
	iv := make([]byte, block.BlockSize())
	message := bytes.Repeat([]byte("12345678"), 4)
	buf := make([]byte, len(message))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(buf, message)
	fmt.Printf("%x\n", buf)
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(buf, buf)
	fmt.Println(bytes.Equal(buf, message))
	stream(cipher.NewCTR(block, iv), cipher.NewCTR(block, iv), message)
	stream(cipher.NewOFB(block, iv), cipher.NewOFB(block, iv), message)
	stream(cipher.NewCFBEncrypter(block, iv), cipher.NewCFBDecrypter(block, iv), message)
	authenticated(cipher.NewGCM(block))
	authenticated(cipher.NewGCMWithNonceSize(block, 16))
	authenticated(cipher.NewGCMWithTagSize(block, 12))
	authenticated(cipher.NewGCMWithRandomNonce(block))
}
