// Package artifactstore contains deployment adapters for run artifact bytes.
package artifactstore

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type S3 struct {
	client *s3.Client
	bucket string
	prefix string
}

// S3FromEnv enables object storage when a bucket is configured. AWS region and
// credentials use the SDK's usual environment, profile or workload identity.
func S3FromEnv(ctx context.Context) (*S3, error) {
	bucket := strings.TrimSpace(os.Getenv("AGENTFLOW_ARTIFACT_S3_BUCKET"))
	if bucket == "" {
		return nil, nil
	}
	endpoint := strings.TrimSpace(os.Getenv("AGENTFLOW_ARTIFACT_S3_ENDPOINT"))
	if endpoint != "" {
		u, err := url.Parse(endpoint)
		if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
			return nil, fmt.Errorf("invalid AGENTFLOW_ARTIFACT_S3_ENDPOINT")
		}
	}
	prefix := strings.Trim(strings.TrimSpace(os.Getenv("AGENTFLOW_ARTIFACT_S3_PREFIX")), "/")
	if prefix == "" {
		prefix = "loopforge-artifacts"
	}
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("load artifact S3 config: %w", err)
	}
	if cfg.Region == "" {
		return nil, fmt.Errorf("AWS_REGION is required for artifact S3 storage")
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
		if endpoint != "" {
			o.BaseEndpoint = aws.String(endpoint)
			o.UsePathStyle = true
		}
	})
	return &S3{client: client, bucket: bucket, prefix: prefix}, nil
}

func (s *S3) Put(ctx context.Context, key string, body io.ReadSeeker, size int64) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(path.Join(s.prefix, key)), Body: body, ContentLength: aws.Int64(size),
		ContentType: aws.String("application/octet-stream"),
	})
	return err
}

func (s *S3) Open(ctx context.Context, key string, size int64) (io.ReadCloser, error) {
	result, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(path.Join(s.prefix, key))})
	if err != nil {
		return nil, err
	}
	if result.ContentLength != nil && *result.ContentLength != size {
		_ = result.Body.Close()
		return nil, fmt.Errorf("artifact object size differs from its manifest")
	}
	return result.Body, nil
}

func (s *S3) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(path.Join(s.prefix, key))})
	return err
}
