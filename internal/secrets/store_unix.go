//go:build !darwin && !windows

package secrets

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
)

// secretTool is the store of the desktops that follow the Secret Service
// standard, reached with the command secret-tool.
type secretTool struct{}

// System returns the key store of the system.
func System() Store { return secretTool{} }

func (secretTool) Available() bool {
	_, err := exec.LookPath("secret-tool")
	return err == nil
}

func (secretTool) Get(account string) (string, error) {
	ctx, cancel := commandContext()
	defer cancel()
	out, err := exec.CommandContext(ctx, "secret-tool", "lookup", "service", service, "account", account).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(out) == 0 {
			return "", ErrNotFound
		}
		return "", err
	}
	if len(out) == 0 {
		return "", ErrNotFound
	}
	return strings.TrimRight(string(out), "\n"), nil
}

func (secretTool) Set(account, value string) error {
	ctx, cancel := commandContext()
	defer cancel()
	cmd := exec.CommandContext(ctx, "secret-tool", "store", "--label=ApCode "+account, "service", service, "account", account)
	// The key goes through the standard input, which other programs cannot see.
	cmd.Stdin = strings.NewReader(value)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if text := strings.TrimSpace(stderr.String()); text != "" {
			return errors.New(text)
		}
		return err
	}
	return nil
}

func (secretTool) Delete(account string) error {
	ctx, cancel := commandContext()
	defer cancel()
	// A key that is not there makes the command fail, and that is fine.
	_ = exec.CommandContext(ctx, "secret-tool", "clear", "service", service, "account", account).Run()
	return nil
}
