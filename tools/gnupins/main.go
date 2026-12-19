// Command gnupins refuses a GNU source pin that rests on one observation.
//
// A recipe whose distributable is a GNU archive may pin its sha256 only if the
// recipe records TWO independent observations of that same file, written as
// comment lines in the file:
//
//	# pin-observation <version> direct <url> file=<name> sha256=<hex> [blake2b=<hex128>] [sha512=<hex128>] bytes=<n> read=<date>
//	# pin-observation <version> second <url> file=<name> sha256=<hex> read=<date>
//	# pin-observation <version> second <url> file=<name> sha256=<hex> blake2b=<hex128> of=direct bytes=<n> read=<date>
//
// "direct" is a fetch from https://ftp.gnu.org/gnu/ (the exact host, no port,
// no mirror, no ".." in the path). "second" is an independent record of the
// SAME file (same name, same compression), never a repack, from one of the
// record locations in secondPrefixes (a host AND a path prefix: a whole host
// such as raw.githubusercontent.com is not a record). The signature plays no
// part. A read date may not lie in the future (one day of slack covers the time
// zone).
//
// A second record that publishes another algorithm (blake2b, sha512) counts
// only when the direct line carries the same digest, computed from the bytes
// that were fetched, and both are well formed (128 lowercase hex digits);
// every second record also names the sha256 the pin has, so a pin change has
// to be written into every line.
//
// RECIPES ARE READ AS HCL (github.com/hashicorp/hcl/v2, native syntax), the
// way zpkb reads them: the distributable block and its url and sha256 attributes
// come from the syntax tree, the observations from the comment tokens, so a
// header written as `distributable { # note` or indented is read the same.
//
// WHAT MAKES A RECIPE GNU. Any recipe with a distributable block that (a) lives
// under projects/gnu.org/, or (b) whose url host is gnu.org or a subdomain of
// it, or (c) whose url path begins /gnu/ or /pub/gnu/ (the layout of the GNU
// mirrors, e.g. mirrors.kernel.org/gnu/). Moving a GNU url to a mirror
// therefore keeps the recipe under the gate. NOT covered: a recipe outside
// projects/gnu.org/ whose url is a mirror with another layout, a GNU project
// published only through git or a forge, and a url that is not a literal string.
//
// WHAT THIS DOES NOT COVER. The gate reads comments; it holds no archive, so
// it cannot recompute a digest, reach a host, or tell a true record from one
// written to match. It catches a pin edited without its records, a record that
// disagrees with another, a record of another file, from a GNU mirror, or
// badly formed. It does not catch someone who edits the pin and every record
// together; that needs a job that re-fetches and re-hashes.
//
// A GNU recipe version that carries no observations must be named in the
// unchecked list, with the sha256 it has and a reason: changing the pin
// of a listed version fails. The list cannot be forced to shrink offline;
// --max-unchecked sets a ceiling (kept in CI, a file apart), so adding an
// entry takes a visible edit there. A swap inside the ceiling (observations
// deleted from one recipe, another recipe's entry removed) is not detected.
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	hcllib "github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/spf13/cobra"
	"github.com/zclconf/go-cty/cty"
)

var osExit = os.Exit

// now is the clock, replaced by tests.
var now = time.Now

// lex is the tokenizer, replaced by a test that forces its failure (the parse
// that precedes it lexes the same bytes, so it cannot fail otherwise).
var lex = hclsyntax.LexConfig

var (
	laxObsRe = regexp.MustCompile(`^\s*(?:#|//|/\*)\s*pin-observation\b`)
	obsRe    = regexp.MustCompile(`^\s*(?:#|//)\s*pin-observation\s+(\S+)\s+(direct|second)\s+(\S+)\s+(\S.*?)\s*$`)
	sha256Re = regexp.MustCompile(`^[0-9a-f]{64}$`)
	sha512Re = regexp.MustCompile(`^[0-9a-f]{128}$`)
	mirrorRe = regexp.MustCompile(`^(?:/pub)?/gnu/`)
)

// directHost is the only host a direct observation may name.
const directHost = "ftp.gnu.org"

// secondPrefixes are the record locations a second observation may come from,
// as lowercase host+path prefixes: each publishes a digest of the file. None
// serves a GNU mirror's bytes.
var secondPrefixes = []string{
	"formulae.brew.sh/api/formula/",
	"raw.githubusercontent.com/gentoo/gentoo/",
	"raw.githubusercontent.com/nixos/nixpkgs/",
	"gitlab.archlinux.org/archlinux/packaging/packages/",
	"gitweb.gentoo.org/repo/gentoo.git/",
	"sources.debian.org/src/",
	"src.fedoraproject.org/rpms/",
	"packages.fedoraproject.org/pkgs/",
}

var knownFields = map[string]bool{"file": true, "sha256": true, "blake2b": true, "sha512": true, "bytes": true, "of": true, "read": true}

type observation struct {
	version, role string
	url           *url.URL
	fields        map[string]string
	line          int
}

type recipe struct {
	rel      string
	template string
	hasDist  bool
	pins     map[string]string
	obs      map[string][]observation
	problems []string
}

type entry struct{ sha, reason string }

func main() {
	osExit(execute(RootCmd()))
}

// execute runs the command and names any error on stderr.
func execute(cmd *cobra.Command) int {
	if err := cmd.Execute(); err != nil {
		fmt.Fprintln(cmd.ErrOrStderr(), "gnupins:", err)
		return 1
	}
	return 0
}

// RootCmd builds the command.
func RootCmd() *cobra.Command {
	var dir, unchecked string
	maxUnchecked := -1
	cmd := &cobra.Command{
		Use:           "gnupins",
		Short:         "refuse a GNU source pin recorded from one observation only",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			problems, n, err := CheckMax(dir, unchecked, maxUnchecked)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			for _, p := range problems {
				fmt.Fprintln(out, p)
			}
			if len(problems) > 0 {
				return fmt.Errorf("%d problem(s) in %d GNU pin(s)", len(problems), n)
			}
			fmt.Fprintf(out, "ok: %d GNU pin(s) checked\n", n)
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "repository root holding projects/")
	cmd.Flags().StringVar(&unchecked, "unchecked", "", "unchecked list (default <dir>/tools/gnupins/unchecked.txt)")
	cmd.Flags().IntVar(&maxUnchecked, "max-unchecked", -1, "ceiling for the number of unchecked entries (-1: none)")
	return cmd
}

// isGNU says whether a recipe is under the gate; see the package doc.
func isGNU(rel, template string) bool {
	if strings.HasPrefix(rel, "projects/gnu.org/") {
		return true
	}
	u, err := url.Parse(template)
	if err != nil {
		return strings.Contains(strings.ToLower(template), "gnu.org")
	}
	host := strings.ToLower(u.Hostname())
	return host == "gnu.org" || strings.HasSuffix(host, ".gnu.org") || mirrorRe.MatchString(u.Path)
}

func (r *recipe) problem(n int, format string, a ...any) {
	r.problems = append(r.problems, fmt.Sprintf("%s:%d: %s", r.rel, n, fmt.Sprintf(format, a...)))
}

// addPin records one pin, refusing a digest that is not 64 lowercase hex.
func (r *recipe) addPin(n int, version, digest string) {
	if !sha256Re.MatchString(digest) {
		r.problem(n, "pin %q = %q is not a sha256 (64 lowercase hex digits)", version, digest)
		return
	}
	r.pins[version] = digest
}

// stringAttr evaluates a literal string attribute.
func (r *recipe) distributable(b *hclsyntax.Block) {
	r.hasDist = true
	if a, ok := b.Body.Attributes["url"]; ok {
		v, diags := a.Expr.Value(nil)
		if diags.HasErrors() || v.Type() != cty.String || !v.IsKnown() || v.IsNull() {
			r.problem(a.SrcRange.Start.Line, "url is not a literal string gnupins can read")
		} else if r.template == "" {
			r.template = v.AsString()
		}
	}
	a, ok := b.Body.Attributes["sha256"]
	if !ok {
		return
	}
	line := a.SrcRange.Start.Line
	v, diags := a.Expr.Value(nil)
	if diags.HasErrors() || v.IsNull() || !v.IsKnown() || !(v.Type().IsObjectType() || v.Type().IsMapType()) {
		r.problem(line, "sha256 is not a literal map of version to digest")
		return
	}
	for it := v.ElementIterator(); it.Next(); {
		k, e := it.Element()
		if k.Type() != cty.String || e.Type() != cty.String || e.IsNull() {
			r.problem(line, "sha256 map entry is not a version = \"digest\" pair")
			continue
		}
		r.addPin(line, k.AsString(), e.AsString())
	}
}

func parseRecipe(root, file string) (*recipe, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	rel, _ := filepath.Rel(root, file)
	r := &recipe{rel: filepath.ToSlash(rel), pins: map[string]string{}, obs: map[string][]observation{}}
	f, diags := hclsyntax.ParseConfig(data, r.rel, hcllib.InitialPos)
	if diags.HasErrors() {
		r.problem(diags[0].Subject.Start.Line, "not valid HCL: %s", diags[0].Error())
		return r, nil
	}
	for _, b := range f.Body.(*hclsyntax.Body).Blocks {
		if b.Type == "distributable" {
			r.distributable(b)
		}
	}
	toks, diags := lex(data, r.rel, hcllib.InitialPos)
	if diags.HasErrors() {
		r.problem(diags[0].Subject.Start.Line, "not valid HCL: %s", diags[0].Error())
		return r, nil
	}
	for _, tok := range toks {
		if tok.Type == hclsyntax.TokenComment {
			r.observation(tok.Range.Start.Line, string(tok.Bytes))
		}
	}
	return r, nil
}

// observation reads one comment, if it is a pin-observation.
func (r *recipe) observation(n int, text string) {
	if !laxObsRe.MatchString(text) {
		return
	}
	t := strings.TrimSpace(text)
	m := obsRe.FindStringSubmatch(t)
	if m == nil {
		r.problem(n, "malformed pin-observation line (want `# pin-observation <version> direct|second <https url> key=value...`): %q", t)
		return
	}
	o := observation{version: m[1], role: m[2], fields: map[string]string{}, line: n}
	u, err := url.Parse(m[3])
	if err != nil || u.Scheme != "https" || u.Host == "" {
		r.problem(n, "observation url %q is not an https URL", m[3])
		return
	}
	o.url = u
	bad := false
	for _, kv := range strings.Fields(m[4]) {
		k, v, ok := strings.Cut(kv, "=")
		switch {
		case !ok:
			r.problem(n, "field %q is not key=value", kv)
			bad = true
		case !knownFields[k]:
			r.problem(n, "unknown field %q", k)
			bad = true
		case o.fields[k] != "":
			r.problem(n, "field %q appears twice", k)
			bad = true
		default:
			o.fields[k] = v
		}
	}
	if !bad {
		r.obs[o.version] = append(r.obs[o.version], o)
	}
}

// hasDotDot reports a ".." segment in a url path.
func hasDotDot(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// wellFormed reports the fields of o that are not what their name says.
func (r *recipe) wellFormed(o observation) {
	if d, err := time.Parse("2006-01-02", o.fields["read"]); err != nil {
		r.problem(o.line, "read=%q is not a YYYY-MM-DD date", o.fields["read"])
	} else if d.After(now().UTC().AddDate(0, 0, 1)) {
		r.problem(o.line, "read=%s is in the future", o.fields["read"])
	}
	if v, ok := o.fields["sha256"]; ok && !sha256Re.MatchString(v) {
		r.problem(o.line, "sha256=%q is not 64 lowercase hex digits", v)
	}
	for _, alg := range []string{"blake2b", "sha512"} {
		if v, ok := o.fields[alg]; ok && !sha512Re.MatchString(v) {
			r.problem(o.line, "%s=%q is not 128 lowercase hex digits", alg, v)
		}
	}
	if v, ok := o.fields["bytes"]; ok {
		if n, err := strconv.ParseInt(v, 10, 64); err != nil || n <= 0 {
			r.problem(o.line, "bytes=%q is not a positive integer", v)
		}
	}
}

// recordLocation reports whether u is under a secondPrefixes entry.
func recordLocation(u *url.URL) bool {
	if u.Port() != "" || hasDotDot(u.Path) {
		return false
	}
	loc := strings.ToLower(u.Hostname() + path.Clean("/"+u.Path))
	for _, p := range secondPrefixes {
		if strings.HasPrefix(loc, p) {
			return true
		}
	}
	return false
}

func (r *recipe) verify(version, pin string) {
	want := path.Base(strings.ReplaceAll(r.template, "{{version.raw}}", version))
	if strings.Contains(want, "{{") {
		r.problems = append(r.problems, fmt.Sprintf("%s: version %s: url template %q has a variable gnupins cannot expand", r.rel, version, r.template))
		return
	}
	var direct, second []observation
	for _, o := range r.obs[version] {
		if o.role == "direct" {
			direct = append(direct, o)
		} else {
			second = append(second, o)
		}
		r.wellFormed(o)
		if o.fields["file"] != want {
			r.problem(o.line, "file=%q, the distributable is %q (same name and compression, not a repack)", o.fields["file"], want)
		}
	}
	if len(direct) != 1 {
		r.problems = append(r.problems, fmt.Sprintf("%s: version %s: want exactly one direct observation, have %d", r.rel, version, len(direct)))
		return
	}
	if len(second) == 0 {
		r.problems = append(r.problems, fmt.Sprintf("%s: version %s: pinned with no second observation", r.rel, version))
	}
	d := direct[0]
	if d.url.Host != directHost || !strings.HasPrefix(d.url.Path, "/gnu/") || hasDotDot(d.url.Path) || path.Base(d.url.Path) != want {
		r.problem(d.line, "a direct observation reads https://%s/gnu/.../%s (no \"..\"), not %s", directHost, want, d.url)
	}
	if d.fields["sha256"] != pin {
		r.problem(d.line, "direct sha256=%q differs from the pin %s", d.fields["sha256"], pin)
	}
	if d.fields["bytes"] == "" {
		r.problem(d.line, "direct observation needs bytes=<positive integer>")
	}
	for _, s := range second {
		if !recordLocation(s.url) {
			r.problem(s.line, "a second observation must come from a record location (host and path prefix, no port, no \"..\"; not a GNU mirror), not %s", s.url)
		}
		if s.fields["sha256"] != pin {
			r.problem(s.line, "second sha256=%q differs from the pin %s (every second record names the pin)", s.fields["sha256"], pin)
		}
		for _, alg := range []string{"blake2b", "sha512"} {
			v, has := s.fields[alg]
			if !has {
				continue
			}
			if s.fields["of"] != "direct" || s.fields["bytes"] != d.fields["bytes"] {
				r.problem(s.line, "a %s record counts only when recomputed over the direct bytes (of=direct bytes=%s)", alg, d.fields["bytes"])
			}
			if dv := d.fields[alg]; dv == "" || dv != v {
				r.problem(s.line, "second %s=%q differs from the %s of the direct line %q: the direct line must carry the digest computed from the fetched bytes", alg, v, alg, dv)
			}
		}
	}
}

func readUnchecked(file string) (map[string]entry, error) {
	out := map[string]entry{}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		spec, reason, _ := strings.Cut(line, "#")
		fields := strings.Fields(spec)
		if len(fields) != 3 || !sha256Re.MatchString(fields[2]) || strings.TrimSpace(reason) == "" {
			return nil, fmt.Errorf("%s: %q: want `<recipe> <version> <sha256 of the pin> # <reason>`", file, line)
		}
		out[fields[0]+" "+fields[1]] = entry{sha: fields[2], reason: strings.TrimSpace(reason)}
	}
	return out, sc.Err()
}

// Check returns the problems found and the number of GNU pins examined.
func Check(root, uncheckedFile string) ([]string, int, error) {
	return CheckMax(root, uncheckedFile, -1)
}

// CheckMax is Check with a ceiling on the unchecked list (-1: none).
func CheckMax(root, uncheckedFile string, maxUnchecked int) ([]string, int, error) {
	if uncheckedFile == "" {
		uncheckedFile = filepath.Join(root, "tools", "gnupins", "unchecked.txt")
	}
	unchecked, err := readUnchecked(uncheckedFile)
	if err != nil {
		return nil, 0, err
	}
	var files []string
	err = filepath.WalkDir(filepath.Join(root, "projects"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() == "package.hcl" {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	sort.Strings(files)
	var problems []string
	if maxUnchecked >= 0 && len(unchecked) > maxUnchecked {
		problems = append(problems, fmt.Sprintf("the unchecked list has %d entries, the ceiling is %d: the list may only shrink", len(unchecked), maxUnchecked))
	}
	seen := map[string]bool{}
	pins := 0
	for _, f := range files {
		r, err := parseRecipe(root, f)
		if err != nil {
			return nil, 0, err
		}
		problems = append(problems, r.problems...)
		r.problems = nil
		if !r.hasDist || !isGNU(r.rel, r.template) {
			continue
		}
		if len(r.pins) == 0 {
			problems = append(problems, fmt.Sprintf("%s: a GNU recipe with no sha256 pin the parser recognised", r.rel))
		}
		versions := make([]string, 0, len(r.pins))
		for v := range r.pins {
			versions = append(versions, v)
		}
		sort.Strings(versions)
		for _, v := range versions {
			pins++
			key := r.rel + " " + v
			seen[key] = true
			e, listed := unchecked[key]
			observed := len(r.obs[v]) > 0
			switch {
			case observed && listed:
				problems = append(problems, fmt.Sprintf("%s: version %s carries observations and is still in the unchecked list (%s): remove the list entry", r.rel, v, e.reason))
			case observed:
				r.verify(v, r.pins[v])
			case !listed:
				problems = append(problems, fmt.Sprintf("%s: version %s is a GNU pin with no recorded second observation", r.rel, v))
			case e.sha != r.pins[v]:
				problems = append(problems, fmt.Sprintf("%s: version %s: the pin is %s, the unchecked list was written for %s: the digest changed without observations", r.rel, v, r.pins[v], e.sha))
			}
		}
		for v := range r.obs {
			if _, ok := r.pins[v]; !ok {
				r.problems = append(r.problems, fmt.Sprintf("%s: observations for version %s, which is not pinned", r.rel, v))
			}
		}
		problems = append(problems, r.problems...)
	}
	keys := make([]string, 0, len(unchecked))
	for k := range unchecked {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !seen[k] {
			problems = append(problems, fmt.Sprintf("unchecked list names %q, which is not a pinned GNU recipe version", k))
		}
	}
	return problems, pins, nil
}
