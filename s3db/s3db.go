package s3db

import (
	"bytes"
	"context"
	"errors"
	"io"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/onsi/disco/config"
)

var TIMEOUT = time.Second * 10
var ErrObjectNotFound = errors.New("object not found")
var ErrTimeout = errors.New("timed out")

type S3DBInt interface {
	FetchObject(key string) ([]byte, error)
	PutObject(key string, data []byte) error
}

type S3DB struct {
	svc *s3.Client

	bucket string
	env    string
}

func NewS3DB() (*S3DB, error) {
	conf := config.LoadConfig()
	awsConf, err := awsconfig.LoadDefaultConfig(context.Background(),
		awsconfig.WithRegion(conf.AWSRegion),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(conf.AWSAccessKey, conf.AWSSecretKey, "")),
	)
	if err != nil {
		return nil, err
	}
	return &S3DB{
		svc:    s3.NewFromConfig(awsConf),
		bucket: conf.AWSS3Bucket,
		env:    conf.Env,
	}, nil
}

func (s3db *S3DB) FetchObject(okey string) ([]byte, error) {
	key := s3db.env + "/" + okey
	ctx, cancel := context.WithTimeout(context.Background(), TIMEOUT)
	defer cancel()
	resp, err := s3db.svc.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s3db.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		var noSuchKey *types.NoSuchKey
		if errors.As(err, &noSuchKey) {
			return nil, ErrObjectNotFound
		}
		if isCanceled(err) {
			return nil, ErrTimeout
		}
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

func (s3db *S3DB) PutObject(okey string, data []byte) error {
	key := s3db.env + "/" + okey
	ctx, cancel := context.WithTimeout(context.Background(), TIMEOUT)
	defer cancel()
	_, err := s3db.svc.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s3db.bucket),
		Key:    aws.String(key),
		Body:   bytes.NewReader(data),
	})
	if isCanceled(err) {
		return ErrTimeout
	}
	return err
}

func isCanceled(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}
