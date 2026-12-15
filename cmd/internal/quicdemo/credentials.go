// Package quicdemo contains credential flags shared by the QUIC examples.
package quicdemo

import (
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"os"
)

type Credentials struct {
	ca, cert, key string
}

func CredentialFlags(role string) *Credentials {
	var c Credentials
	flag.StringVar(&c.ca, "ca", "certs/ca.crt", "trusted peer CA bundle (PEM)")
	flag.StringVar(&c.cert, "cert", "certs/"+role+".crt", "local certificate chain (PEM)")
	flag.StringVar(&c.key, "key", "certs/"+role+".key", "local private key (PEM)")
	return &c
}

func (c *Credentials) Load() (tls.Certificate, *x509.CertPool, error) {
	cert, err := tls.LoadX509KeyPair(c.cert, c.key)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	pem, err := os.ReadFile(c.ca)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return tls.Certificate{}, nil, fmt.Errorf("no CA certificate in %s", c.ca)
	}
	return cert, roots, nil
}
