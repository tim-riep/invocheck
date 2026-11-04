package blob_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/blob"
)

// fakeS3 is the part of the S3 API the provider uses (path style, one
// bucket, no authentication check): PUT, GET, HEAD and DELETE of an
// object and ListObjectsV2. It decodes the aws-chunked bodies minio-go
// sends.
type fakeS3 struct {
	bucket  string
	mu      sync.Mutex
	objs    map[string][]byte
	puts    []string
	uploads map[string]map[int][]byte
	seq     int
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	path := strings.TrimPrefix(r.URL.Path, "/")
	bucket, key, _ := strings.Cut(path, "/")
	if bucket != f.bucket {
		s3Error(w, http.StatusNotFound, "NoSuchBucket")
		return
	}
	switch {
	case key == "" && r.Method == http.MethodGet && r.URL.Query().Get("list-type") == "2":
		f.list(w, r)
	case key == "":
		s3Error(w, http.StatusNotImplemented, "NotImplemented")
	case r.Method == http.MethodPost && r.URL.Query().Has("uploads"):
		f.seq++
		id := strconv.Itoa(f.seq)
		f.uploads[id] = map[int][]byte{}
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprintf(w, `<InitiateMultipartUploadResult><Bucket>%s</Bucket><Key>%s</Key><UploadId>%s</UploadId></InitiateMultipartUploadResult>`, f.bucket, key, id)
	case r.Method == http.MethodPut && r.URL.Query().Has("uploadId"):
		parts, ok := f.uploads[r.URL.Query().Get("uploadId")]
		n, _ := strconv.Atoi(r.URL.Query().Get("partNumber"))
		body, err := readS3Body(r)
		if !ok || err != nil {
			s3Error(w, http.StatusBadRequest, "NoSuchUpload")
			return
		}
		parts[n] = body
		w.Header().Set("ETag", `"p`+strconv.Itoa(n)+`"`)
	case r.Method == http.MethodPost && r.URL.Query().Has("uploadId"):
		id := r.URL.Query().Get("uploadId")
		parts, ok := f.uploads[id]
		if !ok {
			s3Error(w, http.StatusNotFound, "NoSuchUpload")
			return
		}
		nums := make([]int, 0, len(parts))
		for n := range parts {
			nums = append(nums, n)
		}
		sort.Ints(nums)
		var all []byte
		for _, n := range nums {
			all = append(all, parts[n]...)
		}
		delete(f.uploads, id)
		f.objs[key] = all
		f.puts = append(f.puts, key)
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprintf(w, `<CompleteMultipartUploadResult><Bucket>%s</Bucket><Key>%s</Key><ETag>"m"</ETag></CompleteMultipartUploadResult>`, f.bucket, key)
	case r.Method == http.MethodDelete && r.URL.Query().Has("uploadId"):
		delete(f.uploads, r.URL.Query().Get("uploadId"))
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPut:
		body, err := readS3Body(r)
		if err != nil {
			s3Error(w, http.StatusBadRequest, "IncompleteBody")
			return
		}
		if n, err := strconv.ParseInt(r.Header.Get("X-Amz-Decoded-Content-Length"), 10, 64); err == nil && n != int64(len(body)) {
			s3Error(w, http.StatusBadRequest, "IncompleteBody")
			return
		}
		f.objs[key] = body
		f.puts = append(f.puts, key)
		w.Header().Set("ETag", `"`+strconv.Itoa(len(body))+`"`)
	case r.Method == http.MethodGet || r.Method == http.MethodHead:
		b, ok := f.objs[key]
		if !ok {
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			s3Error(w, http.StatusNotFound, "NoSuchKey")
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(b)))
		w.Header().Set("ETag", `"`+strconv.Itoa(len(b))+`"`)
		w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
		w.Header().Set("Content-Type", "application/octet-stream")
		if r.Method == http.MethodGet {
			w.Write(b)
		}
	case r.Method == http.MethodDelete:
		delete(f.objs, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		s3Error(w, http.StatusNotImplemented, "NotImplemented")
	}
}

func (f *fakeS3) list(w http.ResponseWriter, r *http.Request) {
	prefix := r.URL.Query().Get("prefix")
	type content struct {
		Key          string
		Size         int64
		LastModified string
		ETag         string
	}
	var res struct {
		XMLName     xml.Name `xml:"ListBucketResult"`
		Name        string
		Prefix      string
		KeyCount    int
		MaxKeys     int
		IsTruncated bool
		Contents    []content
	}
	res.Name, res.Prefix, res.MaxKeys = f.bucket, prefix, 1000
	keys := make([]string, 0, len(f.objs))
	for k := range f.objs {
		if strings.HasPrefix(k, prefix) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		res.Contents = append(res.Contents, content{Key: k, Size: int64(len(f.objs[k])),
			LastModified: time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), ETag: `"x"`})
	}
	res.KeyCount = len(keys)
	w.Header().Set("Content-Type", "application/xml")
	xml.NewEncoder(w).Encode(res)
}

func s3Error(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>%s</Code><Message>%s</Message><RequestId>1</RequestId></Error>`, code, code)
}

// readS3Body reads a body, decoding aws-chunked ("size;ext\r\ndata\r\n"
// up to a zero chunk, then trailers).
func readS3Body(r *http.Request) ([]byte, error) {
	if !strings.HasPrefix(r.Header.Get("X-Amz-Content-Sha256"), "STREAMING-") {
		return io.ReadAll(r.Body)
	}
	br := bufio.NewReader(r.Body)
	var out bytes.Buffer
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return nil, err
		}
		size, _, _ := strings.Cut(strings.TrimSpace(line), ";")
		n, err := strconv.ParseInt(size, 16, 64)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			io.Copy(io.Discard, br) // trailers
			return out.Bytes(), nil
		}
		if _, err := io.CopyN(&out, br, n); err != nil {
			return nil, err
		}
		if _, err := br.ReadString('\n'); err != nil {
			return nil, err
		}
	}
}

func newFakeS3(t *testing.T, prefix string) (*fakeS3, *blob.S3) {
	f := &fakeS3{bucket: "invocheck", objs: map[string][]byte{}, uploads: map[string]map[int][]byte{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	s, err := blob.NewS3(blob.S3Options{Endpoint: strings.TrimPrefix(srv.URL, "http://"), Region: "us-east-1",
		Bucket: "invocheck", AccessKey: "access", SecretKey: "secret-key", PathStyle: true, Prefix: prefix})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return f, s
}

func TestS3Fake(t *testing.T) {
	f, s := newFakeS3(t, "/tenant-archive/")
	conformance(t, s)
	sizes(t, s)
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.puts) == 0 {
		t.Fatal("nothing was put")
	}
	for _, k := range f.puts {
		if !strings.HasPrefix(k, "tenant-archive/") {
			t.Errorf("object %s outside the prefix", k)
		}
	}
}

// Objects of the bucket that are no clean keys (not written by the
// provider) are not listed; a missing bucket is an error for List, not
// an empty list (Get cannot tell it from a missing object: S3 answers a
// HEAD with a bare 404).
func TestS3FakeForeignObjects(t *testing.T) {
	f, s := newFakeS3(t, "")
	f.objs["a/../b"] = []byte("x")
	f.objs["a/ok"] = []byte("x")
	ctx := context.Background()
	var keys []string
	for o, err := range s.List(ctx, "") {
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, o.Key)
	}
	if strings.Join(keys, ",") != "a/ok" {
		t.Fatalf("List = %v", keys)
	}
	f.mu.Lock()
	f.bucket = "other"
	f.mu.Unlock()
	for _, err := range s.List(ctx, "") {
		if err == nil || errors.Is(err, blob.ErrNotFound) {
			t.Fatalf("missing bucket: %v", err)
		}
	}
}

// A body that stalls after its headers does not hold the reader for
// good: the connection is dropped after the timeout without progress.
func TestS3StalledBody(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/obj") {
			s3Error(w, http.StatusNotFound, "NoSuchKey")
			return
		}
		h := w.Header()
		h.Set("Content-Length", "1000")
		h.Set("ETag", `"x"`)
		h.Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
		h.Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodHead {
			return
		}
		w.Write(make([]byte, 10))
		w.(http.Flusher).Flush()
		select { // the rest never comes
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	s, err := blob.NewS3(blob.S3Options{Endpoint: strings.TrimPrefix(srv.URL, "http://"), Region: "us-east-1",
		Bucket: "invocheck", AccessKey: "access", SecretKey: "secret-key", PathStyle: true, Timeout: 300 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		rc, _, err := s.Get(context.Background(), "obj")
		if err == nil {
			_, err = io.ReadAll(rc)
			rc.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a stalled body was read without an error")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the read of a stalled body did not end")
	}
}
