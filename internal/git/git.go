// Package git reads the state of a repository through the installed git
// executable.
package git

import (
	"context"
	"os"
	"os/exec"
	"strings"
)

// The letters of the state of a file.
const (
	Modified  = 'M'
	Added     = 'A'
	Deleted   = 'D'
	Renamed   = 'R'
	Unmerged  = 'U'
	Untracked = '?'
)

// run runs git inside dir and returns its output. The file system monitor is
// turned off, because a repository could use it to run any program, and no
// optional lock is taken, to not disturb the user's own git commands.
func run(ctx context.Context, dir string, args ...string) (string, error) {
	args = append([]string{"-c", "core.fsmonitor=false", "-C", dir}, args...)
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	return string(out), err
}

// Status returns the state of the changed files under dir, by their path
// relative to dir with forward slashes. The path of an untracked folder ends
// with a slash. It fails when git is missing or dir is not in a repository.
func Status(ctx context.Context, dir string) (map[string]byte, error) {
	prefix, err := run(ctx, dir, "rev-parse", "--show-prefix")
	if err != nil {
		return nil, err
	}
	out, err := run(ctx, dir, "status", "--porcelain=v2", "-z", "--untracked-files=normal", "--", ".")
	if err != nil {
		return nil, err
	}
	return parseStatus(out, strings.TrimRight(prefix, "\r\n")), nil
}

// parseStatus reads the output of "status --porcelain=v2 -z". The paths are
// relative to the root of the repository, and prefix is the folder wanted.
func parseStatus(out, prefix string) map[string]byte {
	status := make(map[string]byte)
	records := strings.Split(out, "\x00")
	for i := 0; i < len(records); i++ {
		record := records[i]
		if len(record) < 3 {
			continue
		}

		// The number of fields before the path, by kind of record.
		var fields int
		switch record[0] {
		case '1':
			fields = 8
		case '2':
			fields = 9
			i++ // The next record is the original path.
		case 'u':
			fields = 10
		case '?':
			fields = 1
		default:
			continue
		}
		parts := strings.SplitN(record, " ", fields+1)
		if len(parts) <= fields {
			continue
		}
		path, ok := strings.CutPrefix(parts[fields], prefix)
		if !ok || path == "" {
			continue
		}

		switch record[0] {
		case '?':
			status[path] = Untracked
		case 'u':
			status[path] = Unmerged
		default:
			// The state of the working tree, or else of the index.
			xy := parts[1]
			letter := xy[1]
			if letter == '.' {
				letter = xy[0]
			}
			status[path] = letter
		}
	}
	return status
}
