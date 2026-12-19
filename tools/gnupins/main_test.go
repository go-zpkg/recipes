package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const hexA = "0d5cd86965f869a26cf64f4b71be7b96f90a3ba8b3d74e27e8e9d9d5550f31ba"
const hexB = "1d5cd86965f869a26cf64f4b71be7b96f90a3ba8b3d74e27e8e9d9d5550f31ba"

func hcl(url string, pins string, obs ...string) string {
	return "distributable {\n  url = \"" + url + "\"\n  sha256 = {\n" + pins + "  }\n" + strings.Join(obs, "\n") + "\n}\n"
}

const bashURL = "https://ftp.gnu.org/gnu/bash/bash-{{version.raw}}.tar.gz"

func direct(hex string) string {
	return "  # pin-observation 5.3 direct https://ftp.gnu.org/gnu/bash/bash-5.3.tar.gz file=bash-5.3.tar.gz sha256=" + hex + " bytes=100 read=2026-12-19"
}

func second(url, digest string) string {
	return "  # pin-observation 5.3 second " + url + " file=bash-5.3.tar.gz " + digest + " read=2026-12-19"
}

func run(t *testing.T, files map[string]string, unchecked string) []string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, "projects", name, "package.hcl")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	u := filepath.Join(root, "unchecked.txt")
	if err := os.WriteFile(u, []byte(unchecked), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, _, err := Check(root, u)
	if err != nil {
		t.Fatal(err)
	}
	return problems
}

func TestCheck(t *testing.T) {
	pin := "    \"5.3\" = \"" + hexA + "\"\n"
	good2 := second("https://formulae.brew.sh/api/formula/bash.json", "sha256="+hexA)
	cases := []struct {
		name      string
		recipe    string
		unchecked string
		want      string // substring of the one expected problem, "" for none
	}{
		{"two observations", hcl(bashURL, pin, direct(hexA), good2), "", ""},
		{"blake2b over the direct bytes", hcl(bashURL, pin, direct(hexA),
			second("https://gitlab.archlinux.org/x/PKGBUILD", "blake2b=ab of=direct bytes=100")), "", ""},
		{"no observation, not listed", hcl(bashURL, pin), "", "no recorded second observation"},
		{"no observation, listed", hcl(bashURL, pin), "gnu.org/bash/package.hcl 5.3 # reason\n", ""},
		{"listed yet observed", hcl(bashURL, pin, direct(hexA), good2), "projects/gnu.org/bash/package.hcl 5.3 # reason\n", "remove the list entry"},
		{"listed but absent", hcl(bashURL, pin), "projects/gnu.org/bash/package.hcl 5.3 # r\nprojects/gnu.org/zzz/package.hcl 1 # r\n", "not a pinned GNU recipe version"},
		{"direct only", hcl(bashURL, pin, direct(hexA)), "", "pinned with no second observation"},
		{"second only", hcl(bashURL, pin, good2), "", "exactly one direct"},
		{"second differs from the pin", hcl(bashURL, pin, direct(hexA),
			second("https://formulae.brew.sh/api/formula/bash.json", "sha256="+hexB)), "", "differs from the pin"},
		{"direct differs from the pin", hcl(bashURL, pin, direct(hexB), good2), "", "differs from the pin"},
		{"mirror is not a second source", hcl(bashURL, pin, direct(hexA),
			second("https://ftpmirror.gnu.org/bash/bash-5.3.tar.gz", "sha256="+hexA)), "", "outside gnu.org"},
		{"direct read through a mirror", hcl(bashURL, pin,
			strings.ReplaceAll(direct(hexA), "https://ftp.gnu.org/gnu/", "https://ftpmirror.gnu.org/"), good2), "", "a direct observation reads"},
		{"repack under another name", hcl(bashURL, pin, direct(hexA),
			strings.ReplaceAll(good2, "file=bash-5.3.tar.gz", "file=bash_5.3.orig.tar.xz")), "", "not a repack"},
		{"other algorithm not tied to the bytes", hcl(bashURL, pin, direct(hexA),
			second("https://x.example/PKGBUILD", "sha512=ab")), "", "recomputed over the direct bytes"},
		{"other algorithm with another size", hcl(bashURL, pin, direct(hexA),
			second("https://x.example/PKGBUILD", "sha512=ab of=direct bytes=7")), "", "recomputed over the direct bytes"},
		{"bad date", hcl(bashURL, pin, direct(hexA), strings.ReplaceAll(good2, "2026-12-19", "yesterday")), "", "not a YYYY-MM-DD date"},
		{"non-GNU recipe is out of scope", hcl("https://example.org/x-{{version.raw}}.tar.gz", pin), "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			name := "gnu.org/bash"
			unchecked := strings.ReplaceAll(c.unchecked, "gnu.org/bash/package.hcl", "projects/gnu.org/bash/package.hcl")
			unchecked = strings.ReplaceAll(unchecked, "projects/projects/", "projects/")
			got := run(t, map[string]string{name: c.recipe}, unchecked)
			if c.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no problem, got %q", got)
				}
				return
			}
			if len(got) == 0 || !strings.Contains(strings.Join(got, "\n"), c.want) {
				t.Fatalf("want a problem containing %q, got %q", c.want, got)
			}
		})
	}
}

func TestCommand(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "projects", "gnu.org", "bash", "package.hcl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	body := hcl(bashURL, "    \"5.3\" = \""+hexA+"\"\n")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "tools", "gnupins"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tools", "gnupins", "unchecked.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := RootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--dir", root})
	if err := cmd.Execute(); err == nil {
		t.Fatalf("an unobserved GNU pin must fail, output %q", out.String())
	}
	if !strings.Contains(out.String(), "no recorded second observation") {
		t.Fatalf("output %q", out.String())
	}
}

func TestMalformedUnchecked(t *testing.T) {
	root := t.TempDir()
	u := filepath.Join(root, "u.txt")
	if err := os.WriteFile(u, []byte("projects/gnu.org/bash/package.hcl 5.3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Check(root, u); err == nil {
		t.Fatal("a list entry with no reason must be refused")
	}
}
