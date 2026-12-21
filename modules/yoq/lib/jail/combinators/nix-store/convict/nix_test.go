package main

import (
	"reflect"
	"strings"
	"testing"
)

const (
	bash   = "/nix/store/0pyz2yqh3dicxn8sgiqgbvp052rxm42h-bash-5.3p20"
	glibc  = "/nix/store/3r57nrabqka34f0rscv7i167sivz3fly-glibc-2.42"
	cacert = "/nix/store/nr953iiq928zxvrxf7p5zijjza5gvimi-nss-cacert-3.131.1"
)

func TestReferenceScanner(t *testing.T) {
	contents := "#!" + bash + "/bin/bash\nexec " + glibc + "/bin/ld.so\n" +
		"not a path: 3r57nrabqka34f0rscv7i167sivz3flx\n"

	// However the contents are split up, the same references are found.
	for chunk := 1; chunk <= len(contents); chunk++ {
		scanner := newReferenceScanner([]string{bash, glibc, cacert})
		for rest := contents; rest != ""; {
			n := min(chunk, len(rest))
			scanner.Write([]byte(rest[:n]))
			rest = rest[n:]
		}
		if got, want := scanner.found(), []string{bash, glibc}; !reflect.DeepEqual(got, want) {
			t.Fatalf("in chunks of %d: found %v, want %v", chunk, got, want)
		}
	}
}

func TestRegistrationRoundTrip(t *testing.T) {
	paths := []pathInfo{
		{path: bash, narHash: "abc123", narSize: 1234, references: []string{bash, glibc}},
		{path: glibc, narHash: "def456", narSize: 5, deriver: "/nix/store/x-glibc.drv"},
	}
	var registration strings.Builder
	for _, info := range paths {
		info.write(&registration)
	}
	got, err := parseRegistration(strings.NewReader(registration.String()))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, paths) {
		t.Errorf("got %+v, want %+v", got, paths)
	}

	if _, err := parseRegistration(strings.NewReader(bash + "\nabc\n12\n\n2\n" + glibc + "\n")); err == nil {
		t.Error("a registration cut short was accepted")
	}
}
