// Package secrets provides a thin wrapper around AWS Secrets Manager.
package secrets

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
)

// Client wraps the Secrets Manager client.
type Client struct {
	*secretsmanager.Client
}

// NewClient creates a Secrets Manager client.
func NewClient(ctx context.Context, opts ...func(*config.LoadOptions) error) (*Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("loading aws config: %w", err)
	}
	return &Client{secretsmanager.NewFromConfig(cfg)}, nil
}

// ValidateSecretID checks that id is a valid Secrets Manager secret
// identifier before we send it to AWS.
func ValidateSecretID(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("secret id cannot be empty")
	}
	if len(id) > 512 {
		return fmt.Errorf("secret id cannot exceed 512 characters (got %d)", len(id))
	}
	for _, r := range id {
		if r < 0x20 || r == 0x7F {
			return errors.New("secret id cannot contain control characters")
		}
	}
	return nil
}

// GetSecret returns the secret string for id.
func (c *Client) GetSecret(ctx context.Context, id string) (string, error) {
	if err := ValidateSecretID(id); err != nil {
		return "", err
	}

	out, err := c.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{
		SecretId: aws.String(id),
	})
	if err != nil {
		return "", fmt.Errorf("failed to get secret %s: %v", id, err)
	}

	if out.SecretString == nil {
		return "", fmt.Errorf("secret %s has no string value: %+v", id, out)
	}
	return *out.SecretString, nil
}
