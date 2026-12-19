package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	hcllib "github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

const hexA = "0d5cd86965f869a26cf64f4b71be7b96f90a3ba8b3d74e27e8e9d9d5550f31ba"
const hexB = "1d5cd86965f869a26cf64f4b71be7b96f90a3ba8b3d74e27e8e9d9d5550f31ba"

var b2A = strings.Repeat("ab", 64)
var b2B = strings.Repeat("cd", 64)

const bashURL = "https://ftp.gnu.org/gnu/bash/bash-{{version.raw}}.tar.gz"
const brew = "https://formulae.brew.sh/api/formula/bash.json"
const arch = "https://gitlab.archlinux.org/archlinux/packaging/packages/bash/-/raw/main/PKGBUILD"

// The clock is fixed so that the read=2026-12-19 lines stay in the past.
func init() {
	now = func() time.Time { return time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC) }
}

func hcl(url string, pins string, obs ...string) string {
	return "distributable {\n  url = \"" + url + "\"\n  sha256 = {\n" + pins + "  }\n" + strings.Join(obs, "\n") + "\n}\n"
}

// direct is a well formed direct line; extra fields follow sha256.
func direct(hex string, extra ...string) string {
	return "  # pin-observation 5.3 direct https://ftp.gnu.org/gnu/bash/bash-5.3.tar.gz file=bash-5.3.tar.gz sha256=" +
		hex + " " + strings.Join(extra, " ") + " bytes=100 read=2026-12-19"
}

func second(url, fields string) string {
	return "  # pin-observation 5.3 second " + url + " file=bash-5.3.tar.gz " + fields + " read=2026-12-19"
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
	good2 := second(brew, "sha256="+hexA)
	b2second := func(pinHex, b2 string) string {
		return second(arch, "sha256="+pinHex+" blake2b="+b2+" of=direct bytes=100")
	}
	listed := "projects/gnu.org/bash/package.hcl 5.3 " + hexA + " # reason\n"
	cases := []struct {
		name      string
		recipe    string
		unchecked string
		want      string // substring of the expected problem, "" for none
	}{
		{"two observations", hcl(bashURL, pin, direct(hexA), good2), "", ""},
		{"blake2b over the direct bytes", hcl(bashURL, pin, direct(hexA, "blake2b="+b2A), b2second(hexA, b2A)), "", ""},
		{"blake2b garbage", hcl(bashURL, pin, direct(hexA, "blake2b="+b2A), b2second(hexA, "ab")), "", "not 128 lowercase hex"},
		{"blake2b differs from the direct", hcl(bashURL, pin, direct(hexA, "blake2b="+b2A), b2second(hexA, b2B)), "", "differs from the blake2b of the direct line"},
		{"direct carries no blake2b", hcl(bashURL, pin, direct(hexA), b2second(hexA, b2A)), "", "differs from the blake2b of the direct line"},
		{"pin changed, old digests kept", hcl(bashURL, "    \"5.3\" = \""+hexB+"\"\n", direct(hexA, "blake2b="+b2A), b2second(hexA, b2A)), "", "differs from the pin"},
		{"pin and direct changed, old blake2b kept", hcl(bashURL, "    \"5.3\" = \""+hexB+"\"\n", direct(hexB, "blake2b="+b2A), b2second(hexA, b2A)), "", "second sha256"},
		{"second without sha256", hcl(bashURL, pin, direct(hexA, "blake2b="+b2A), second(arch, "blake2b="+b2A+" of=direct bytes=100")), "", "second sha256"},
		{"sha512 differs", hcl(bashURL, pin, direct(hexA, "sha512="+b2A), second(arch, "sha256="+hexA+" sha512="+b2B+" of=direct bytes=100")), "", "differs from the sha512 of the direct line"},
		{"no observation, not listed", hcl(bashURL, pin), "", "no recorded second observation"},
		{"no observation, listed", hcl(bashURL, pin), listed, ""},
		{"listed, pin changed", hcl(bashURL, "    \"5.3\" = \""+hexB+"\"\n"), listed, "digest changed without observations"},
		{"listed yet observed", hcl(bashURL, pin, direct(hexA), good2), listed, "remove the list entry"},
		{"listed but absent", hcl(bashURL, pin), listed + "projects/gnu.org/zzz/package.hcl 1 " + hexA + " # r\n", "not a pinned GNU recipe version"},
		{"direct only", hcl(bashURL, pin, direct(hexA)), "", "pinned with no second observation"},
		{"second only", hcl(bashURL, pin, good2), "", "exactly one direct"},
		{"second differs from the pin", hcl(bashURL, pin, direct(hexA), second(brew, "sha256="+hexB)), "", "differs from the pin"},
		{"direct differs from the pin", hcl(bashURL, pin, direct(hexB), good2), "", "differs from the pin"},
		{"mirror is not a second source", hcl(bashURL, pin, direct(hexA), second("https://ftpmirror.gnu.org/bash/bash-5.3.tar.gz", "sha256="+hexA)), "", "record location"},
		{"kernel.org mirror", hcl(bashURL, pin, direct(hexA), second("https://mirrors.kernel.org/gnu/bash/bash-5.3.tar.gz", "sha256="+hexA)), "", "record location"},
		{"upper case ftp host", hcl(bashURL, pin, direct(hexA), second("https://FTP.GNU.ORG/gnu/bash/bash-5.3.tar.gz", "sha256="+hexA)), "", "record location"},
		{"ftp host with a port", hcl(bashURL, pin, direct(hexA), second("https://ftp.gnu.org:443/gnu/bash/bash-5.3.tar.gz", "sha256="+hexA)), "", "record location"},
		{"unlisted host", hcl(bashURL, pin, direct(hexA), second("https://x.example/y", "sha256="+hexA)), "", "record location"},
		{"direct through a port", hcl(bashURL, pin, strings.ReplaceAll(direct(hexA), "ftp.gnu.org/", "ftp.gnu.org:443/"), good2), "", "a direct observation reads"},
		{"direct read through a mirror", hcl(bashURL, pin, strings.ReplaceAll(direct(hexA), "https://ftp.gnu.org/gnu/", "https://ftpmirror.gnu.org/"), good2), "", "a direct observation reads"},
		{"direct url another file", hcl(bashURL, pin, strings.ReplaceAll(direct(hexA), "bash-5.3.tar.gz file", "bash-5.2.tar.gz file"), good2), "", "a direct observation reads"},
		{"repack under another name", hcl(bashURL, pin, direct(hexA), strings.ReplaceAll(good2, "file=bash-5.3.tar.gz", "file=bash_5.3.orig.tar.xz")), "", "not a repack"},
		{"other algorithm with another size", hcl(bashURL, pin, direct(hexA, "blake2b="+b2A), second(arch, "sha256="+hexA+" blake2b="+b2A+" of=direct bytes=7")), "", "recomputed over the direct bytes"},
		{"other algorithm not of the direct", hcl(bashURL, pin, direct(hexA, "blake2b="+b2A), second(arch, "sha256="+hexA+" blake2b="+b2A+" bytes=100")), "", "recomputed over the direct bytes"},
		{"bad date", hcl(bashURL, pin, direct(hexA), strings.ReplaceAll(good2, "2026-12-19", "yesterday")), "", "not a YYYY-MM-DD date"},
		{"bytes zero", hcl(bashURL, pin, strings.ReplaceAll(direct(hexA), "bytes=100", "bytes=0"), good2), "", "positive integer"},
		{"direct without bytes", hcl(bashURL, pin, strings.ReplaceAll(direct(hexA), "bytes=100", ""), good2), "", "needs bytes"},
		// finding 6: malformed observation lines
		{"third role", hcl(bashURL, pin, direct(hexA), good2, "  # pin-observation 5.3 third https://x/y sha256=zz"), "", "malformed pin-observation"},
		{"truncated line", hcl(bashURL, pin, direct(hexA), good2, "  # pin-observation 5.3"), "", "malformed pin-observation"},
		{"unknown field", hcl(bashURL, pin, direct(hexA), good2+" colour=red"), "", "unknown field"},
		{"duplicate field", hcl(bashURL, pin, direct(hexA), good2+" read=2026-12-20"), "", "appears twice"},
		{"bare word field", hcl(bashURL, pin, direct(hexA), good2+" oops"), "", "not key=value"},
		{"bad sha256 digest", hcl(bashURL, pin, direct(hexA), second(brew, "sha256=zz")), "", "64 lowercase hex"},
		{"non https url", hcl(bashURL, pin, direct(hexA), second("http://formulae.brew.sh/x", "sha256="+hexA)), "", "not an https URL"},
		{"observation of an unpinned version", hcl(bashURL, pin, direct(hexA), good2, strings.ReplaceAll(good2, "5.3", "9.9")), "", "not pinned"},
		// finding 3: pins the parser used to skip
		{"pin with trailing comment", hcl(bashURL, "    \"5.3\" = \""+hexA+"\" # why\n", direct(hexA), good2), "", ""},
		{"pin with trailing comment, unobserved", hcl(bashURL, "    \"5.3\" = \""+hexA+"\" # why\n"), "", "no recorded second observation"},
		{"colon pair in the map is HCL", hcl(bashURL, pin+"    \"5.4\" : \""+hexB+"\"\n", direct(hexA), good2), "", "version 5.4 is a GNU pin with no recorded"},
		{"junk line in the map", hcl(bashURL, pin+"    oops oops\n", direct(hexA), good2), "", "not valid HCL"},
		{"short digest in the map", hcl(bashURL, pin+"    \"5.4\" = \"abc\"\n", direct(hexA), good2), "", "not a sha256"},
		{"short digest in a one-line map", "distributable {\n  url = \"" + bashURL + "\"\n  sha256 = { \"5.3\" = \"abc\" }\n}\n", "", "not a sha256"},
		{"zero pins", "distributable {\n  url = \"" + bashURL + "\"\n  sha256 = {\n  }\n}\n", "", "no sha256 pin"},
		{"one-line map, unobserved", "distributable {\n  url = \"" + bashURL + "\"\n  sha256 = { \"5.3\" = \"" + hexA + "\" }\n}\n", "", "no recorded second observation"},
		{"one-line map, observed", "distributable {\n  url = \"" + bashURL + "\"\n  sha256 = { \"5.3\" = \"" + hexA + "\" }\n" + direct(hexA) + "\n" + good2 + "\n}\n", "", ""},
		{"one-line map with junk", "distributable {\n  url = \"" + bashURL + "\"\n  sha256 = { \"5.3\" = \"" + hexA + "\", oops }\n}\n", "", "not valid HCL"},
		{"text after the map opens", "distributable {\n  url = \"" + bashURL + "\"\n  sha256 = { oops\n    \"5.3\" = \"" + hexA + "\"\n  }\n}\n", "", "not valid HCL"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := run(t, map[string]string{"gnu.org/bash": c.recipe}, c.unchecked)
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

// TestFollowUp covers the gaps #448 left: real HCL (A), what makes a recipe
// GNU (B), loose fields (C). Each case fails on the gate as merged.
func TestFollowUp(t *testing.T) {
	pin := "    \"5.3\" = \"" + hexA + "\"\n"
	good2 := second(brew, "sha256="+hexA)
	two := []string{direct(hexA), good2}
	body := func(url string, obs ...string) string { return hcl(url, pin, obs...) }
	const gnuDir = "gnu.org/bash"
	cases := []struct {
		name, dir, recipe, want string
	}{
		// A: the header is read as HCL
		{"indented header", gnuDir, "  distributable {\n  url = \"" + bashURL + "\"\n  sha256 = {\n" + pin + "  }\n}\n", "no recorded second observation"},
		{"comment after the header", gnuDir, "distributable { # x\n  url = \"" + bashURL + "\"\n  sha256 = {\n" + pin + "  }\n}\n", "no recorded second observation"},
		{"header on one line with a map", gnuDir, "distributable {\n  sha256 = {\n" + pin + "  }\n  url = \"" + bashURL + "\"\n}\n", "no recorded second observation"},
		{"unterminated block", gnuDir, "distributable {\n  url = \"" + bashURL + "\"\n", "not valid HCL"},
		{"block comment observation", gnuDir, body(bashURL, direct(hexA), "  /* pin-observation 5.3 second "+brew+" file=bash-5.3.tar.gz sha256="+hexA+" read=2026-12-19 */"), "malformed pin-observation"},
		{"slash comment observation", gnuDir, body(bashURL, strings.Replace(direct(hexA), "#", "//", 1), good2), ""},
		{"url that is not a literal", gnuDir, "distributable {\n  url = foo\n  sha256 = {\n" + pin + "  }\n}\n", "not a literal string"},
		{"sha256 that is not a map", gnuDir, "distributable {\n  url = \"" + bashURL + "\"\n  sha256 = \"" + hexA + "\"\n}\n", "not a literal map"},
		// B: what makes a recipe GNU
		{"savannah host", "example.org/bash", body("https://download.savannah.gnu.org/releases/bash/bash-{{version.raw}}.tar.gz"), "no recorded second observation"},
		{"ftpmirror host", "example.org/bash", body("https://ftpmirror.gnu.org/bash/bash-{{version.raw}}.tar.gz"), "no recorded second observation"},
		{"kernel.org gnu mirror", "example.org/bash", body("https://mirrors.kernel.org/gnu/bash/bash-{{version.raw}}.tar.gz"), "no recorded second observation"},
		{"pub/gnu mirror", "example.org/bash", body("https://mirror.example.net/pub/gnu/bash/bash-{{version.raw}}.tar.gz"), "no recorded second observation"},
		{"under projects/gnu.org", gnuDir, body("https://example.net/bash-{{version.raw}}.tar.gz"), "no recorded second observation"},
		{"outside the gate: plain upstream", "example.org/bash", body("https://example.org/bash-{{version.raw}}.tar.gz"), ""},
		{"outside the gate: no distributable", "example.org/bash", "name = \"x\"\n", ""},
		// C: loose fields
		{"dotdot in the direct path", gnuDir, body(bashURL, strings.Replace(direct(hexA), "/gnu/bash/", "/gnu/../gnu/bash/", 1), good2), "no \"..\""},
		{"dotdot in a second path", gnuDir, body(bashURL, direct(hexA), second("https://formulae.brew.sh/api/formula/../x/bash.json", "sha256="+hexA)), "record location"},
		{"future date", gnuDir, body(bashURL, direct(hexA), strings.ReplaceAll(good2, "2026-12-19", "2030-01-01")), "in the future"},
		{"tomorrow is within the slack", gnuDir, body(bashURL, direct(hexA), strings.ReplaceAll(good2, "2026-12-19", "2026-12-20")), ""},
		{"two days ahead is not", gnuDir, body(bashURL, direct(hexA), strings.ReplaceAll(good2, "2026-12-19", "2026-12-21")), "in the future"},
		{"another github repository", gnuDir, body(bashURL, direct(hexA), second("https://raw.githubusercontent.com/evil/repo/main/x", "sha256="+hexA)), "record location"},
		{"gentoo repository", gnuDir, body(bashURL, direct(hexA), second("https://raw.githubusercontent.com/gentoo/gentoo/master/app-shells/bash/Manifest", "sha256="+hexA)), ""},
		{"nixpkgs repository, mixed case", gnuDir, body(bashURL, direct(hexA), second("https://raw.githubusercontent.com/NixOS/nixpkgs/master/x.nix", "sha256="+hexA)), ""},
		{"escaping the prefix through dots", gnuDir, body(bashURL, direct(hexA), second("https://raw.githubusercontent.com/gentoo/gentoo/../../evil/x", "sha256="+hexA)), "record location"},
		{"two clean observations", gnuDir, body(bashURL, two...), ""},
		{"dotdot that stays under the prefix", gnuDir, body(bashURL, direct(hexA), second("https://formulae.brew.sh/api/formula/../formula/bash.json", "sha256="+hexA)), "record location"},
		{"second through a port", gnuDir, body(bashURL, direct(hexA), second("https://formulae.brew.sh:8443/api/formula/bash.json", "sha256="+hexA)), "record location"},
		{"unparsable url naming gnu.org", "example.org/bash", body("https://bad host.gnu.org/x-{{version.raw}}.tar.gz"), "no recorded second observation"},
		{"unparsable url, not GNU", "example.org/bash", body("https://bad host.example.org/x-{{version.raw}}.tar.gz"), ""},
		{"distributable without sha256", gnuDir, "distributable {\n  url = \"" + bashURL + "\"\n}\n", "no sha256 pin"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := run(t, map[string]string{c.dir: c.recipe}, "")
			if c.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no problem, got %q", got)
				}
				return
			}
			if !strings.Contains(strings.Join(got, "\n"), c.want) {
				t.Fatalf("want a problem containing %q, got %q", c.want, got)
			}
		})
	}
}

func TestLexFailure(t *testing.T) {
	old := lex
	defer func() { lex = old }()
	lex = func([]byte, string, hcllib.Pos) (hclsyntax.Tokens, hcllib.Diagnostics) {
		return nil, hcllib.Diagnostics{{Severity: hcllib.DiagError, Summary: "forced", Subject: &hcllib.Range{}}}
	}
	got := run(t, map[string]string{"gnu.org/bash": hcl(bashURL, "    \"5.3\" = \""+hexA+"\"\n")}, "")
	if !strings.Contains(strings.Join(got, "\n"), "not valid HCL: ") {
		t.Fatalf("got %q", got)
	}
}

func TestMax(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "projects", "gnu.org", "bash", "package.hcl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(hcl(bashURL, "    \"5.3\" = \""+hexA+"\"\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	u := filepath.Join(root, "u.txt")
	if err := os.WriteFile(u, []byte("projects/gnu.org/bash/package.hcl 5.3 "+hexA+" # r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for max, want := range map[int]bool{-1: false, 0: true, 1: false, 2: false} {
		got, _, err := CheckMax(root, u, max)
		if err != nil {
			t.Fatal(err)
		}
		if (len(got) > 0) != want {
			t.Fatalf("max %d: problems %q", max, got)
		}
		if want && !strings.Contains(got[0], "ceiling is 0") {
			t.Fatalf("max %d: %q", max, got)
		}
	}
}

func TestCommand(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "projects", "gnu.org", "bash", "package.hcl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(hcl(bashURL, "    \"5.3\" = \""+hexA+"\"\n")), 0o644); err != nil {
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
	// listed with its digest: passes
	if err := os.WriteFile(filepath.Join(root, "tools", "gnupins", "unchecked.txt"),
		[]byte("projects/gnu.org/bash/package.hcl 5.3 "+hexA+" # r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd = RootCmd()
	out.Reset()
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--dir", root, "--max-unchecked", "1"})
	if err := cmd.Execute(); err != nil || !strings.Contains(out.String(), "ok: 1 GNU pin(s)") {
		t.Fatalf("err %v out %q", err, out.String())
	}
}

func TestExecuteNamesTheError(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "projects", "gnu.org", "bash"), 0o755); err != nil {
		t.Fatal(err)
	}
	absent := filepath.Join(root, "absent.txt")
	cmd := RootCmd()
	var out, errb bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetArgs([]string{"--dir", root, "--unchecked", absent})
	if code := execute(cmd); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if !strings.HasPrefix(errb.String(), "gnupins: ") || !strings.Contains(errb.String(), absent) {
		t.Fatalf("stderr must name the file and the error, got %q", errb.String())
	}
	cmd = RootCmd()
	errb.Reset()
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetArgs([]string{"--nope"})
	if code := execute(cmd); code != 1 || !strings.Contains(errb.String(), "--nope") {
		t.Fatalf("bad flag: stderr %q", errb.String())
	}
	cmd = RootCmd()
	errb.Reset()
	cmd.SetOut(&out)
	cmd.SetErr(&errb)
	cmd.SetArgs([]string{"--dir", root, "--unchecked", filepath.Join(root, "empty.txt")})
	if err := os.WriteFile(filepath.Join(root, "empty.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if code := execute(cmd); code != 0 || errb.Len() != 0 {
		t.Fatalf("clean run: exit %d stderr %q", code, errb.String())
	}
}

func TestMainExit(t *testing.T) {
	old := osExit
	defer func() { osExit = old }()
	got := -1
	osExit = func(c int) { got = c }
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()
	os.Args = []string{"gnupins", "--dir", filepath.Join(t.TempDir(), "absent")}
	main()
	if got != 1 {
		t.Fatalf("exit %d", got)
	}
}

func TestMalformedUnchecked(t *testing.T) {
	for name, line := range map[string]string{
		"no reason":          "projects/gnu.org/bash/package.hcl 5.3 " + hexA + "\n",
		"empty reason":       "projects/gnu.org/bash/package.hcl 5.3 " + hexA + " #   \n",
		"no digest":          "projects/gnu.org/bash/package.hcl 5.3 # reason\n",
		"short digest":       "projects/gnu.org/bash/package.hcl 5.3 abc # reason\n",
		"four words":         "projects/gnu.org/bash/package.hcl 5.3 " + hexA + " extra # reason\n",
		"valid with comment": "# a comment\n\nprojects/gnu.org/bash/package.hcl 5.3 " + hexA + " # reason\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, "projects"), 0o755); err != nil {
				t.Fatal(err)
			}
			u := filepath.Join(root, "u.txt")
			if err := os.WriteFile(u, []byte(line), 0o644); err != nil {
				t.Fatal(err)
			}
			_, _, err := Check(root, u)
			if name == "valid with comment" {
				if err != nil {
					t.Fatalf("a valid list was refused: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "<sha256 of the pin> # <reason>") {
				t.Fatalf("want the format error, got %v", err)
			}
		})
	}
}

func TestUnreadable(t *testing.T) {
	pin := "    \"5.3\" = \"" + hexA + "\"\n"
	setup := func(t *testing.T) (root, u string) {
		root = t.TempDir()
		u = filepath.Join(root, "u.txt")
		if err := os.WriteFile(u, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		return root, u
	}
	t.Run("missing unchecked list", func(t *testing.T) {
		root, _ := setup(t)
		if err := os.MkdirAll(filepath.Join(root, "projects"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, _, err := Check(root, filepath.Join(root, "absent.txt")); err == nil {
			t.Fatal("a missing unchecked list must be an error")
		}
	})
	t.Run("missing projects directory", func(t *testing.T) {
		root, u := setup(t)
		if _, _, err := Check(root, u); err == nil {
			t.Fatal("a root without projects/ must be an error")
		}
	})
	t.Run("unreadable recipe", func(t *testing.T) {
		root, u := setup(t)
		p := filepath.Join(root, "projects", "gnu.org", "bash", "package.hcl")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(hcl(bashURL, pin)), 0o000); err != nil {
			t.Fatal(err)
		}
		if f, err := os.Open(p); err == nil {
			f.Close()
			t.Skip("file permissions are not enforced (running as root)")
		}
		_, _, err := Check(root, u)
		if err == nil || !strings.Contains(err.Error(), "package.hcl") {
			t.Fatalf("an unreadable recipe must be an error naming the file, got %v", err)
		}
	})
	t.Run("unreadable directory", func(t *testing.T) {
		root, u := setup(t)
		d := filepath.Join(root, "projects", "locked")
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(d, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(d, 0o755) })
		if _, err := os.ReadDir(d); err == nil {
			t.Skip("directory permissions are not enforced (running as root)")
		}
		if _, _, err := Check(root, u); err == nil {
			t.Fatal("an unreadable directory must be an error")
		}
	})
}

func TestVerifyEdges(t *testing.T) {
	pin := "    \"5.3\" = \"" + hexA + "\"\n"
	good2 := second(brew, "sha256="+hexA)
	t.Run("url variable that cannot be expanded", func(t *testing.T) {
		got := run(t, map[string]string{"gnu.org/bash": hcl("https://ftp.gnu.org/gnu/bash/bash-{{version.major}}.tar.gz", pin, direct(hexA), good2)}, "")
		if !strings.Contains(strings.Join(got, "\n"), "cannot expand") {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("two direct observations", func(t *testing.T) {
		got := run(t, map[string]string{"gnu.org/bash": hcl(bashURL, pin, direct(hexA), direct(hexA), good2)}, "")
		if !strings.Contains(strings.Join(got, "\n"), "have 2") {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("no direct observation", func(t *testing.T) {
		got := run(t, map[string]string{"gnu.org/bash": hcl(bashURL, pin, good2)}, "")
		if !strings.Contains(strings.Join(got, "\n"), "have 0") {
			t.Fatalf("got %q", got)
		}
	})
}
