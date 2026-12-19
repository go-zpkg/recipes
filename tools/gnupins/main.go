// Command gnupins refuses a GNU source pin that rests on one observation.
//
// A recipe whose distributable is served from ftp.gnu.org may pin the
// archive's sha256 only if the recipe records TWO independent observations of
// that same file, written as comment lines next to the pin:
//
//	# pin-observation <version> direct <url> file=<name> sha256=<hex> bytes=<n> read=<date>
//	# pin-observation <version> second <url> file=<name> sha256=<hex> read=<date>
//	# pin-observation <version> second <url> file=<name> blake2b=<hex> of=direct bytes=<n> read=<date>
//
// "direct" is a fetch from https://ftp.gnu.org/gnu/. "second" is an
// independent record of the SAME file (same name, same compression), never a
// repack, never a read through a GNU mirror. A second record that publishes
// another algorithm (blake2b, sha512) counts only when it was recomputed over
// the direct bytes (of=direct, same byte count). The signature plays no part.
//
// A GNU recipe version that carries no observations must be named in the
// unchecked list, with a reason. The list may only shrink: a listed version
// that now carries observations is itself a failure.
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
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

	"github.com/spf13/cobra"
)

var osExit = os.Exit

var (
	urlRe    = regexp.MustCompile(`^\s*url\s*=\s*"([^"]+)"`)
	pinRe    = regexp.MustCompile(`^\s*"([^"]+)"\s*=\s*"([0-9a-f]{64})"\s*$`)
	obsRe    = regexp.MustCompile(`^\s*#\s*pin-observation\s+(\S+)\s+(direct|second)\s+(\S+)\s*(.*)$`)
	sha256Re = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

type observation struct {
	version, role string
	url           *url.URL
	fields        map[string]string
	line          int
}

type recipe struct {
	rel      string
	template string
	pins     map[string]string
	obs      map[string][]observation
	problems []string
}

func main() {
	if err := RootCmd().Execute(); err != nil {
		osExit(1)
	}
}

// RootCmd builds the command.
func RootCmd() *cobra.Command {
	var dir, unchecked string
	cmd := &cobra.Command{
		Use:           "gnupins",
		Short:         "refuse a GNU source pin recorded from one observation only",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			problems, n, err := Check(dir, unchecked)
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
	cmd.SetErr(io.Discard)
	return cmd
}

func isGNU(template string) bool {
	return strings.Contains(template, "//ftp.gnu.org/gnu/") || strings.Contains(template, "//ftpmirror.gnu.org/")
}

func parseRecipe(root, file string) (*recipe, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	rel, _ := filepath.Rel(root, file)
	r := &recipe{rel: filepath.ToSlash(rel), pins: map[string]string{}, obs: map[string][]observation{}}
	inDist, inSHA := false, false
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		t := strings.TrimSpace(line)
		if strings.HasPrefix(line, "distributable") && strings.HasSuffix(t, "{") {
			inDist = true
		}
		if inDist && !inSHA && r.template == "" {
			if m := urlRe.FindStringSubmatch(line); m != nil {
				r.template = m[1]
			}
		}
		if inDist && strings.HasPrefix(t, "sha256") && strings.HasSuffix(t, "{") {
			inSHA = true
			continue
		}
		if inSHA {
			if t == "}" {
				inSHA = false
			} else if m := pinRe.FindStringSubmatch(line); m != nil {
				r.pins[m[1]] = m[2]
			}
		}
		if m := obsRe.FindStringSubmatch(line); m != nil {
			o := observation{version: m[1], role: m[2], fields: map[string]string{}, line: n}
			u, err := url.Parse(m[3])
			if err != nil || u.Scheme != "https" || u.Host == "" {
				r.problems = append(r.problems, fmt.Sprintf("%s:%d: observation url %q is not an https URL", r.rel, n, m[3]))
				continue
			}
			o.url = u
			for _, kv := range strings.Fields(m[4]) {
				k, v, ok := strings.Cut(kv, "=")
				if !ok {
					r.problems = append(r.problems, fmt.Sprintf("%s:%d: field %q is not key=value", r.rel, n, kv))
					continue
				}
				o.fields[k] = v
			}
			r.obs[o.version] = append(r.obs[o.version], o)
		}
	}
	return r, sc.Err()
}

func readDate(r *recipe, o observation) {
	if _, err := time.Parse("2006-01-02", o.fields["read"]); err != nil {
		r.problems = append(r.problems, fmt.Sprintf("%s:%d: read=%q is not a YYYY-MM-DD date", r.rel, o.line, o.fields["read"]))
	}
}

func (r *recipe) verify(version, pin string) {
	want := path.Base(strings.ReplaceAll(r.template, "{{version.raw}}", version))
	if strings.Contains(want, "{{") {
		r.problems = append(r.problems, fmt.Sprintf("%s: version %s: url template %q has a variable gnupins cannot expand", r.rel, version, r.template))
		return
	}
	var direct []observation
	var second []observation
	for _, o := range r.obs[version] {
		if o.role == "direct" {
			direct = append(direct, o)
		} else {
			second = append(second, o)
		}
		readDate(r, o)
		if o.fields["file"] != want {
			r.problems = append(r.problems, fmt.Sprintf("%s:%d: file=%q, the distributable is %q (same name and compression, not a repack)", r.rel, o.line, o.fields["file"], want))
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
	if d.url.Host != "ftp.gnu.org" || !strings.HasPrefix(d.url.Path, "/gnu/") || path.Base(d.url.Path) != want {
		r.problems = append(r.problems, fmt.Sprintf("%s:%d: a direct observation reads https://ftp.gnu.org/gnu/.../%s, not %s", r.rel, d.line, want, d.url))
	}
	if d.fields["sha256"] != pin {
		r.problems = append(r.problems, fmt.Sprintf("%s:%d: direct sha256=%q differs from the pin %s", r.rel, d.line, d.fields["sha256"], pin))
	}
	dbytes, err := strconv.ParseInt(d.fields["bytes"], 10, 64)
	if err != nil || dbytes <= 0 {
		r.problems = append(r.problems, fmt.Sprintf("%s:%d: direct observation needs bytes=<positive integer>", r.rel, d.line))
	}
	for _, s := range second {
		host := s.url.Host
		if host == d.url.Host || host == "ftpmirror.gnu.org" || strings.HasSuffix(host, ".gnu.org") || path.Base(s.url.Path) == "" {
			r.problems = append(r.problems, fmt.Sprintf("%s:%d: a second observation must come from outside gnu.org, not %s", r.rel, s.line, host))
		}
		switch {
		case s.fields["sha256"] != "":
			if s.fields["sha256"] != pin {
				r.problems = append(r.problems, fmt.Sprintf("%s:%d: second sha256=%q differs from the pin %s", r.rel, s.line, s.fields["sha256"], pin))
			}
		case s.fields["blake2b"] != "" || s.fields["sha512"] != "":
			if s.fields["of"] != "direct" || s.fields["bytes"] != d.fields["bytes"] {
				r.problems = append(r.problems, fmt.Sprintf("%s:%d: a %s record counts only when recomputed over the direct bytes (of=direct bytes=%s)", r.rel, s.line, "blake2b/sha512", d.fields["bytes"]))
			}
		default:
			r.problems = append(r.problems, fmt.Sprintf("%s:%d: second observation names no digest", r.rel, s.line))
		}
	}
}

func readUnchecked(file string) (map[string]string, error) {
	out := map[string]string{}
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
		if len(fields) != 2 || strings.TrimSpace(reason) == "" {
			return nil, fmt.Errorf("%s: %q: want `<recipe> <version> # <reason>`", file, line)
		}
		out[fields[0]+" "+fields[1]] = strings.TrimSpace(reason)
	}
	return out, sc.Err()
}

// Check returns the problems found and the number of GNU pins examined.
func Check(root, uncheckedFile string) ([]string, int, error) {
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
	seen := map[string]bool{}
	pins := 0
	for _, f := range files {
		r, err := parseRecipe(root, f)
		if err != nil {
			return nil, 0, err
		}
		problems = append(problems, r.problems...)
		r.problems = nil
		if !isGNU(r.template) {
			continue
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
			reason, listed := unchecked[key]
			observed := len(r.obs[v]) > 0
			switch {
			case observed && listed:
				problems = append(problems, fmt.Sprintf("%s: version %s carries observations and is still in the unchecked list (%s): remove the list entry", r.rel, v, reason))
			case observed:
				r.verify(v, r.pins[v])
			case !listed:
				problems = append(problems, fmt.Sprintf("%s: version %s is a GNU pin with no recorded second observation", r.rel, v))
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
