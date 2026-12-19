package main

import (
	"bytes"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	hcllib "github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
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
		{"dotdot in the direct path", gnuDir, body(bashURL, strings.Replace(direct(hexA), "/gnu/bash/", "/gnu/../gnu/bash/", 1), good2), "\"..\" in"},
		{"dotdot in a second path", gnuDir, body(bashURL, direct(hexA), second("https://formulae.brew.sh/api/formula/../x/bash.json", "sha256="+hexA)), "\"..\" in"},
		{"future date", gnuDir, body(bashURL, direct(hexA), strings.ReplaceAll(good2, "2026-12-19", "2030-01-01")), "in the future"},
		{"tomorrow is within the slack", gnuDir, body(bashURL, direct(hexA), strings.ReplaceAll(good2, "2026-12-19", "2026-12-20")), ""},
		{"two days ahead is not", gnuDir, body(bashURL, direct(hexA), strings.ReplaceAll(good2, "2026-12-19", "2026-12-21")), "in the future"},
		{"another github repository", gnuDir, body(bashURL, direct(hexA), second("https://raw.githubusercontent.com/evil/repo/main/x", "sha256="+hexA)), "record location"},
		{"gentoo repository", gnuDir, body(bashURL, direct(hexA), second("https://raw.githubusercontent.com/gentoo/gentoo/master/app-shells/bash/Manifest", "sha256="+hexA)), ""},
		{"nixpkgs repository, mixed case", gnuDir, body(bashURL, direct(hexA), second("https://raw.githubusercontent.com/NixOS/nixpkgs/master/x.nix", "sha256="+hexA)), ""},
		{"escaping the prefix through dots", gnuDir, body(bashURL, direct(hexA), second("https://raw.githubusercontent.com/gentoo/gentoo/../../evil/x", "sha256="+hexA)), "\"..\" in"},
		{"two clean observations", gnuDir, body(bashURL, two...), ""},
		{"dotdot that stays under the prefix", gnuDir, body(bashURL, direct(hexA), second("https://formulae.brew.sh/api/formula/../formula/bash.json", "sha256="+hexA)), "\"..\" in"},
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

// has reports whether some problem contains want.
func has(problems []string, want string) bool {
	for _, p := range problems {
		if strings.Contains(p, want) {
			return true
		}
	}
	return false
}

// TestForms: every shape of distributable zpkb accepts is gated; each case
// carries a wrong pin (the direct line reads hexB, the pin says hexA).
func TestForms(t *testing.T) {
	pin := "    \"5.3\" = \"" + hexA + "\"\n"
	obs := direct(hexB) + "\n" + second(brew, "sha256="+hexA)
	object := func(url string) string {
		return "{\n  url = \"" + url + "\"\n  sha256 = {\n" + pin + "  }\n" + obs + "\n}"
	}
	cases := []struct {
		name, dir, recipe, want string
	}{
		{"block", "gnu.org/bash", hcl(bashURL, pin, obs), "differs from the pin"},
		{"object attribute", "gnu.org/bash", "distributable = " + object(bashURL) + "\n", "differs from the pin"},
		{"list attribute", "gnu.org/bash", "distributable = [\n" + object(bashURL) + ",\n]\n", "differs from the pin"},
		{"object attribute outside gnu.org", "example.net/bash", "distributable = " + object(bashURL) + "\n", "differs from the pin"},
		{"list attribute outside gnu.org", "example.net/bash", "distributable = [\n{ url = \"https://example.net/x-{{version.raw}}.tar.gz\" },\n" + object(bashURL) + "\n]\n", "differs from the pin"},
		{"two blocks, the GNU one second", "example.net/bash", hcl("https://example.net/x-{{version.raw}}.tar.gz", pin) + hcl(bashURL, pin, obs), "differs from the pin"},
		{"two blocks in gnu.org", "gnu.org/bash", hcl(bashURL, pin, obs) + hcl(bashURL, "    \"5.4\" = \""+hexA+"\"\n"), "version 5.4 is a GNU pin with no recorded second"},
		{"list entry not an object", "gnu.org/bash", "distributable = [\"x\"]\n", "not an object"},
		{"list entry null", "gnu.org/bash", "distributable = [null]\n", "not an object"},
		{"attribute is a string", "gnu.org/bash", "distributable = \"x\"\n", "neither a block"},
		{"attribute is null", "example.net/bash", "distributable = null\n", "not a literal"},
		{"attribute is not static", "example.net/bash", "distributable = foo\n", "not a literal"},
		{"attribute url is not static", "gnu.org/bash", "distributable = { url = foo }\n", "not a literal gnupins can evaluate"},
		{"block url is not static", "gnu.org/bash", "distributable {\n  url = foo\n}\n", "not a literal string"},
		{"attribute without url", "gnu.org/bash", "distributable = { sha256 = {} }\n", "url is not a literal"},
		{"url null", "gnu.org/bash", "distributable = { url = null }\n", "url is not a literal"},
		{"sha256 not a map in an object", "gnu.org/bash", "distributable = { url = \"" + bashURL + "\", sha256 = \"x\" }\n", "not a literal map"},
		{"map entry not a string", "gnu.org/bash", "distributable = { url = \"" + bashURL + "\", sha256 = { \"5.3\" = 3 } }\n", "not a version"},
		{"sha256 not static in a block", "gnu.org/bash", "distributable {\n  url = \"" + bashURL + "\"\n  sha256 = foo\n}\n", "not a literal"},
		{"witness: no source at all", "gnu.org/bash", "name = \"bash\"\n", "no distributable source gnupins could read"},
		{"witness: unknown shape", "gnu.org/bash", "distributable = 3\n", "no distributable source gnupins could read"},
		{"witness: empty list", "gnu.org/bash", "distributable = []\n", "no distributable source gnupins could read"},
		{"no witness outside gnu.org", "example.net/bash", "name = \"x\"\n", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := run(t, map[string]string{c.dir: c.recipe}, "")
			if c.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no problem, got %v", got)
				}
				return
			}
			if !has(got, c.want) {
				t.Fatalf("want a problem containing %q, got %v", c.want, got)
			}
		})
	}
}

// TestURLSpelling: one normaliser serves the template and both observation roles.
func TestURLSpelling(t *testing.T) {
	pin := "    \"5.3\" = \"" + hexA + "\"\n"
	good2 := second(brew, "sha256="+hexA)
	body := func(d, s string) string { return hcl(bashURL, pin, d, s) }
	withDirect := func(u string) string {
		return strings.Replace(direct(hexA), "https://ftp.gnu.org/gnu/bash/bash-5.3.tar.gz", u, 1)
	}
	const dir = "gnu.org/bash"
	cases := []struct{ name, recipe, want string }{
		{"clean", body(direct(hexA), good2), ""},
		{"trailing dot host", body(withDirect("https://ftp.gnu.org./gnu/bash/bash-5.3.tar.gz"), good2), ""},
		{"upper case host", body(withDirect("https://FTP.GNU.ORG/gnu/bash/bash-5.3.tar.gz"), good2), ""},
		{"encoded host", body(withDirect("https://ftp.gnu%2Eorg/gnu/bash/bash-5.3.tar.gz"), good2), "not an https URL"},
		{"encoded dot in path", body(withDirect("https://ftp.gnu.org/gnu/bash/%2e%2e/bash/bash-5.3.tar.gz"), good2), "encoded"},
		{"encoded slash in path", body(withDirect("https://ftp.gnu.org/gnu%2Fbash/bash-5.3.tar.gz"), good2), "encoded"},
		{"double encoding", body(withDirect("https://ftp.gnu.org/gnu/bash/%252e%252e/bash-5.3.tar.gz"), good2), "encoded"},
		{"double slash", body(withDirect("https://ftp.gnu.org//gnu/bash/bash-5.3.tar.gz"), good2), "exact case"},
		{"dot segment", body(withDirect("https://ftp.gnu.org/./gnu/bash/bash-5.3.tar.gz"), good2), "exact case"},
		{"upper case path", body(withDirect("https://ftp.gnu.org/GNU/bash/bash-5.3.tar.gz"), good2), "exact case"},
		{"userinfo", body(withDirect("https://u@ftp.gnu.org/gnu/bash/bash-5.3.tar.gz"), good2), "userinfo"},
		{"query", body(withDirect("https://ftp.gnu.org/gnu/bash/bash-5.3.tar.gz?x=1"), good2), "query or fragment"},
		{"fragment", body(withDirect("https://ftp.gnu.org/gnu/bash/bash-5.3.tar.gz#x"), good2), "query or fragment"},
		{"port", body(withDirect("https://ftp.gnu.org:8443/gnu/bash/bash-5.3.tar.gz"), good2), "no port"},
		{"another project's directory", body(withDirect("https://ftp.gnu.org/gnu/gcc/bash-5.3.tar.gz"), good2), "project's own directory"},
		{"second encoded dots", body(direct(hexA), second("https://raw.githubusercontent.com/gentoo/gentoo/%252e%252e/x", "sha256="+hexA)), "encoded"},
		{"second userinfo", body(direct(hexA), second("https://u:p@formulae.brew.sh/api/formula/bash.json", "sha256="+hexA)), "userinfo"},
		{"second pull ref", body(direct(hexA), second("https://raw.githubusercontent.com/gentoo/gentoo/refs/pull/1/head/app-shells/bash/Manifest", "sha256="+hexA)), "record location"},
		{"second trailing dot host", body(direct(hexA), second("https://formulae.brew.sh./api/formula/bash.json", "sha256="+hexA)), ""},
		{"second double slash", body(direct(hexA), second("https://formulae.brew.sh//api/formula/bash.json", "sha256="+hexA)), ""},
		{"empty duplicate then a value", body(strings.Replace(direct(hexA), "bytes=100", "blake2b= blake2b="+b2A+" bytes=100", 1), good2), "appears twice"},
		{"duplicate with values", body(strings.Replace(direct(hexA), "bytes=100", "bytes=100 bytes=100", 1), good2), "appears twice"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := run(t, map[string]string{dir: c.recipe}, "")
			if c.want == "" {
				if len(got) != 0 {
					t.Fatalf("want no problem, got %v", got)
				}
				return
			}
			if !has(got, c.want) {
				t.Fatalf("want a problem containing %q, got %v", c.want, got)
			}
		})
	}
}

// TestNormalizeHost: a zone id puts a percent sign in the parsed host, and
// normalize refuses it itself, whatever the callers do with the error.
func TestNormalizeHost(t *testing.T) {
	u, err := url.Parse("https://[fe80::1%25en0]/gnu/bash/bash-5.3.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := normalize(u); err == nil || !strings.Contains(err.Error(), "percent sign in the host") {
		t.Errorf("zone id host: %v", err)
	}
}

// TestDistributableWithoutSHA256: a source with a url and no sha256 is kept,
// with no pin and no problem of its own (CheckMax reports the missing pins).
func TestDistributableWithoutSHA256(t *testing.T) {
	r := &recipe{rel: "projects/example.net/bash/package.hcl"}
	r.distributable(3, func(name string) (cty.Value, hcllib.Diagnostics, bool) {
		if name == "url" {
			return cty.StringVal(bashURL), nil, true
		}
		return cty.NilVal, nil, false
	})
	if len(r.problems) != 0 || len(r.sources) != 1 || len(r.sources[0].pins) != 0 {
		t.Errorf("problems %v, sources %+v", r.problems, r.sources)
	}
}

// TestProject: the project is the first segment under /gnu/, and "" for a
// path that names none, whatever its first segment is.
func TestProject(t *testing.T) {
	for in, want := range map[string]string{
		"/gnu/bash/bash-5.3.tar.gz":     "bash",
		"/pub/gnu/bash/bash-5.3.tar.gz": "bash",
		"/other/bash/x":                 "",
		"x/y":                           "",
	} {
		if got := project(in); got != want {
			t.Errorf("project(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestUnnormalisableTemplate: a template normalize refuses is never classed
// as non-GNU when its path reads /gnu/ or /pub/gnu/; a non-GNU one with a
// query stays outside the gate.
func TestUnnormalisableTemplate(t *testing.T) {
	pin := "    \"5.3\" = \"" + hexA + "\"\n"
	for name, u := range map[string]string{
		"query":            "https://mirrors.kernel.org/gnu/bash/bash-{{version.raw}}.tar.gz?",
		"query value":      "https://mirrors.kernel.org/gnu/bash/bash-{{version.raw}}.tar.gz?a=b",
		"fragment":         "https://mirrors.kernel.org/gnu/bash/bash-{{version.raw}}.tar.gz#x",
		"userinfo":         "https://u@mirrors.kernel.org/gnu/bash/bash-{{version.raw}}.tar.gz",
		"encoded dot":      "https://mirrors.kernel.org/gnu/bash/bash-{{version.raw}}%2etar.gz",
		"encoded slash":    "https://mirrors.kernel.org/gnu%2fbash/bash-{{version.raw}}.tar.gz",
		"double encoding":  "https://mirrors.kernel.org/gnu/bash/bash-{{version.raw}}%252etar.gz",
		"pub, query":       "https://mirrors.kernel.org/pub/gnu/bash/bash-{{version.raw}}.tar.gz?x=1",
		"double slash":     "https://mirrors.kernel.org//gnu/bash/bash-{{version.raw}}.tar.gz?x=1",
		"encoded host dot": "https://mirrors%2ekernel.org/gnu/bash/bash-{{version.raw}}.tar.gz",
		"dot dot":          "https://mirrors.kernel.org/x/../gnu/bash/bash-{{version.raw}}.tar.gz",
		"bad escape":       "https://mirrors.kernel.org/gnu/bash/bash-{{version.raw}}%zz.tar.gz",
	} {
		got := run(t, map[string]string{"example.net/bash": hcl(u, pin)}, "")
		if !has(got, "no recorded second observation") {
			t.Errorf("%s: %s: not gated: %v", name, u, got)
		}
	}
	for _, u := range []string{
		"https://example.net/dl/bash-{{version.raw}}.tar.gz?download=1",
		"https://u@example.net/dl/bash-{{version.raw}}.tar.gz#frag",
		"https://example.net/dl/bash-{{version.raw}}%2etar.gz",
		"https://example.net/gnuish/bash-{{version.raw}}.tar.gz?x=1",
		"https://example.net?file=bash-{{version.raw}}.tar.gz",  // no path at all
		"https://example.net/dl/bash-{{version.raw}}%zz.tar.gz", // unparseable
	} {
		got := run(t, map[string]string{"example.net/bash": hcl(u, pin)}, "")
		if len(got) != 0 {
			t.Errorf("%s: not a GNU recipe, got %v", u, got)
		}
	}
}

// TestGNULookingPathNoSlash: a template with no path at all is not GNU, and
// asking must not panic (an assertion, so a removed guard fails by value).
func TestGNULookingPathNoSlash(t *testing.T) {
	for _, s := range []string{"example.net", "https://example.net", "example.net?x", ""} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("gnuLookingPath(%q) panicked: %v", s, r)
				}
			}()
			if gnuLookingPath(s) {
				t.Errorf("gnuLookingPath(%q) = true, want false", s)
			}
		}()
	}
}

// TestTemplateSpelling: a url template spelled to hide gnu.org is still GNU.
func TestTemplateSpelling(t *testing.T) {
	pin := "    \"5.3\" = \"" + hexA + "\"\n"
	for _, u := range []string{
		"https://ftp.gnu.org./gnu/bash/bash-{{version.raw}}.tar.gz",
		"https://FTP.GNU.ORG/gnu/bash/bash-{{version.raw}}.tar.gz",
		"https://example.net//GNU/bash/bash-{{version.raw}}.tar.gz",
		"https://example.net/./pub/gnu/bash/bash-{{version.raw}}.tar.gz",
		"https://ftp.gnu%2Eorg/gnu/bash/bash-{{version.raw}}.tar.gz",
		"https://u@ftp.gnu.org/gnu/bash/bash-{{version.raw}}.tar.gz",
	} {
		got := run(t, map[string]string{"example.net/bash": hcl(u, pin)}, "")
		if !has(got, "no recorded second observation") {
			t.Errorf("%s: not gated: %v", u, got)
		}
	}
}
