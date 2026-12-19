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

var b2A = strings.Repeat("ab", 64)
var b2B = strings.Repeat("cd", 64)

const bashURL = "https://ftp.gnu.org/gnu/bash/bash-{{version.raw}}.tar.gz"
const brew = "https://formulae.brew.sh/api/formula/bash.json"
const arch = "https://gitlab.archlinux.org/x/PKGBUILD"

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
		{"mirror is not a second source", hcl(bashURL, pin, direct(hexA), second("https://ftpmirror.gnu.org/bash/bash-5.3.tar.gz", "sha256="+hexA)), "", "record host"},
		{"kernel.org mirror", hcl(bashURL, pin, direct(hexA), second("https://mirrors.kernel.org/gnu/bash/bash-5.3.tar.gz", "sha256="+hexA)), "", "record host"},
		{"upper case ftp host", hcl(bashURL, pin, direct(hexA), second("https://FTP.GNU.ORG/gnu/bash/bash-5.3.tar.gz", "sha256="+hexA)), "", "record host"},
		{"ftp host with a port", hcl(bashURL, pin, direct(hexA), second("https://ftp.gnu.org:443/gnu/bash/bash-5.3.tar.gz", "sha256="+hexA)), "", "record host"},
		{"unlisted host", hcl(bashURL, pin, direct(hexA), second("https://x.example/y", "sha256="+hexA)), "", "record host"},
		{"direct through a port", hcl(bashURL, pin, strings.ReplaceAll(direct(hexA), "ftp.gnu.org/", "ftp.gnu.org:443/"), good2), "", "a direct observation reads"},
		{"direct read through a mirror", hcl(bashURL, pin, strings.ReplaceAll(direct(hexA), "https://ftp.gnu.org/gnu/", "https://ftpmirror.gnu.org/"), good2), "", "a direct observation reads"},
		{"direct url another file", hcl(bashURL, pin, strings.ReplaceAll(direct(hexA), "bash-5.3.tar.gz file", "bash-5.2.tar.gz file"), good2), "", "a direct observation reads"},
		{"repack under another name", hcl(bashURL, pin, direct(hexA), strings.ReplaceAll(good2, "file=bash-5.3.tar.gz", "file=bash_5.3.orig.tar.xz")), "", "not a repack"},
		{"other algorithm with another size", hcl(bashURL, pin, direct(hexA, "blake2b="+b2A), second(arch, "sha256="+hexA+" blake2b="+b2A+" of=direct bytes=7")), "", "recomputed over the direct bytes"},
		{"other algorithm not of the direct", hcl(bashURL, pin, direct(hexA, "blake2b="+b2A), second(arch, "sha256="+hexA+" blake2b="+b2A+" bytes=100")), "", "recomputed over the direct bytes"},
		{"bad date", hcl(bashURL, pin, direct(hexA), strings.ReplaceAll(good2, "2026-12-19", "yesterday")), "", "not a YYYY-MM-DD date"},
		{"bytes zero", hcl(bashURL, pin, strings.ReplaceAll(direct(hexA), "bytes=100", "bytes=0"), good2), "", "positive integer"},
		{"direct without bytes", hcl(bashURL, pin, strings.ReplaceAll(direct(hexA), "bytes=100", ""), good2), "", "needs bytes"},
		{"non-GNU recipe is out of scope", hcl("https://example.org/x-{{version.raw}}.tar.gz", pin), "", ""},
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
		{"junk line in the map", hcl(bashURL, pin+"    \"5.4\" : \""+hexB+"\"\n", direct(hexA), good2), "", "unrecognised line in the sha256 map"},
		{"short digest in the map", hcl(bashURL, pin+"    \"5.4\" = \"abc\"\n", direct(hexA), good2), "", "unrecognised line in the sha256 map"},
		{"short digest in a one-line map", "distributable {\n  url = \"" + bashURL + "\"\n  sha256 = { \"5.3\" = \"abc\" }\n}\n", "", "not a sha256"},
		{"zero pins", "distributable {\n  url = \"" + bashURL + "\"\n  sha256 = {\n  }\n}\n", "", "no sha256 pin"},
		{"one-line map, unobserved", "distributable {\n  url = \"" + bashURL + "\"\n  sha256 = { \"5.3\" = \"" + hexA + "\" }\n}\n", "", "no recorded second observation"},
		{"one-line map, observed", "distributable {\n  url = \"" + bashURL + "\"\n  sha256 = { \"5.3\" = \"" + hexA + "\" }\n" + direct(hexA) + "\n" + good2 + "\n}\n", "", ""},
		{"one-line map with junk", "distributable {\n  url = \"" + bashURL + "\"\n  sha256 = { \"5.3\" = \"" + hexA + "\", oops }\n}\n", "", "unrecognised text"},
		{"text after the map opens", "distributable {\n  url = \"" + bashURL + "\"\n  sha256 = { oops\n    \"5.3\" = \"" + hexA + "\"\n  }\n}\n", "", "unrecognised text"},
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
