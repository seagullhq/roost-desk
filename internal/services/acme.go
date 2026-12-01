package services

import (
	"context"
	"crypto"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/go-acme/lego/v5/acme"
	"github.com/go-acme/lego/v5/certcrypto"
	"github.com/go-acme/lego/v5/certificate"
	"github.com/go-acme/lego/v5/lego"
	"github.com/go-acme/lego/v5/providers/dns/cloudflare"
	"github.com/go-acme/lego/v5/registration"
)

// The only certificates the panel asks for itself: those validated through the DNS.

// acmeAccount is an account of the certificate authority, kept in a file.
type acmeAccount struct {
	Email        string                `json:"email"`
	Key          []byte                `json:"key"` // PKCS #8
	Registration *acme.ExtendedAccount `json:"registration"`

	signer crypto.Signer
}

func (a *acmeAccount) GetEmail() string                       { return a.Email }
func (a *acmeAccount) GetRegistration() *acme.ExtendedAccount { return a.Registration }
func (a *acmeAccount) GetPrivateKey() crypto.Signer           { return a.signer }

// loadAccount reads the account of an authority and email; a missing one gets a new key
// and no registration.
func loadAccount(file, email string) (*acmeAccount, error) {
	b, err := readOptional(file)
	if err != nil {
		return nil, err
	}
	if b == nil {
		key, err := certcrypto.GeneratePrivateKey(certcrypto.EC256)
		if err != nil {
			return nil, err
		}
		encoded, err := x509.MarshalPKCS8PrivateKey(key)
		return &acmeAccount{Email: email, Key: encoded, signer: key}, err
	}
	a := &acmeAccount{}
	if err := json.Unmarshal(b, a); err != nil {
		return nil, fmt.Errorf("account of the certificate authority: %w", err)
	}
	key, err := x509.ParsePKCS8PrivateKey(a.Key)
	if err != nil {
		return nil, fmt.Errorf("account of the certificate authority: %w", err)
	}
	var ok bool
	if a.signer, ok = key.(crypto.Signer); !ok {
		return nil, errors.New("account of the certificate authority: unsupported key")
	}
	return a, nil
}

func (a *acmeAccount) save(file string) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return replaceFile(file, b, 0o600)
}

// obtainDNS asks for a certificate, proving the ownership of the names with records
// created at Cloudflare. Staging and each email have an account of their own.
func (m *Manager) obtainDNS(ctx context.Context, settings certificateSettings, token string, names []string) (chain, key []byte, err error) {
	directory := lego.DirectoryURLLetsEncrypt
	if settings.Staging {
		directory = stagingCA
	}
	accounts := filepath.Join(m.panelCertDir, "acme")
	if err := errors.Join(traversableDir(m.panelCertDir), os.MkdirAll(accounts, 0o700)); err != nil {
		return nil, nil, err
	}
	sum := sha256.Sum256([]byte(directory + "\n" + settings.Email))
	file := filepath.Join(accounts, hex.EncodeToString(sum[:8])+".json")
	account, err := loadAccount(file, settings.Email)
	if err != nil {
		return nil, nil, err
	}
	config := lego.NewConfig(account)
	config.CADirURL = directory
	client, err := lego.NewClient(config)
	if err != nil {
		return nil, nil, err
	}
	options := cloudflare.NewDefaultConfig()
	options.AuthToken = token
	provider, err := cloudflare.NewDNSProviderConfig(options)
	if err != nil {
		return nil, nil, err
	}
	if err := client.Challenge.SetDNS01Provider(provider); err != nil {
		return nil, nil, err
	}
	if account.Registration == nil {
		if account.Registration, err = client.Registration.Register(ctx, registration.RegisterOptions{TermsOfServiceAgreed: true}); err != nil {
			return nil, nil, fmt.Errorf("account registration: %w", err)
		}
		if err := account.save(file); err != nil {
			return nil, nil, err
		}
	}
	out, err := client.Certificate.Obtain(ctx, certificate.ObtainRequest{Domains: names, Bundle: true, KeyType: certcrypto.EC256})
	if err != nil {
		return nil, nil, err
	}
	return out.Certificate, out.PrivateKey, nil
}
