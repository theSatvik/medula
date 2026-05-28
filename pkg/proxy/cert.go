package proxy

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

func certDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "medula")
}

func caCertPath() string { return filepath.Join(certDir(), "medula-ca.pem") }
func caKeyPath() string  { return filepath.Join(certDir(), "medula-ca-key.pem") }

func loadOrCreateCA() (*tls.Certificate, error) {
	caCert, err := tls.LoadX509KeyPair(caCertPath(), caKeyPath())
	if err == nil {
		return &caCert, nil
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("generate CA key: %w", err)
	}

	serial, err := newSerial()
	if err != nil {
		return nil, fmt.Errorf("generate CA serial: %w", err)
	}
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "Medula MITM CA",
			Organization: []string{"Medula"},
		},
		NotBefore:             time.Now().Add(-24 * time.Hour),
		NotAfter:              time.Now().Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            0,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, fmt.Errorf("create CA cert: %w", err)
	}

	if err := os.MkdirAll(certDir(), 0755); err != nil {
		return nil, fmt.Errorf("create cert directory: %w", err)
	}

	certPEM, err := encodePEM(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	if err != nil {
		return nil, fmt.Errorf("encode CA cert: %w", err)
	}
	if err := os.WriteFile(caCertPath(), certPEM, 0644); err != nil {
		return nil, fmt.Errorf("write CA cert: %w", err)
	}

	privBytes, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("marshal CA key: %w", err)
	}
	keyPEM, err := encodePEM(&pem.Block{Type: "PRIVATE KEY", Bytes: privBytes})
	if err != nil {
		return nil, fmt.Errorf("encode CA key: %w", err)
	}
	if err := os.WriteFile(caKeyPath(), keyPEM, 0600); err != nil {
		return nil, fmt.Errorf("write CA key: %w", err)
	}

	caCert = tls.Certificate{
		Certificate: [][]byte{certDER},
		PrivateKey:  key,
	}
	return &caCert, nil
}

func generateHostCert(ca *tls.Certificate, host string) (*tls.Certificate, error) {
	caCert, err := x509.ParseCertificate(ca.Certificate[0])
	if err != nil {
		return nil, fmt.Errorf("parse CA cert: %w", err)
	}

	caKey, ok := ca.PrivateKey.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("CA key is not RSA")
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("generate host key: %w", err)
	}

	hostname := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		hostname = h
	}

	serial, err := newSerial()
	if err != nil {
		return nil, fmt.Errorf("generate host serial: %w", err)
	}
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   hostname,
			Organization: []string{"Medula MITM"},
		},
		NotBefore: time.Now().Add(-1 * time.Hour),
		NotAfter:  time.Now().Add(24 * time.Hour),
		KeyUsage:  x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{
			x509.ExtKeyUsageServerAuth,
		},
		DNSNames: []string{hostname},
	}

	certDER, err := x509.CreateCertificate(rand.Reader, template, caCert, &key.PublicKey, caKey)
	if err != nil {
		return nil, fmt.Errorf("sign host cert: %w", err)
	}

	return &tls.Certificate{
		Certificate: [][]byte{certDER, ca.Certificate[0]},
		PrivateKey:  key,
	}, nil
}

func newSerial() (*big.Int, error) {
	return rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
}

func encodePEM(block *pem.Block) ([]byte, error) {
	var buf bytes.Buffer
	if err := pem.Encode(&buf, block); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func CACertPath() string {
	return caCertPath()
}

func EnsureCA() error {
	_, err := loadOrCreateCA()
	return err
}

// CACertHash returns a short hash of the CA cert for display.
func CACertHash() string {
	data, err := os.ReadFile(caCertPath())
	if err != nil {
		return ""
	}
	h := sha256.Sum256(data)
	return fmt.Sprintf("%x", h[:8])
}
