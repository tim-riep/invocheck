package blob

import (
	"fmt"
	"path/filepath"

	"github.com/tim-riep/invocheck/server/config"
)

// Open opens the providers of the configuration. An fs provider without a
// root uses dataDir/archive.
func Open(c config.Blob, dataDir string) (*Registry, error) {
	stores := map[string]Store{}
	fail := func(err error) (*Registry, error) {
		for _, s := range stores {
			s.Close()
		}
		return nil, err
	}
	for name, p := range c.Providers {
		switch p.Type {
		case "fs":
			root := p.Root
			if root == "" {
				root = filepath.Join(dataDir, "archive")
			}
			s, err := NewFS(root)
			if err != nil {
				return fail(fmt.Errorf("blob.providers.%s: %w", name, err))
			}
			stores[name] = s
		case "sftp":
			s, err := openSFTP(p)
			if err != nil {
				return fail(fmt.Errorf("blob.providers.%s: %w", name, err))
			}
			stores[name] = s
		case "s3":
			s, err := openS3(p)
			if err != nil {
				return fail(fmt.Errorf("blob.providers.%s: %w", name, err))
			}
			stores[name] = s
		default:
			return fail(fmt.Errorf("blob.providers.%s: unknown type %q", name, p.Type))
		}
	}
	r, err := NewRegistry(stores, c.Default)
	if err != nil {
		return fail(err)
	}
	return r, nil
}

func openSFTP(p config.BlobProvider) (*SFTP, error) {
	password, err := config.Secret(p.Password, p.PasswordFile)
	if err != nil {
		return nil, fmt.Errorf("password: %w", err)
	}
	key, err := config.Secret(p.Key, p.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("key: %w", err)
	}
	var keyBytes []byte
	if key != "" {
		keyBytes = []byte(key + "\n")
	}
	return NewSFTP(SFTPOptions{Addr: p.Host, User: p.User, Password: password, Key: keyBytes,
		HostKey: p.HostKey, Root: p.Root, Timeout: p.Timeout.D()})
}

func openS3(p config.BlobProvider) (*S3, error) {
	access, err := config.Secret(p.AccessKey, p.AccessKeyFile)
	if err != nil {
		return nil, fmt.Errorf("access_key: %w", err)
	}
	secret, err := config.Secret(p.SecretKey, p.SecretKeyFile)
	if err != nil {
		return nil, fmt.Errorf("secret_key: %w", err)
	}
	secure := p.Secure == nil || *p.Secure
	return NewS3(S3Options{Endpoint: p.Endpoint, Region: p.Region, Bucket: p.Bucket, AccessKey: access, SecretKey: secret,
		Prefix: p.Prefix, PathStyle: p.PathStyle, Secure: secure, Timeout: p.Timeout.D()})
}
