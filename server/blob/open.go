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
	r.overlaps, r.shadows = overlaps(c, dataDir, stores, names)
	return r, nil
}

// overlaps finds the providers of the configuration whose places are one
// inside the other: a directory below another's root, a prefix below
// another's in the same bucket. The outer one lists the inner one's
// objects below the slug that is the name of the inner directory: they
// are counted twice, and deleting the tenant of that slug deletes them
// all, of every tenant (AL3). Each provider is named by its first name.
// The second result maps that slug to the inner providers (AM2).
func overlaps(c config.Blob, dataDir string, stores map[string]Store, names []string) ([]string, map[string][]string) {
	type place struct{ name, base, dir string }
	var ps []place
	seen := map[Store]bool{}
	for _, name := range names {
		// One name of each provider: the first.
		if seen[stores[name]] {
			continue
		}
		seen[stores[name]] = true
		base, dir, ok := placeOf(c.Providers[name], filepath.Join(dataDir, "archive"))
		if !ok {
			continue
		}
		ps = append(ps, place{name, base, dir})
	}
	inside := func(dir, outer string) bool {
		return dir != outer && strings.HasPrefix(dir, strings.TrimSuffix(outer, "/")+"/")
	}
	var out []string
	shadows := map[string][]string{}
	for _, a := range ps {
		for _, b := range ps {
			if a.base == b.base && inside(b.dir, a.dir) {
				out = append(out, fmt.Sprintf("the place of blob provider %q is inside the one of %q", b.name, a.name))
				rel := strings.TrimPrefix(b.dir, strings.TrimSuffix(a.dir, "/")+"/")
				first, _, _ := strings.Cut(rel, "/")
				shadows[first] = append(shadows[first], fmt.Sprintf("%q (below %s/ in %q)", b.name, first, a.name))
			}
		}
	}
	// The data directory inside an fs provider's place, or that place
	// itself: deleting the tenant of the slug named like the directory
	// it is in, or of the slug "buffer", deleted the server's database
	// or every tenant's buffer; and a place inside a tenant's buffer
	// went with the tenant's buffer (AM2).
	if dataDir != "" {
		dd := path.Clean(fsDir(dataDir))
		for _, a := range ps {
			switch {
			case a.base != "fs":
			case dd == a.dir:
				out = append(out, fmt.Sprintf("the data directory is the place of blob provider %q", a.name))
				shadows["buffer"] = append(shadows["buffer"], fmt.Sprintf("the data directory's buffer (below buffer/ in %q)", a.name))
			case inside(dd, a.dir):
				out = append(out, fmt.Sprintf("the data directory is inside the place of blob provider %q", a.name))
				first, _, _ := strings.Cut(strings.TrimPrefix(dd, strings.TrimSuffix(a.dir, "/")+"/"), "/")
				shadows[first] = append(shadows[first], fmt.Sprintf("the data directory (below %s/ in %q)", first, a.name))
			case a.dir == dd+"/buffer" || inside(a.dir, dd+"/buffer"):
				// The buffer of a tenant is data_dir/buffer/{slug}: its
				// deletion removes what is below.
				out = append(out, fmt.Sprintf("the place of blob provider %q is inside the data directory's buffer", a.name))
				if first, _, _ := strings.Cut(strings.TrimPrefix(a.dir, dd+"/buffer/"), "/"); a.dir != dd+"/buffer" {
					shadows[first] = append(shadows[first], fmt.Sprintf("%q (below the buffer of %s)", a.name, first))
				}
			}
		}
	}
	return out, shadows
}

// placeOf splits the place of a provider into its base (the kind and,
// for sftp and s3, server, login or bucket) and a directory in it, so
// that places of one base can be compared by their directories. An fs
// provider without a root is in defaultRoot. False for an unknown type.
func placeOf(p config.BlobProvider, defaultRoot string) (base, dir string, ok bool) {
	switch p.Type {
	case "fs":
		root := p.Root
		if root == "" {
			root = defaultRoot
		}
		base, dir = "fs", fsDir(root)
	case "sftp":
		base, dir = sftpLoginRoot(p)
	case "s3":
		base, dir = "s3\x00"+s3Endpoint(p)+"\x00"+p.Bucket, "/"+strings.Trim(p.Prefix, "/")
	default:
		return "", "", false
	}
	return base, path.Clean(dir), true
}

// OpenBuffer opens the provider of the job buffer (buffer.provider; an
// fs provider without a root in dataDir/buffer, without a sync of each
// object). It refuses a place that is, holds or is inside the place of
// a provider of c (blob.providers): the retention lists and reconciles
// those by tenant slug and would take the buffer's files for archives,
// and the buffer's sweep would take archives for orphaned jobs. The
// default buffer (no type) is not refused, as before H3: Open warns of an
// archive around the data directory.
func OpenBuffer(p config.BlobProvider, c config.Blob, dataDir string) (Store, error) {
	check := p.Type != ""
	if !check {
		p = config.BlobProvider{Type: "fs"}
	}
	base, dir, ok := placeOf(p, filepath.Join(dataDir, "buffer"))
	if !ok {
		return nil, fmt.Errorf("buffer.provider: unknown type %q", p.Type)
	}
	names := make([]string, 0, len(c.Providers))
	for name := range c.Providers {
		names = append(names, name)
	}
	sort.Strings(names)
	within := func(a, b string) bool { return a == b || strings.HasPrefix(a, strings.TrimSuffix(b, "/")+"/") }
	for _, name := range names {
		b, d, ok := placeOf(c.Providers[name], filepath.Join(dataDir, "archive"))
		if check && ok && b == base && (within(dir, d) || within(d, dir)) {
			return nil, fmt.Errorf("buffer.provider: its place overlaps the one of blob provider %q: give the buffer a place of its own", name)
		}
	}
	switch p.Type {
	case "fs":
		root := p.Root
		if root == "" {
			root = filepath.Join(dataDir, "buffer")
		}
		s, err := NewFS(root)
		if err != nil {
			return nil, fmt.Errorf("buffer.provider: %w", err)
		}
		s.NoSync = true
		return s, nil
	case "sftp":
		s, err := openSFTP(p)
		if err != nil {
			return nil, fmt.Errorf("buffer.provider: %w", err)
		}
		return s, nil
	default:
		s, err := openS3(p)
		if err != nil {
			return nil, fmt.Errorf("buffer.provider: %w", err)
		}
		return s, nil
	}
}

// fsDir is the absolute directory dir is, links resolved, with slashes.
func fsDir(dir string) string {
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		dir = r
	}
	if r, err := filepath.Abs(dir); err == nil {
		dir = r
	}
	return filepath.ToSlash(dir)
}

// sftpPlace names the directory of an sftp provider: server, login and
// directory. The login is part of it also for an absolute directory: an
// SFTP server commonly confines each login to a directory of its own
// (OpenSSH's ChrootDirectory), where "/archive" of one login is not
// "/archive" of another (AL1).
func sftpPlace(p config.BlobProvider) string {
	login, root := sftpLoginRoot(p)
	return login + "\x00" + root
}

// sftpLoginRoot splits the place of an sftp provider into server and
// login, and the directory ("~/..." for one relative to the login's
// home).
func sftpLoginRoot(p config.BlobProvider) (string, string) {
	addr := withPort(strings.ToLower(p.Host), "22")
	root := path.Clean("/" + strings.TrimPrefix(p.Root, "/"))
	if !strings.HasPrefix(p.Root, "/") {
		root = "~" + root
	}
	return "sftp\x00" + addr + "\x00" + p.User, root
}

// s3Place names the objects of an s3 provider: endpoint, bucket and
// prefix.
func s3Place(p config.BlobProvider) string {
	return "s3\x00" + s3Endpoint(p) + "\x00" + p.Bucket + "\x00" + strings.Trim(p.Prefix, "/")
}

// s3Endpoint is the endpoint of an s3 provider in lower case with its
// port, the scheme's default if it has none: "s3.example.com" and
// "s3.example.com:443" name one place, and two names of it as two
// providers took each other's archives for second copies and deleted
// them (AK1, AN2).
func s3Endpoint(p config.BlobProvider) string {
	port := "443"
	if p.Secure != nil && !*p.Secure {
		port = "80"
	}
	return withPort(strings.ToLower(p.Endpoint), port)
}

// withPort is addr with port if it has none; an IPv6 address may come
// with or without brackets ("[::1]", "::1").
func withPort(addr, port string) string {
	if _, _, err := net.SplitHostPort(addr); err == nil {
		return addr
	}
	return net.JoinHostPort(strings.TrimSuffix(strings.TrimPrefix(addr, "["), "]"), port)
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
