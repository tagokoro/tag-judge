package judgeinfra

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/tagokoro/tag-judge/backend/internal/domain"
	"github.com/tagokoro/tag-judge/backend/internal/repository"
)

type S3SourceCodeStorage struct {
	client *s3.Client
	bucket string
}

func NewS3SourceCodeStorage(cfg aws.Config, bucket string, endpointURL string) *S3SourceCodeStorage {
	return &S3SourceCodeStorage{client: newS3Client(cfg, endpointURL), bucket: bucket}
}

// newS3Client points the client at endpointURL (AWS Emulator) when it is set.
func newS3Client(cfg aws.Config, endpointURL string) *s3.Client {
	return s3.NewFromConfig(cfg, func(options *s3.Options) {
		if endpointURL != "" {
			options.BaseEndpoint = aws.String(endpointURL)
			options.UsePathStyle = true
		}
	})
}

func (s *S3SourceCodeStorage) PutSourceCode(ctx context.Context, params repository.PutSourceCodeParams) error {
	if strings.TrimSpace(s.bucket) == "" {
		return fmt.Errorf("judge storage bucket must not be empty")
	}
	if strings.TrimSpace(params.Key) == "" {
		return fmt.Errorf("source code key must not be empty")
	}

	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(params.Key),
		Body:        strings.NewReader(params.SourceCode),
		ContentType: aws.String(sourceContentType(params.Language)),
	})
	if err != nil {
		return fmt.Errorf("put source code to s3://%s/%s: %w", s.bucket, params.Key, err)
	}
	return nil
}

func (s *S3SourceCodeStorage) GetSourceCode(ctx context.Context, key string) (string, error) {
	if strings.TrimSpace(s.bucket) == "" {
		return "", fmt.Errorf("judge storage bucket must not be empty")
	}
	if strings.TrimSpace(key) == "" {
		return "", fmt.Errorf("source code key must not be empty")
	}

	output, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return "", fmt.Errorf("get source code from s3://%s/%s: %w", s.bucket, key, err)
	}
	defer output.Body.Close()
	body, err := io.ReadAll(output.Body)
	if err != nil {
		return "", fmt.Errorf("read source code from s3://%s/%s: %w", s.bucket, key, err)
	}
	return string(body), nil
}

func (s *S3SourceCodeStorage) PutTestCases(ctx context.Context, params repository.PutTestCasesParams) (string, error) {
	if strings.TrimSpace(s.bucket) == "" {
		return "", fmt.Errorf("judge storage bucket must not be empty")
	}
	body, key, err := marshalTestCases(params)
	if err != nil {
		return "", err
	}
	_, err = s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		Body:        strings.NewReader(string(body)),
		ContentType: aws.String("application/json; charset=utf-8"),
	})
	if err != nil {
		return "", fmt.Errorf("put test cases to s3://%s/%s: %w", s.bucket, key, err)
	}
	return key, nil
}

func sourceContentType(language domain.ExecutionLanguage) string {
	switch language {
	case domain.ExecutionLanguagePython:
		return "text/x-python; charset=utf-8"
	case domain.ExecutionLanguageRust:
		return "text/x-rust; charset=utf-8"
	case domain.ExecutionLanguageCpp:
		return "text/x-c++src; charset=utf-8"
	default:
		return "text/plain; charset=utf-8"
	}
}
