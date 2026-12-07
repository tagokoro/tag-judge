package judgeinfra

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/tagokoro/tag-judge/backend/internal/apperror"
)

// S3AvatarStorage keeps avatars under avatars/ in the judge artifact bucket.
type S3AvatarStorage struct {
	client *s3.Client
	bucket string
}

func NewS3AvatarStorage(cfg aws.Config, bucket string, endpointURL string) *S3AvatarStorage {
	return &S3AvatarStorage{client: newS3Client(cfg, endpointURL), bucket: bucket}
}

func (s *S3AvatarStorage) PutAvatar(ctx context.Context, avatarID string, png []byte) error {
	key, err := s.key(avatarID)
	if err != nil {
		return err
	}
	_, err = s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		Body:        bytes.NewReader(png),
		ContentType: aws.String("image/png"),
	})
	if err != nil {
		return fmt.Errorf("put avatar to s3://%s/%s: %w", s.bucket, key, err)
	}
	return nil
}

func (s *S3AvatarStorage) GetAvatar(ctx context.Context, avatarID string) (io.ReadCloser, error) {
	key, err := s.key(avatarID)
	if err != nil {
		return nil, err
	}
	output, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		var noSuchKey *types.NoSuchKey
		if errors.As(err, &noSuchKey) {
			return nil, apperror.NotFound("AVATAR_NOT_FOUND", "avatar not found")
		}
		return nil, fmt.Errorf("get avatar from s3://%s/%s: %w", s.bucket, key, err)
	}
	return output.Body, nil
}

func (s *S3AvatarStorage) DeleteAvatar(ctx context.Context, avatarID string) error {
	key, err := s.key(avatarID)
	if err != nil {
		return err
	}
	_, err = s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("delete avatar s3://%s/%s: %w", s.bucket, key, err)
	}
	return nil
}

func (s *S3AvatarStorage) key(avatarID string) (string, error) {
	if strings.TrimSpace(s.bucket) == "" {
		return "", fmt.Errorf("judge storage bucket must not be empty")
	}
	return avatarKey(avatarID)
}
