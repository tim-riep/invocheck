package blob

import (
	"fmt"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/tim-riep/invocheck/server/config"
)

// Open opens the providers of the configuration. An fs provider without a
// root uses dataDir/archive. Names of one place (fs providers of the same
// directory, sftp providers of the same server, login and directory, s3
// providers of the same endpoint, bucket and prefix) share one provider,
// the first by name: the retention lists each provider once, so the
// objects of one place under two names (a provider renamed with the old
// name kept, or two fs providers without a root) are neither counted
// twice nor taken for second copies of themselves and deleted (AK1).
func Open(c config.Blob, dataDir string) (*Registry, error) {
	stores := map[string]Store{}
	var opened []Store
	fail := func(err error) (*Registry, error) {
		for _, s := range opened {
			s.Close()
		}
		return nil, err
	}
	names := make([]string, 0, len(c.Providers))
	for name := range c.Providers {
		names = append(names, name)
	}
	sort.Strings(names)
	byPlace := map[string]Store{}
	type fsRoot struct {
		fi os.FileInfo
		s  *FS
	}
	var roots []fsRoot
	for _, name := range names {
		p := c.Providers[name]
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
			fi, err := os.Stat(root)
			if err != nil {
				s.Close()
				return fail(fmt.Errorf("blob.providers.%s: %w", name, err))
			}
			if i := slices.IndexFunc(roots, func(r fsRoot) bool { return os.SameFile(r.fi, fi) }); i >= 0 {
				s.Close()
				stores[name] = roots[i].s
				continue
			}
			roots = append(roots, fsRoot{fi, s})
			opened = append(opened, s)
			stores[name] = s
		case "sftp", "s3":
			place := sftpPlace(p)
			if p.Type == "s3" {
				place = s3Place(p)
			}
			// Every name is opened, neither dialling nor sending
			// anything, so a missing secret of a second name is refused
			// too; the one of a known place is closed again.
			var s Store
			var err error
			if p.Type == "sftp" {
				s, err = openSFTP(p)
			} else {
				s, err = openS3(p)
			}
			if err != nil {
				return fail(fmt.Errorf("blob.providers.%s: %w", name, err))
			}
			if first, ok := byPlace[place]; ok {
				s.Close()
				stores[name] = first
				continue
			}
			byPlace[place] = s
			opened = append(opened, s)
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

// sftpPlace names the directory of an sftp provider: server, login and
// directory. The login is part of it also for an absolute directory: an
// SFTP server commonly confines each login to a directory of its own
// (OpenSSH's ChrootDirectory), where "/archive" of one login is not
// "/archive" of another (AL1).
func sftpPlace(p config.BlobProvider) string {
	addr := strings.ToLower(p.Host)
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(addr, "22")
	}
	root := path.Clean("/" + strings.TrimPrefix(p.Root, "/"))
	if !strings.HasPrefix(p.Root, "/") {
		root = "~" + root
	}
	return "sftp\x00" + addr + "\x00" + p.User + "\x00" + root
}

// s3Place names the objects of an s3 provider: endpoint, bucket and
// prefix.
func s3Place(p config.BlobProvider) string {
	return "s3\x00" + strings.ToLower(p.Endpoint) + "\x00" + p.Bucket + "\x00" + strings.Trim(p.Prefix, "/")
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
