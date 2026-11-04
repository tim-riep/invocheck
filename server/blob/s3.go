package blob

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// S3Options configure an S3 provider.
type S3Options struct {
	// Endpoint is host[:port] without a scheme.
	Endpoint  string
	Region    string
	Bucket    string
	AccessKey string
	SecretKey string
	// Prefix is put in front of every key ("invocheck/").
	Prefix string
	// PathStyle addresses the bucket in the path (MinIO).
	PathStyle bool
	// Secure uses HTTPS.
	Secure bool
	// Transport replaces the HTTP transport (tests).
	Transport http.RoundTripper
}

// S3 is the provider for S3 and S3-compatible servers (MinIO). The bucket
// must exist; objects are stored under Prefix + key.
type S3 struct {
	c      *minio.Client
	bucket string
	prefix string
}

// NewS3 makes the client; it does not connect.
func NewS3(o S3Options) (*S3, error) {
	if o.Endpoint == "" || o.Bucket == "" {
		return nil, errors.New("blob: s3: endpoint and bucket are required")
	}
	if o.AccessKey == "" || o.SecretKey == "" {
		return nil, errors.New("blob: s3: access_key and secret_key are required")
	}
	lookup := minio.BucketLookupAuto
	if o.PathStyle {
		lookup = minio.BucketLookupPath
	}
	c, err := minio.New(o.Endpoint, &minio.Options{
		Creds:        credentials.NewStaticV4(o.AccessKey, o.SecretKey, ""),
		Secure:       o.Secure,
		Region:       o.Region,
		BucketLookup: lookup,
		Transport:    o.Transport,
	})
	if err != nil {
		return nil, fmt.Errorf("blob: s3: %w", err)
	}
	prefix := strings.Trim(o.Prefix, "/")
	if prefix != "" {
		prefix += "/"
	}
	return &S3{c: c, bucket: o.Bucket, prefix: prefix}, nil
}

// Put uploads the object; S3 replaces an object atomically.
func (s *S3) Put(ctx context.Context, key string, r io.Reader, size int64) error {
	key, err := CleanKey(key)
	if err != nil {
		return err
	}
	cr := &countReader{r: r}
	opts := minio.PutObjectOptions{ContentType: "application/octet-stream"}
	if size < 0 {
		// minio-go would size the parts of an unknown length for 5 TiB
		// objects (a buffer of 512 MiB); 16 MiB parts allow 160 GB.
		opts.PartSize = 16 << 20
	}
	info, err := s.c.PutObject(ctx, s.bucket, s.prefix+key, cr, size, opts)
	if err == nil && size >= 0 && (info.Size != size || cr.n != size) {
		s.c.RemoveObject(ctx, s.bucket, s.prefix+key, minio.RemoveObjectOptions{})
		err = fmt.Errorf("%s: wrote %d bytes, expected %d", key, cr.n, size)
	}
	if err != nil {
		return fmt.Errorf("blob: s3: %w", err)
	}
	return nil
}

type countReader struct {
	r io.Reader
	n int64
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// Get opens the object.
func (s *S3) Get(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	key, err := CleanKey(key)
	if err != nil {
		return nil, 0, err
	}
	o, err := s.c.GetObject(ctx, s.bucket, s.prefix+key, minio.GetObjectOptions{})
	if err != nil {
		return nil, 0, s.err(err)
	}
	st, err := o.Stat()
	if err != nil {
		o.Close()
		return nil, 0, s.err(err)
	}
	return o, st.Size, nil
}

func (s *S3) err(err error) error {
	switch minio.ToErrorResponse(err).Code {
	case minio.NoSuchKey:
		return ErrNotFound
	}
	return fmt.Errorf("blob: s3: %w", err)
}

// Delete removes the object; a missing one is no error.
func (s *S3) Delete(ctx context.Context, key string) error {
	key, err := CleanKey(key)
	if err != nil {
		return err
	}
	if err := s.c.RemoveObject(ctx, s.bucket, s.prefix+key, minio.RemoveObjectOptions{}); err != nil {
		if errors.Is(s.err(err), ErrNotFound) {
			return nil
		}
		return s.err(err)
	}
	return nil
}

// List lists the objects of the prefix (S3 lists in key order).
func (s *S3) List(ctx context.Context, prefix string) iter.Seq2[Object, error] {
	return func(yield func(Object, error) bool) {
		prefix, err := CleanPrefix(prefix)
		if err != nil {
			yield(Object{}, err)
			return
		}
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		for o := range s.c.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: s.prefix + prefix, Recursive: true}) {
			if o.Err != nil {
				yield(Object{}, s.err(o.Err))
				return
			}
			key := strings.TrimPrefix(o.Key, s.prefix)
			if _, err := CleanKey(key); err != nil {
				continue // not one of ours
			}
			if !yield(Object{Key: key, Size: o.Size, Modified: o.LastModified.UTC()}, nil) {
				return
			}
		}
	}
}

// Close does nothing; the client has no connection to close.
func (s *S3) Close() error { return nil }

var _ Store = (*S3)(nil)
