//go:build darwin

package secrets

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
)

// keychain is the Keychain of macOS, reached with the command security.
type keychain struct{}

// System returns the key store of the system.
func System() Store { return keychain{} }

func (keychain) Available() bool {
	_, err := exec.LookPath("security")
	return err == nil
}

func (keychain) Get(account string) (string, error) {
	ctx, cancel := commandContext()
	defer cancel()
	out, err := exec.CommandContext(ctx, "security", "find-generic-password", "-s", service, "-a", account, "-w").Output()
	if err != nil {
		var exit *exec.ExitError
		// The status 44 is an item that is not there.
		if errors.As(err, &exit) && exit.ExitCode() == 44 {
			return "", ErrNotFound
		}
		return "", err
	}
	return strings.TrimRight(string(out), "\n"), nil
}

// Set stores the key. The command takes it as an argument, so another program
// of the same user could see it while the command runs.
func (keychain) Set(account, value string) error {
	ctx, cancel := commandContext()
	defer cancel()
	cmd := exec.CommandContext(ctx, "security", "add-generic-password", "-U", "-s", service, "-a", account, "-w", value)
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

func (keychain) Delete(account string) error {
	ctx, cancel := commandContext()
	defer cancel()
	err := exec.CommandContext(ctx, "security", "delete-generic-password", "-s", service, "-a", account).Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 44 {
		return nil
	}
	return err
}
