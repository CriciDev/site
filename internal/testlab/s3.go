package testlab

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type S3Config struct {
	Endpoint, Region, Bucket, Prefix, ID, Secret string
}

func S3(t *testing.T) S3Config {
	t.Helper()
	endpoint := os.Getenv("CRICIDEV_LAB_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("RustFS disponível somente no laboratório Docker")
	}
	if endpoint != "https://objetos:9000" {
		t.Fatal("o ensaio exige o endpoint interno do laboratório")
	}
	var id [8]byte
	rand.Read(id[:])
	cfg := S3Config{
		Endpoint: endpoint, Region: "us-east-1", Bucket: "homologacao", Prefix: "ensaio-" + hex.EncodeToString(id[:]),
		ID: os.Getenv("CRICIDEV_LAB_S3_ID"), Secret: os.Getenv("CRICIDEV_LAB_S3_SECRET"),
	}
	if cfg.ID == "" || cfg.Secret == "" {
		t.Fatal("faltam credenciais sintéticas do RustFS")
	}
	client := s3.New(s3.Options{
		BaseEndpoint: &cfg.Endpoint, Region: cfg.Region, UsePathStyle: true,
		HTTPClient: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: cfg.ID, SecretAccessKey: cfg.Secret}, nil
		}),
	})
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	_, err := client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: &cfg.Bucket})
	var owned *types.BucketAlreadyOwnedByYou
	if err != nil && !errors.As(err, &owned) {
		t.Fatalf("criar bucket de homologação (%T): %v", err, err)
	}
	return cfg
}
