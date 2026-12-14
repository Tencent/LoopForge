// Package objectstore handles private immutable objects. Callers authorize the
// legacy record before resolving its token. No client-supplied path is used.
package objectstore

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

const MaxBytes = 500 << 20

var (
	ErrUnavailable = errors.New("object storage is unavailable or points to another destination")
	ErrIntegrity   = errors.New("object size or SHA-256 mismatch")
	ErrConfig      = errors.New("invalid object storage configuration")
	safePrefix     = regexp.MustCompile("^[a-zA-Z0-9_-]+(/[a-zA-Z0-9_-]+)*$")
	safeToken      = regexp.MustCompile("^[0-9a-f]{24}-[A-Z2-7]{26}$")
)

type Store struct {
	dir                    string
	client                 *minio.Client
	bucket, prefix, target string
	threshold              int64
	drain                  bool
}

var cache struct {
	sync.Mutex
	hash  [32]byte
	store *Store
}

// Configured reads only explicitly named settings. Empty endpoint selects the
// original storage. No credential search, bucket creation or startup I/O.
func Configured() (*Store, error) { return configured(nil) }

func configured(transport http.RoundTripper) (*Store, error) {
	endpoint := strings.TrimSpace(os.Getenv("AGENTFLOW_S3_ENDPOINT"))
	if dir := strings.TrimSpace(os.Getenv("AGENTFLOW_OBJECT_DIR")); dir != "" {
		if endpoint != "" {
			return nil, ErrConfig
		}
		return directoryStore(dir)
	}
	if endpoint == "" {
		return nil, nil
	}
	bucket := os.Getenv("AGENTFLOW_S3_BUCKET")
	region := os.Getenv("AGENTFLOW_S3_REGION")
	prefix := strings.Trim(os.Getenv("AGENTFLOW_S3_PREFIX"), "/")
	if prefix == "" {
		prefix = "loopforge"
	}
	id, secret, session := os.Getenv("AGENTFLOW_S3_ACCESS_KEY"), os.Getenv("AGENTFLOW_S3_SECRET_KEY"), os.Getenv("AGENTFLOW_S3_SESSION_TOKEN")
	if path := os.Getenv("AGENTFLOW_S3_CREDENTIALS_FILE"); path != "" {
		var fields struct {
			AccessKey    string `json:"accessKey"`
			SecretKey    string `json:"secretKey"`
			SessionToken string `json:"sessionToken"`
		}
		raw, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(raw, &fields) != nil {
			return nil, ErrConfig
		}
		id, secret, session = fields.AccessKey, fields.SecretKey, fields.SessionToken
	}
	style := os.Getenv("AGENTFLOW_S3_STYLE")
	minimum := os.Getenv("AGENTFLOW_S3_MIN_BYTES")
	mode := os.Getenv("AGENTFLOW_S3_MODE")
	hash := sha256.Sum256([]byte(strings.Join([]string{endpoint, bucket, region, prefix, id, secret, session, style, minimum, mode}, "\x00")))
	cache.Lock()
	defer cache.Unlock()
	if transport == nil && cache.store != nil && hash == cache.hash {
		return cache.store, nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || (u.Scheme != "https" && !(u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback())) {
		return nil, ErrConfig
	}
	if bucket == "" || id == "" || secret == "" || region == "" || !safePrefix.MatchString(prefix) || len(prefix) > 240 || (mode != "" && mode != "drain" && mode != "write") {
		return nil, ErrConfig
	}
	lookup := minio.BucketLookupPath
	switch style {
	case "", "path":
	case "dns":
		lookup = minio.BucketLookupDNS
	default:
		return nil, ErrConfig
	}
	minBytes := int64(1 << 20)
	if minimum != "" {
		minBytes, err = strconv.ParseInt(minimum, 10, 64)
		if err != nil || minBytes < 1 || minBytes > MaxBytes {
			return nil, ErrConfig
		}
	}
	client, err := minio.New(u.Host, &minio.Options{Creds: credentials.NewStaticV4(id, secret, session), Secure: u.Scheme == "https", Region: region, BucketLookup: lookup, MaxRetries: 2, Transport: transport})
	if err != nil {
		return nil, ErrConfig
	}
	store := &Store{client: client, bucket: bucket, prefix: prefix, target: Digest([]byte(u.Host + "\x00" + bucket + "\x00" + prefix))[:24], threshold: minBytes, drain: mode == "drain"}
	if transport == nil {
		cache.store, cache.hash = store, hash
	}
	return store, nil
}

func Required() (*Store, error) {
	s, err := Configured()
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, ErrUnavailable
	}
	return s, nil
}

func (s *Store) Eligible(size int64) bool {
	return s != nil && !s.drain && size >= s.threshold && size <= MaxBytes
}
func (s *Store) Writable() bool { return s != nil && !s.drain }

func Digest(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }

// TokenPrefix is the destination fingerprint followed by the token
// separator. It is safe as a literal prefix in SQL LIKE (hex and dash).
func (s *Store) TokenPrefix() string { return s.target + "-" }

// NewToken creates a separate generation for each attempted upload. A loser
// in a concurrent insert may delete only its own generation.
func (s *Store) NewToken() string { return s.TokenPrefix() + rand.Text() }

func Identity(class, owner, id string) string {
	return class + "/" + Digest([]byte(owner+"\x00"+id))
}
func (s *Store) key(identity, token string) (string, error) {
	if s == nil || !safeToken.MatchString(token) || !strings.HasPrefix(token, s.TokenPrefix()) || !safePrefix.MatchString(identity) {
		return "", ErrUnavailable
	}
	return s.prefix + "/" + identity + "/" + token, nil
}

// Upload only returns success after reading back and hashing the stored bytes.
func (s *Store) Upload(ctx context.Context, identity, token string, data []byte, digest string) error {
	if !s.Writable() {
		return ErrUnavailable
	}
	if len(data) > MaxBytes || Digest(data) != digest {
		return ErrIntegrity
	}
	key, err := s.key(identity, token)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if s.dir != "" {
		if err = s.putFile(ctx, key, data); err != nil {
			return err
		}
		return s.VerifyTo(ctx, identity, token, int64(len(data)), digest, io.Discard)
	}
	_, err = s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{
		ContentType: "application/octet-stream", DisableMultipart: true, DisableContentSha256: true, SendContentMd5: true,
	})
	if err != nil {
		return fmt.Errorf("put: %w", ErrUnavailable)
	}
	return s.VerifyTo(ctx, identity, token, int64(len(data)), digest, io.Discard)
}

// VerifyTo writes only to a staging destination. Callers must not publish
// anything until both the size and SHA-256 have been checked.
func (s *Store) VerifyTo(ctx context.Context, identity, token string, size int64, digest string, dst io.Writer) error {
	if size < 0 || size > MaxBytes || len(digest) != 64 {
		return ErrIntegrity
	}
	key, err := s.key(identity, token)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var obj io.ReadCloser
	if err = ctx.Err(); err != nil {
		return err
	}
	if s.dir != "" {
		obj, err = s.readFile(key)
	} else {
		obj, err = s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	}
	if err != nil {
		return ErrUnavailable
	}
	defer obj.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(h, dst), io.LimitReader(obj, size+1))
	if err != nil {
		return fmt.Errorf("get: %w", ErrUnavailable)
	}
	if n != size || hex.EncodeToString(h.Sum(nil)) != digest {
		return ErrIntegrity
	}
	return nil
}

func (s *Store) Bytes(ctx context.Context, identity, token string, size int64, digest string) ([]byte, error) {
	var b bytes.Buffer
	if err := s.VerifyTo(ctx, identity, token, size, digest, &b); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func (s *Store) Delete(ctx context.Context, identity, token string) error {
	key, err := s.key(identity, token)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.dir != "" {
		return s.deleteFile(key)
	}
	if err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("delete: %w", ErrUnavailable)
	}
	return nil
}
