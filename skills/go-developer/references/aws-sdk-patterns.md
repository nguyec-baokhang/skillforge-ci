# AWS SDK v2 Patterns

Patterns for consuming AWS services using `aws-sdk-go-v2`.

## Client Structure

Embed the AWS service client in a wrapper struct. Accept variadic `config.LoadOptions` for flexible configuration — this enables test endpoint injection, custom retry settings, and profile selection.

```go
package eks

import (
    "context"

    "github.com/aws/aws-sdk-go-v2/config"
    "github.com/aws/aws-sdk-go-v2/service/eks"
)

// Client provides methods for interacting with AWS EKS.
type Client struct {
    *eks.Client
}

// NewClientWithProfile creates an EKS client configured with the specified
// AWS profile and config file path. Additional config options can be passed
// to customize the AWS config (e.g., endpoint resolvers, retry settings).
func NewClientWithProfile(profile string, configFilePath string, opts ...func(*config.LoadOptions) error) (*Client, error) {
    configOpts := []func(*config.LoadOptions) error{
        config.WithSharedConfigProfile(profile),
        config.WithSharedConfigFiles([]string{configFilePath}),
    }
    configOpts = append(configOpts, opts...)

    cfg, err := config.LoadDefaultConfig(context.TODO(), configOpts...)
    if err != nil {
        return nil, err
    }

    return &Client{eks.NewFromConfig(cfg)}, nil
}
```

**Key points:**
- Embed the service client (`*eks.Client`) for direct access to AWS methods
- Accept `...func(*config.LoadOptions) error` for flexible config (enables test endpoint injection)
- Use `config.LoadDefaultConfig` with profile and config file options
- Constructors return concrete types (`*Client`), not interfaces

## Input Validation

AWS validates every request it receives and returns a typed error for invalid input.
Do not copy AWS's format rules (lengths, character sets, ARN or ID structure) into local validation functions.

### Why copied rules fail

This function was proposed for an SDK to validate Secrets Manager secret IDs:

```go
// Bad — duplicates validation AWS already performs.
func ValidateSecretID(id string) error {
    id = strings.TrimSpace(id)
    if id == "" {
        return errors.New("cannot be empty")
    }
    if len(id) > 512 {
        return fmt.Errorf("cannot exceed 512 characters (got %d)", len(id))
    }
    for _, r := range id {
        if r < 0x20 || r == 0x7F {
            return errors.New("cannot contain control characters")
        }
    }
    return nil
}
```

It had already drifted from AWS before it shipped:

- `SecretId` accepts a secret name **or** ARN up to 2048 characters; the 512 limit applies only to names, so valid ARNs are rejected
- Secret names allow only ASCII letters, digits and `/_+=.@-`, so names containing spaces, `#` or non-ASCII characters pass locally and fail at AWS
- It trims whitespace before checking, but the caller sends the untrimmed value, so the string validated is not the string used

Every future AWS change becomes a bug in this function that the owning team must notice and fix.

### Let AWS validate, then add context

Pass the value through and wrap the returned error once with the operation it belongs to:

```go
// Good — AWS is the single source of truth for its own input rules.
func (c *Client) GetSecret(ctx context.Context, id string) (*secretsmanager.GetSecretValueOutput, error) {
    out, err := c.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{SecretId: aws.String(id)})
    if err != nil {
        return nil, fmt.Errorf("getting secret %s: %w", id, err)
    }
    return out, nil
}
```

When a caller needs to react to a specific failure, match the typed AWS error rather than pre-checking the input:

```go
var invalid *types.InvalidParameterException
var notFound *types.ResourceNotFoundException
switch {
case errors.As(err, &invalid):
    // the value was rejected by AWS
case errors.As(err, &notFound):
    // the secret does not exist
}
```

### When local validation is right

Validate locally only for rules you own, which AWS cannot enforce for you.
Use `validator` struct tags on the input struct for these:

```go
// Good — application policy, not an AWS rule: names must be namespaced and secrets must use a customer managed KMS key.
type CreateSecretInput struct {
    Name     string `validate:"required,startswith=app/"`
    KmsKeyID string `validate:"required"`
}
```

A local check is also justified before a multi-step operation, when a failure partway through would leave partial state in the account.

## Testing with Mock Server

Use `httptest.NewServer` to create a mock HTTP server, then pass `config.WithBaseEndpoint(s.URL)` to redirect all AWS API calls to the mock:

```go
func TestGetAddons(t *testing.T) {
    testCases := []struct {
        testName      string
        addonName     string
        k8sVersion    string
        statusCode    int
        response      string
        expectedError string
    }{
        {
            testName:   "Get Addons",
            statusCode: 200,
            response:   mockDescribeAddonVersionsResponseJSON,
        },
        {
            testName:      "Invalid Addon Name",
            addonName:     "invalid-addon-name",
            k8sVersion:    "1.25",
            statusCode:    404,
            response:      `{"__type": "ResourceNotFoundException", "message": "No addon named 'invalid-addon-name' found"}`,
            expectedError: "ResourceNotFoundException",
        },
    }

    for _, tc := range testCases {
        t.Run(tc.testName, func(t *testing.T) {
            s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
                w.WriteHeader(tc.statusCode)
                _, err := w.Write([]byte(tc.response))
                require.NoError(t, err)
            }))
            defer s.Close()

            c, err := NewClientWithProfile("default", tempAWSConfigFile(t), config.WithBaseEndpoint(s.URL))
            require.NoError(t, err)
            require.NotNil(t, c)

            result, err := c.GetAddons(t.Context(), tc.k8sVersion, tc.addonName)
            if tc.expectedError != "" {
                require.ErrorContains(t, err, tc.expectedError)
            } else {
                assert.NotNil(t, result)
                assert.NotEmpty(t, result.Addons)
            }
        })
    }
}
```

**Key points:**
- `httptest.NewServer` creates an isolated mock HTTP server that returns the given status and body
- `config.WithBaseEndpoint(s.URL)` redirects all AWS API calls to the mock server
- Always `defer s.Close()` to clean up the test server
- Write a minimal temporary AWS config file inside `t.TempDir()` for tests that load a profile
- Mock responses should match the AWS JSON response format for the service
- Table-driven tests with error/success cases follow standard testing conventions
