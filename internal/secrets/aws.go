package secrets

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
)

// AWSStore reads Secrets Manager values. The proxy's IRSA role is the only
// workload identity that should be able to call it.
type AWSStore struct {
	client *secretsmanager.Client
}

// NewAWSStore loads the default AWS configuration (IRSA on EKS).
func NewAWSStore(ctx context.Context) (*AWSStore, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("aws config: %w", err)
	}
	return &AWSStore{client: secretsmanager.NewFromConfig(cfg)}, nil
}

// Get implements Store. Refs may be "aws:<id>" or a raw secret id / ARN.
func (s *AWSStore) Get(ctx context.Context, ref string) (string, error) {
	id := strings.TrimPrefix(ref, "aws:")
	if id == "" {
		return "", fmt.Errorf("empty secrets manager id")
	}
	out, err := s.client.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{
		SecretId: aws.String(id),
	})
	if err != nil {
		return "", fmt.Errorf("get secret: %w", err)
	}
	if out.SecretString == nil || *out.SecretString == "" {
		return "", fmt.Errorf("secret %s has no string value", id)
	}
	return *out.SecretString, nil
}
