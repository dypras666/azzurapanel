package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"path/filepath"
	"time"
)

// sertifikat dibuat sendiri sekali, lalu dipakai terus. Browser akan memberi peringatan karena tidak
// ditandatangani lembaga resmi, tetapi lalu lintasnya tetap terenkripsi.
func sertifikat(folder, host string) (tls.Certificate, error) {
	fc, fk := filepath.Join(folder, "tls.crt"), filepath.Join(folder, "tls.key")
	if c, err := tls.LoadX509KeyPair(fc, fk); err == nil {
		if x, err := x509.ParseCertificate(c.Certificate[0]); err == nil && time.Until(x.NotAfter) > 30*24*time.Hour && !time.Now().Before(x.NotBefore) {
			return c, nil
		}
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	kini := time.Now()
	t := &x509.Certificate{
		SerialNumber: new(big.Int).SetBytes(acak(16)),
		Subject:      pkix.Name{CommonName: "AzzuraPanel " + host},
		NotBefore:    kini.Add(-48 * time.Hour), NotAfter: kini.AddDate(2, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true,
		DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
	}
	if polaHost.MatchString(host) {
		t.DNSNames = append(t.DNSNames, host, host+".local")
	}
	al, _ := net.InterfaceAddrs()
	for _, a := range al {
		if ip, ok := a.(*net.IPNet); ok && ip.IP.IsPrivate() {
			t.IPAddresses = append(t.IPAddresses, ip.IP)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, t, t, &k.PublicKey, k)
	if err != nil {
		return tls.Certificate{}, err
	}
	kb, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		return tls.Certificate{}, err
	}
	pc, pk := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb})
	if err := errorPertama(tulisUtuh(fk, pk), tulisUtuh(fc, pc)); err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(pc, pk)
}
