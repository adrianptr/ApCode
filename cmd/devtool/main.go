// Command devtool runs the checks of the repository and builds the release
// archives, on the developer's machine. It is not part of the releases.
//
// Run it from the root of the repository:
//
//	go run ./cmd/devtool check
//	go run ./cmd/devtool guide
//	go run ./cmd/devtool changelog
//	go run ./cmd/devtool release 1.0.0
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/aptecstudio/apcode/internal/app"
	"github.com/aptecstudio/apcode/internal/version"
)

const usage = `usage: go run ./cmd/devtool <command>

commands:
  check              format, vet and test, then vet for every release system
  guide              write docs/USER_GUIDE.md from the help of the program
  changelog          write CHANGELOG.md from the changelog of the program
  release <version>  run check and write the release archives to dist/;
                     the version must be the one in the file VERSION
`

const versionVariable = "github.com/aptecstudio/apcode/internal/version.Version"

// targets lists the systems of the releases.
var targets = []struct{ os, arch string }{
	{"linux", "amd64"}, {"linux", "arm64"},
	{"darwin", "amd64"}, {"darwin", "arm64"},
	{"windows", "amd64"}, {"windows", "arm64"},
}

var versionFormat = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?$`)

// file is one entry of a release archive.
type file struct {
	name string
	mode int64
	data []byte
}

func main() {
	var err error
	switch args := os.Args[1:]; {
	case len(args) == 1 && args[0] == "check":
		err = check()
	case len(args) == 1 && args[0] == "guide":
		err = writeGuide()
	case len(args) == 1 && args[0] == "changelog":
		err = writeChangelog()
	case len(args) == 2 && args[0] == "release":
		err = release(args[1])
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "devtool:", err)
		os.Exit(1)
	}
}

// command prepares a command that shows its output. The env entries are added
// to the environment.
func command(env []string, name string, args ...string) *exec.Cmd {
	if len(env) > 0 {
		fmt.Println(strings.Join(env, " "), name, strings.Join(args, " "))
	} else {
		fmt.Println(name, strings.Join(args, " "))
	}
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd
}

// crossEnv returns the environment that builds for another system.
func crossEnv(goos, goarch string) []string {
	return []string{"CGO_ENABLED=0", "GOOS=" + goos, "GOARCH=" + goarch}
}

// guidePath is the user guide, generated from the help of the program.
const guidePath = "docs/USER_GUIDE.md"

// writeGuide writes the user guide.
func writeGuide() error {
	text, err := app.GuideMarkdown()
	if err != nil {
		return err
	}
	return os.WriteFile(guidePath, []byte(text), 0o644)
}

// checkGuide reports a user guide that does not match the help of the program.
func checkGuide() error {
	want, err := app.GuideMarkdown()
	if err != nil {
		return err
	}
	have, err := os.ReadFile(guidePath)
	if err != nil || string(have) != want {
		return fmt.Errorf("%s is not up to date: run go run ./cmd/devtool guide", guidePath)
	}
	return nil
}

// changelogPath is the changelog, generated from the one of the program.
const changelogPath = "CHANGELOG.md"

// writeChangelog writes the changelog.
func writeChangelog() error {
	return os.WriteFile(changelogPath, []byte(version.ChangelogMarkdown()), 0o644)
}

// checkChangelog reports a changelog that does not match the one of the
// program.
func checkChangelog() error {
	have, err := os.ReadFile(changelogPath)
	if err != nil || string(have) != version.ChangelogMarkdown() {
		return fmt.Errorf("%s is not up to date: run go run ./cmd/devtool changelog", changelogPath)
	}
	return nil
}

func check() error {
	var unformatted bytes.Buffer
	gofmt := command(nil, "gofmt", "-l", ".")
	gofmt.Stdout = &unformatted
	if err := gofmt.Run(); err != nil {
		return fmt.Errorf("gofmt: %w", err)
	}
	if unformatted.Len() > 0 {
		return fmt.Errorf("files not formatted:\n%s", unformatted.String())
	}

	if err := checkGuide(); err != nil {
		return err
	}
	if err := checkChangelog(); err != nil {
		return err
	}
	if err := command(nil, "go", "vet", "./...").Run(); err != nil {
		return fmt.Errorf("go vet: %w", err)
	}
	if err := command(nil, "go", "test", "./...").Run(); err != nil {
		return fmt.Errorf("go test: %w", err)
	}

	// The tests only run here, but vet also compiles the code and the tests
	// of the other systems.
	for _, t := range targets {
		if err := command(crossEnv(t.os, t.arch), "go", "vet", "./...").Run(); err != nil {
			return fmt.Errorf("go vet for %s/%s: %w", t.os, t.arch, err)
		}
	}
	return nil
}

func release(number string) error {
	if !versionFormat.MatchString(number) {
		return fmt.Errorf("invalid version %q, want a form such as 1.0.0", number)
	}
	if file := version.File(); number != file {
		return fmt.Errorf("version %q is not the one in the file VERSION (%q)", number, file)
	}
	status, err := exec.Command("git", "status", "--porcelain").Output()
	if err != nil {
		return fmt.Errorf("git status: %w", err)
	}
	if len(status) > 0 {
		return errors.New("there are uncommitted changes")
	}
	if err := check(); err != nil {
		return err
	}

	// The language packs go in the archives, to be installed from the settings.
	packs, err := filepath.Glob(filepath.Join("locales", "*.json"))
	if err != nil {
		return err
	}
	var documents []file
	for _, name := range append([]string{"LICENSE", "README.md", changelogPath, guidePath}, packs...) {
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		documents = append(documents, file{name: filepath.ToSlash(name), mode: 0o644, data: data})
	}

	// Old archives must not end up among the files to upload.
	if err := os.RemoveAll("dist"); err != nil {
		return err
	}
	if err := os.Mkdir("dist", 0o755); err != nil {
		return err
	}
	build, err := os.MkdirTemp("", "apcode-release-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(build)

	var checksums strings.Builder
	for _, t := range targets {
		name := fmt.Sprintf("apcode-%s-%s-%s", number, t.os, t.arch)
		binary, pack, extension := "apcode", writeTarGz, ".tar.gz"
		if t.os == "windows" {
			binary, pack, extension = "apcode.exe", writeZip, ".zip"
		}

		path := filepath.Join(build, name, binary)
		ldflags := "-s -w -X " + versionVariable + "=" + number
		cmd := command(crossEnv(t.os, t.arch), "go", "build", "-trimpath",
			"-ldflags", ldflags, "-o", path, "./cmd/apcode")
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("build for %s/%s: %w", t.os, t.arch, err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		// The modes are set here, because some file systems lose them.
		files := append([]file{{name: binary, mode: 0o755, data: data}}, documents...)
		var archive bytes.Buffer
		if err := pack(&archive, name, files); err != nil {
			return fmt.Errorf("archive %s: %w", name, err)
		}
		if err := os.WriteFile(filepath.Join("dist", name+extension), archive.Bytes(), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(&checksums, "%x  %s\n", sha256.Sum256(archive.Bytes()), name+extension)
	}

	if err := os.WriteFile(filepath.Join("dist", "checksums.txt"), []byte(checksums.String()), 0o644); err != nil {
		return err
	}
	fmt.Println("release files written to dist/")
	return nil
}

// writeTarGz writes the files inside the directory dir of a compressed tar
// archive.
func writeTarGz(w io.Writer, dir string, files []file) error {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	now := time.Now()
	for _, f := range files {
		header := &tar.Header{
			Name:    dir + "/" + f.name,
			Mode:    f.mode,
			Size:    int64(len(f.data)),
			ModTime: now,
		}
		if err := tw.WriteHeader(header); err != nil {
			return err
		}
		if _, err := tw.Write(f.data); err != nil {
			return err
		}
	}
	return errors.Join(tw.Close(), gz.Close())
}

// writeZip writes the files inside the directory dir of a zip archive.
func writeZip(w io.Writer, dir string, files []file) error {
	zw := zip.NewWriter(w)
	now := time.Now()
	for _, f := range files {
		header := &zip.FileHeader{Name: dir + "/" + f.name, Method: zip.Deflate, Modified: now}
		header.SetMode(os.FileMode(f.mode))
		entry, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		if _, err := entry.Write(f.data); err != nil {
			return err
		}
	}
	return zw.Close()
}
