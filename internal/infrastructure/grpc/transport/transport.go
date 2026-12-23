package transport

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"path/filepath"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

type Transport struct {
	certificate tls.Certificate
	ca          *x509.CertPool
}

func Load(dir string) (Transport, error) {
	if dir == "" {
		return Transport{}, nil
	}

	pem, err := os.ReadFile(filepath.Join(dir, "ca.crt"))
	if err != nil {
		return Transport{}, fmt.Errorf("read gRPC CA: %w", err)
	}
	ca := x509.NewCertPool()
	if !ca.AppendCertsFromPEM(pem) {
		return Transport{}, fmt.Errorf("invalid gRPC CA certificate in %q", dir)
	}
	certificate, err := tls.LoadX509KeyPair(filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"))
	if err != nil {
		return Transport{}, fmt.Errorf("load gRPC certificate and key: %w", err)
	}
	return Transport{certificate: certificate, ca: ca}, nil
}

func (t Transport) Client(serverName string) grpc.DialOption {
	if t.ca == nil {
		return grpc.WithTransportCredentials(insecure.NewCredentials())
	}
	return grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{t.certificate},
		RootCAs:      t.ca,
		ServerName:   serverName,
	}))
}

func (t Transport) Server(allowedClients ...string) grpc.ServerOption {
	if t.ca == nil {
		return grpc.EmptyServerOption{}
	}
	return grpc.Creds(credentials.NewTLS(&tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{t.certificate},
		ClientCAs:    t.ca,
		ClientAuth:   tls.RequireAndVerifyClientCert,
		VerifyConnection: func(state tls.ConnectionState) error {
			for _, name := range allowedClients {
				if state.PeerCertificates[0].VerifyHostname(name) == nil {
					return nil
				}
			}
			return fmt.Errorf("gRPC client certificate is not allowed for this service")
		},
	}))
}
