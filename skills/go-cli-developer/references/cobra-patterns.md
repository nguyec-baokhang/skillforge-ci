# Cobra Patterns

Detailed Cobra command examples and the two-function RunE pattern for Go CLIs.

## Full Command Example

Every `cobra.Command` must include `Use`, `Short`, `Long`, `Example`, and `RunE`:

```go
func newAWSGetTempCredsCmd() *cobra.Command {
    c := &cobra.Command{
        Use:   "get-temp-creds",
        Short: "Get temporary AWS credentials valid for 12 hours",
        Long:  "Get temporary AWS credentials valid for 12 hours via STS without creating long-lived static API keys.",
        Example: `
  # Get temp creds for specified account. Default output is JSON.
  forge aws get-temp-creds -a 123456789012

  # Output as YAML
  forge aws get-temp-creds -a 123456789012 -o yaml

  # Merge into ~/.aws/credentials
  forge aws get-temp-creds -a 123456789012 --merge`,
        RunE: newAWSGetTempCredsCmdRun,
    }
    c.Flags().StringVarP(&getTempCredOutput, "output", "o", "json", "Output format. One of: yaml, json")
    c.Flags().BoolVarP(&getTempCredMerge, "merge", "m", false, "Merge the generated credential into ~/.aws/credentials")
    c.Flags().StringVarP(&getTempCredAccountID, "account", "a", "", "AWS account ID")
    _ = c.MarkFlagRequired("account")

    return c
}
```

## Command Arguments

Use this pattern when the syntax is a fixed choice of actions (`access-token ACTION`, `issues <list|show>`).
When each action is its own command path with its own flags, build nested subcommands instead; see `SKILL.md § Cobra Command Requirements`.

Use `ValidArgs` and `Args` — never manually check `len(args)`:

```go
// Good
func newAccessTokenCmd() *cobra.Command {
    c := &cobra.Command{
        Use:       "access-token ACTION",
        Short:     "Manage registry access tokens",
        Long:      "Create, inspect, or revoke registry access tokens using the configured credentials.",
        Example: `
  # Create a new access token
  forge access-token create

  # Inspect the active access token
  forge access-token get`,
        Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
        ValidArgs: []string{"get", "create", "delete"},
        RunE:      newAccessTokenCmdRun,
    }
    return c
}
```

```go
// Bad — manual args checking inside run function
func newAccessTokenCmd() *cobra.Command {
    c := &cobra.Command{
        Use:   "access-token ACTION",
        Short: "Manage registry access tokens",
        RunE:  newAccessTokenCmdRun,
    }
    // ... later in run function:
    if len(args) < 1 {
        return errors.New("not enough arguments")
    }
}
```

Route `ValidArgs` with a `switch` in the run handler. Each case calls into `internal/<command>`; it does not call private helpers in `internal/cmd`:

```go
func newAccessTokenCmdRun(cmd *cobra.Command, args []string) error {
    cmd.SilenceErrors = true

    token, err := credentials.Resolve(cmd.Context(), credentials.ResolveOpts{
        FlagValue: cmdToken,
        EnvVar:    "FORGE_TOKEN",
        KeyName:   "api-token",
        Prompt:    "API token: ",
    })
    if err != nil {
        log.Error("resolving credentials", "err", err)
        return err
    }

    switch args[0] {
    case "create":
        err = accesstoken.Create(cmd.Context(), token)
    case "get":
        err = accesstoken.Get(cmd.Context(), token)
    case "delete":
        err = errors.New("access-token delete is not implemented yet")
    default:
        err = fmt.Errorf("unsupported action %q", args[0])
    }
    if err != nil {
        log.Error("access-token command failed", "action", args[0], "err", err)
        return err
    }
    return nil
}
```

## Two-Function RunE Pattern

Every command is exactly two functions in `internal/cmd` — the constructor and the run handler. Logic that outgrows the run handler moves to `internal/<command>`, never to a third function in `internal/cmd`.

```go
// 1. Command definition — Cobra metadata and flags, nothing else.
func newProjectGetCmd() *cobra.Command {
    c := &cobra.Command{
        Use:     "get",
        Short:   "Fetch project status and metadata",
        Long:    projectGetDesc,
        Example: projectGetExample,
        RunE:    newProjectGetCmdRun,
    }
    c.Flags().StringVarP(&projectGetFormat, "output", "o", "json", "Output format (json, yaml)")
    return c
}

// 2. RunE handler — resolve credentials, call logic, render output, log and return errors.
func newProjectGetCmdRun(cmd *cobra.Command, _ []string) error {
    cmd.SilenceErrors = true

    token, err := credentials.Resolve(cmd.Context(), credentials.ResolveOpts{
        FlagValue: cmdToken,
        EnvVar:    "FORGE_TOKEN",
        KeyName:   "api-token",
        Prompt:    "API token: ",
    })
    if err != nil {
        log.Error("resolving credentials", "err", err)
        return err
    }

    project, err := projects.Get(cmd.Context(), baseURL, token)
    if err != nil {
        log.Error("fetching project", "err", err)
        return err
    }
    if err := output.PrintJSON(cmd.OutOrStdout(), project); err != nil {
        log.Error("writing output", "err", err)
        return err
    }
    return nil
}
```

The logic lives in `internal/projects`, where it is unit tested:

```go
// internal/projects/projects.go — returns values and errors, never logs or prints.
func Get(ctx context.Context, baseURL, token string) (*Project, error) {
    // ... call API and return (*Project, error)
}
```

### Why This Pattern Matters

- **Consistent error handling** across all commands
- **Clean stdout/stderr separation** — diagnostics via `slog` on `stderr`, data via `pkg/output` on `stdout`
- **Separation of concerns** — Cobra plumbing vs. business logic
- **Testability** — logic in `internal/<command>` is unit tested; `internal/cmd` is covered by E2E
- **No untested helpers** — `internal/cmd` is excluded from unit coverage, so nothing but the two functions may live there
- **Maintainability** — uniform structure across all commands

> Read `references/project-structure.md` for the full contract and extraction triggers.
