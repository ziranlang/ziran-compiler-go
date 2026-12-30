// Exercise Go's certificate APIs with ephemeral keys and an isolated trust pool.
// Compare the verified identities and errors across runs, never the random keys.
package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func identifiers() {
	usage := x509.ExtKeyUsageServerAuth
	oid := usage.OID()
	fmt.Println(usage.String(), oid.String(), x509.KeyUsageDigitalSignature.String())
	ids := asn1.ObjectIdentifier{1, 3, 6, 1, 5, 5, 7, 3, 1}
	a, err := x509.OIDFromASN1OID(ids)
	must(err)
	b, err := x509.OIDFromInts([]uint64{1, 3, 6, 1, 5, 5, 7, 3, 1})
	must(err)
	fmt.Println(a.Equal(oid), b.EqualASN1OID(ids))
	for _, src := range []string{oid.String(), "2.999.18446744073709551616.7", "1.40.3", "1..3"} {
		id, err := x509.ParseOID(src)
		if err != nil {
			fmt.Println(src, err)
			continue
		}
		text, err := id.MarshalText()
		must(err)
		bin, err := id.MarshalBinary()
		must(err)
		full, err := id.AppendText([]byte("oid="))
		must(err)
		packet, err := id.AppendBinary([]byte{1})
		must(err)
		var x, y x509.OID
		must(x.UnmarshalText(text))
		must(y.UnmarshalBinary(bin))
		fmt.Println(string(full), bytes.Equal(bin, packet[1:]), x.Equal(id), y.Equal(x))
	}
}

// Compare Go's rejection of nil roots. No replacement roots are installed.
func rejectNilRoots() {
	defer func() {
		if v := recover(); v != "roots must be non-nil" {
			panic("expected nil roots rejection")
		}
	}()
	x509.SetFallbackRoots(nil)
}

func roots(ca, leaf *x509.Certificate, now time.Time) {
	rejectNilRoots()
	// Override both system paths only in this process. An empty directory
	// used as the bundle file must first surface a real read error.
	dir, err := os.MkdirTemp("", "go-x509-")
	must(err)
	defer os.RemoveAll(dir)
	must(os.Setenv("SSL_CERT_FILE", dir))
	must(os.Setenv("SSL_CERT_DIR", dir))
	_, err = leaf.Verify(x509.VerifyOptions{CurrentTime: now})
	var missing x509.SystemRootsError
	if !errors.As(err, &missing) {
		panic("expected system root error")
	}
	cause := missing.Unwrap()
	fmt.Println(cause != nil && strings.Contains(missing.Error(), cause.Error()))
	file := filepath.Join(dir, "ca.pem")
	must(os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Raw}), 0600))
	must(os.Setenv("SSL_CERT_FILE", file))
	pool, err := x509.SystemCertPool()
	must(err)
	chains, err := leaf.Verify(x509.VerifyOptions{Roots: pool, CurrentTime: now})
	must(err)
	fmt.Println(len(pool.Subjects()), chains[0][1].Equal(ca))
}

func encodings() {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	must(err)
	der, err := x509.MarshalECPrivateKey(key)
	must(err)
	parsed, err := x509.ParseECPrivateKey(der)
	must(err)
	fmt.Println(parsed.Equal(key))
	// Exercise legacy PEM compatibility on a public record only.
	public, err := x509.MarshalPKIXPublicKey(key.Public())
	must(err)
	password := make([]byte, 32)
	_, err = rand.Read(password)
	must(err)
	block, err := x509.EncryptPEMBlock(rand.Reader, "PUBLIC KEY", public, password, x509.PEMCipherAES256)
	must(err)
	plain, err := x509.DecryptPEMBlock(block, password)
	must(err)
	fmt.Println(x509.IsEncryptedPEMBlock(block), bytes.Equal(public, plain))
}

func main() {
	encodings()
	identifiers()
	pub, signer, err := ed25519.GenerateKey(rand.Reader)
	must(err)
	der, err := x509.MarshalPKCS8PrivateKey(signer)
	must(err)
	priv, err := x509.ParsePKCS8PrivateKey(der)
	must(err)
	der, err = x509.MarshalPKIXPublicKey(pub)
	must(err)
	parsed, err := x509.ParsePKIXPublicKey(der)
	must(err)
	fmt.Println(signer.Equal(priv), pub.Equal(parsed))
	now := time.Unix(1700000000, 0).UTC()
	root := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Local test CA"},
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
	}
	caBytes, err := x509.CreateCertificate(rand.Reader, root, root, pub, signer)
	must(err)
	ca, err := x509.ParseCertificate(caBytes)
	must(err)
	user, key, err := ed25519.GenerateKey(rand.Reader)
	must(err)
	request := &x509.CertificateRequest{Subject: pkix.Name{CommonName: "localhost"}, DNSNames: []string{"localhost"}}
	csrBytes, err := x509.CreateCertificateRequest(rand.Reader, request, key)
	must(err)
	csr, err := x509.ParseCertificateRequest(csrBytes)
	must(err)
	must(csr.CheckSignature())
	fmt.Println(user.Equal(csr.PublicKey), csr.Subject.CommonName)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: csr.Subject, DNSNames: csr.DNSNames,
		NotBefore: root.NotBefore, NotAfter: root.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	leafBytes, err := x509.CreateCertificate(rand.Reader, tmpl, ca, csr.PublicKey, signer)
	must(err)
	list, err := x509.ParseCertificates(append(leafBytes, caBytes...))
	must(err)
	leaf := list[0]
	fmt.Println(len(list), list[1].Equal(ca), leaf.PublicKeyAlgorithm.String(), leaf.SignatureAlgorithm.String())
	must(leaf.CheckSignatureFrom(ca))
	var constraint x509.ConstraintViolationError
	if !errors.As(leaf.CheckSignatureFrom(leaf), &constraint) {
		panic("non-CA issuer")
	}
	fmt.Println(constraint.Error())
	var insecure x509.InsecureAlgorithmError
	if !errors.As(ca.CheckSignature(x509.MD5WithRSA, leaf.RawTBSCertificate, leaf.Signature), &insecure) {
		panic("insecure signature algorithm")
	}
	fmt.Println(insecure.Error())
	must(ca.CheckSignature(leaf.SignatureAlgorithm, leaf.RawTBSCertificate, leaf.Signature))
	must(leaf.VerifyHostname("localhost"))
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	copied := pool.Clone()
	fromPEM := x509.NewCertPool()
	ok := fromPEM.AppendCertsFromPEM(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caBytes}))
	fmt.Println(ok, len(fromPEM.Subjects()), copied.Equal(pool), fromPEM.Equal(pool))
	opts := x509.VerifyOptions{DNSName: "localhost", Roots: pool, CurrentTime: now}
	chains, err := leaf.Verify(opts)
	must(err)
	fmt.Println(len(chains), len(chains[0]), chains[0][1].Equal(ca))
	tmpl.ExtraExtensions = []pkix.Extension{{Id: asn1.ObjectIdentifier{1, 2, 3, 4}, Critical: true, Value: []byte{5, 0}}}
	criticalBytes, err := x509.CreateCertificate(rand.Reader, tmpl, ca, csr.PublicKey, signer)
	must(err)
	critical, err := x509.ParseCertificate(criticalBytes)
	must(err)
	_, err = critical.Verify(opts)
	var unhandled x509.UnhandledCriticalExtension
	if !errors.As(err, &unhandled) {
		panic("unknown critical extension")
	}
	fmt.Println(unhandled.Error())
	var mismatch x509.HostnameError
	if !errors.As(leaf.VerifyHostname("other.localhost"), &mismatch) {
		panic("hostname accepted")
	}
	fmt.Println(mismatch.Error())
	opts.CurrentTime = now.Add(2 * time.Hour)
	_, err = leaf.Verify(opts)
	var expired x509.CertificateInvalidError
	if !errors.As(err, &expired) || expired.Reason != x509.Expired {
		panic("expiry")
	}
	fmt.Println(expired.Error())
	opts.CurrentTime, opts.Roots = now, x509.NewCertPool()
	_, err = leaf.Verify(opts)
	var untrusted x509.UnknownAuthorityError
	if !errors.As(err, &untrusted) {
		panic("untrusted issuer")
	}
	fmt.Println(untrusted.Error())
	opts.Roots.AddCertWithConstraint(ca, func(chain []*x509.Certificate) error { return errors.New("untrusted test name") })
	_, err = leaf.Verify(opts)
	fmt.Println(err != nil)
	revocations := &x509.RevocationList{Number: big.NewInt(1), ThisUpdate: now, NextUpdate: root.NotAfter,
		RevokedCertificateEntries: []x509.RevocationListEntry{{SerialNumber: leaf.SerialNumber, RevocationTime: now}}}
	raw, err := x509.CreateRevocationList(rand.Reader, revocations, ca, signer)
	must(err)
	crl, err := x509.ParseRevocationList(raw)
	must(err)
	must(crl.CheckSignatureFrom(ca))
	fmt.Println(crl.RevokedCertificateEntries[0].SerialNumber.String())

	// Read each encoding through the other generation of the CRL API.
	legacy, err := x509.ParseDERCRL(raw)
	must(err)
	must(ca.CheckCRLSignature(legacy))
	encoded, err := ca.CreateCRL(rand.Reader, signer, legacy.TBSCertList.RevokedCertificates, now, root.NotAfter)
	must(err)
	decoded, err := x509.ParseCRL(pem.EncodeToMemory(&pem.Block{Type: "X509 CRL", Bytes: encoded}))
	must(err)
	must(ca.CheckCRLSignature(decoded))
	modern, err := x509.ParseRevocationList(encoded)
	must(err)
	must(modern.CheckSignatureFrom(ca))
	fmt.Println(modern.RevokedCertificateEntries[0].SerialNumber.Cmp(leaf.SerialNumber))
	roots(ca, leaf, now)
}
