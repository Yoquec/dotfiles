package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// nixTools runs nix's own commands on the store inside the jail.
type nixTools struct {
	// The directory of the nix executables.
	bin string
}

// run runs a nix command and returns what it printed.
func (n nixTools) run(stdin io.Reader, command string, args ...string) (string, error) {
	cmd := exec.Command(filepath.Join(n.bin, command), args...)
	cmd.Stdin = stdin
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", command, strings.Join(args, " "), err, lastLine(stderr.String()))
	}
	return string(stdout), nil
}

// isValid reports whether the store knows the path.
func (n nixTools) isValid(path string) bool {
	_, err := n.run(nil, "nix-store", "--check-validity", path)
	return err == nil
}

// referrersClosure returns the paths plus everything in the store that
// depends on them, directly or not.
func (n nixTools) referrersClosure(paths []string) ([]string, error) {
	output, err := n.run(nil, "nix-store", append([]string{"--query", "--referrers-closure"}, paths...)...)
	if err != nil {
		return nil, err
	}
	return strings.Fields(output), nil
}

// deleteIgnoringLiveness deletes the paths even if nix considers them in
// use. It does consider the stale ones so: bwrap's own environment still
// names paths of the host.
func (n nixTools) deleteIgnoringLiveness(paths []string) error {
	_, err := n.run(nil, "nix-store", append([]string{"--delete", "--ignore-liveness"}, paths...)...)
	return err
}

// loadDB makes the store know the paths that registration describes.
func (n nixTools) loadDB(registration io.Reader) error {
	_, err := n.run(registration, "nix-store", "--load-db")
	return err
}

// allPaths returns every path the store knows.
func (n nixTools) allPaths() ([]pathInfo, error) {
	output, err := n.run(nil, "nix-store", "--dump-db")
	if err != nil {
		return nil, err
	}
	return parseRegistration(strings.NewReader(output))
}

// collectGarbage deletes everything unused and returns nix's summary.
func (n nixTools) collectGarbage() (string, error) {
	output, err := exec.Command(filepath.Join(n.bin, "nix-collect-garbage")).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("nix-collect-garbage: %w: %s", err, lastLine(string(output)))
	}
	return lastLine(string(output)), nil
}

// describe works out what nix needs to know about a mounted path that came
// without a description: the hash and size of its contents, and which of the
// other mounted paths it refers to.
func (n nixTools) describe(path string, mounted []string) (pathInfo, error) {
	dump := exec.Command(filepath.Join(n.bin, "nix-store"), "--dump", path)
	contents, err := dump.StdoutPipe()
	if err != nil {
		return pathInfo{}, err
	}
	if err := dump.Start(); err != nil {
		return pathInfo{}, err
	}
	hash := sha256.New()
	references := newReferenceScanner(mounted)
	size, err := io.Copy(io.MultiWriter(hash, references), contents)
	if waitErr := dump.Wait(); err == nil {
		err = waitErr
	}
	if err != nil {
		return pathInfo{}, fmt.Errorf("nix-store --dump %s: %w", path, err)
	}
	return pathInfo{
		path:       path,
		narHash:    fmt.Sprintf("%x", hash.Sum(nil)),
		narSize:    size,
		references: references.found(),
	}, nil
}

// pathInfo is what nix records about a store path.
type pathInfo struct {
	path       string
	narHash    string
	narSize    int64
	deriver    string
	references []string
}

// write appends the path in the format of `nix-store --load-db`: one value
// per line, the references preceded by their count.
func (info pathInfo) write(w io.Writer) {
	fmt.Fprintf(w, "%s\n%s\n%d\n%s\n%d\n", info.path, info.narHash, info.narSize, info.deriver, len(info.references))
	for _, reference := range info.references {
		fmt.Fprintln(w, reference)
	}
}

// parseRegistration reads paths in the format of `nix-store --dump-db`, which
// is the one write produces.
func parseRegistration(r io.Reader) ([]pathInfo, error) {
	scanner := bufio.NewScanner(r)
	next := func(what string) (string, error) {
		if !scanner.Scan() {
			return "", fmt.Errorf("registration ends where %s was expected", what)
		}
		return scanner.Text(), nil
	}

	var paths []pathInfo
	for scanner.Scan() {
		info := pathInfo{path: scanner.Text()}
		var err error
		if info.narHash, err = next("a hash"); err != nil {
			return nil, err
		}
		size, err := next("a size")
		if err != nil {
			return nil, err
		}
		if info.narSize, err = strconv.ParseInt(size, 10, 64); err != nil {
			return nil, fmt.Errorf("size of %s: %w", info.path, err)
		}
		if info.deriver, err = next("a deriver"); err != nil {
			return nil, err
		}
		count, err := next("a reference count")
		if err != nil {
			return nil, err
		}
		references, err := strconv.Atoi(count)
		if err != nil {
			return nil, fmt.Errorf("reference count of %s: %w", info.path, err)
		}
		for i := 0; i < references; i++ {
			reference, err := next("a reference")
			if err != nil {
				return nil, err
			}
			info.references = append(info.references, reference)
		}
		paths = append(paths, info)
	}
	return paths, scanner.Err()
}

// A store path is /nix/store/<hash>-<name>. Contents refer to a path by
// spelling it out, so finding the hash in them is finding a reference: this
// is how nix itself does it.
const hashLength = 32

func isHashChar(c byte) bool {
	// nix's base 32: digits and lowercase letters, without e, o, u and t.
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'z' && c != 'e' && c != 'o' && c != 'u' && c != 't'
}

// referenceScanner finds which of a set of store paths the data written to
// it refers to.
type referenceScanner struct {
	// The candidate paths, by hash.
	candidates map[string]string
	seen       map[string]bool
	// The end of the data written so far, in case a hash spans two writes.
	tail []byte
}

func newReferenceScanner(candidates []string) *referenceScanner {
	scanner := &referenceScanner{candidates: map[string]string{}, seen: map[string]bool{}}
	for _, path := range candidates {
		if name := filepath.Base(path); len(name) > hashLength {
			scanner.candidates[name[:hashLength]] = path
		}
	}
	return scanner
}

func (s *referenceScanner) Write(data []byte) (int, error) {
	window := append(s.tail, data...)
	run := 0 // how many hash characters in a row end here
	for i, c := range window {
		if !isHashChar(c) {
			run = 0
			continue
		}
		if run++; run >= hashLength {
			if path, ok := s.candidates[string(window[i+1-hashLength:i+1])]; ok {
				s.seen[path] = true
			}
		}
	}
	keep := min(len(window), hashLength-1)
	s.tail = append([]byte(nil), window[len(window)-keep:]...)
	return len(data), nil
}

// found returns the paths referred to so far, sorted.
func (s *referenceScanner) found() []string {
	paths := make([]string, 0, len(s.seen))
	for path := range s.seen {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return lines[len(lines)-1]
}
