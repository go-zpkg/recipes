// Package readmecheck holds the gate that keeps README.md's examples true.
//
// README.md names recipes as examples of a shape ("this pantry recipe states
// `test` as a list"). A sentence like that is believed because it is written
// down, and two reviewers found one that was false (rust-lang.org: `build` is
// a map, `test` is the list). The examples therefore live in ONE table between
// the readmecheck markers, and this test measures every row with artifact's
// own parser, the one mergeRecipe consults: package.yml goes through
// YAMLToHCL and then HCLToMap, package.hcl through HCLToMap. Changing a row
// without re-measuring it turns this test red. Nothing here greps a recipe.
package readmecheck

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-zpkg/artifact"
)

const (
	beginMarker = "<!-- readmecheck:begin -->"
	endMarker   = "<!-- readmecheck:end -->"
)

var pinRE = regexp.MustCompile(`<!-- readmecheck:pantry-commit ([0-9a-f]{40}) -->`)

type row struct {
	side, recipe, key, shape string
	line                     int
}

// parseTable reads the example table out of the README text. It errors when
// the pin or any row is malformed, so a README edited into a shape this gate
// cannot read is red, never silently unchecked.
func parseTable(readme string) (pin string, rows []row, err error) {
	m := pinRE.FindStringSubmatch(readme)
	if m == nil {
		return "", nil, fmt.Errorf("README.md has no `<!-- readmecheck:pantry-commit <40 hex> -->` line")
	}
	pin = m[1]
	in := false
	sc := bufio.NewScanner(strings.NewReader(readme))
	for n := 1; sc.Scan(); n++ {
		l := strings.TrimSpace(sc.Text())
		switch {
		case l == beginMarker:
			in = true
		case l == endMarker:
			in = false
		case in && strings.HasPrefix(l, "|"):
			cells := strings.Split(strings.Trim(l, "|"), "|")
			for i := range cells {
				cells[i] = strings.Trim(strings.TrimSpace(cells[i]), "`")
			}
			if len(cells) != 4 {
				return "", nil, fmt.Errorf("README.md:%d: want 4 cells (side, recipe, key, shape), got %d", n, len(cells))
			}
			if cells[0] == "side" || strings.HasPrefix(cells[0], "---") {
				continue
			}
			rows = append(rows, row{cells[0], cells[1], cells[2], cells[3], n})
		}
	}
	if len(rows) == 0 {
		return "", nil, fmt.Errorf("README.md: no example rows between %s and %s", beginMarker, endMarker)
	}
	return pin, rows, nil
}

// shapeOf names the kind of a parsed value the way the README does.
func shapeOf(doc map[string]any, key string) string {
	v, ok := doc[key]
	if !ok {
		return "absent"
	}
	switch v.(type) {
	case map[string]any:
		return "map"
	case []any:
		return "list"
	case string:
		return "string"
	}
	return fmt.Sprintf("other(%T)", v)
}

var client = &http.Client{Timeout: 60 * time.Second}

// pantryDoc fetches pantry/projects/<recipe>/package.yml at the pinned commit
// and parses it as artifact's fetchSide does. found is false on a 404 only;
// any other failure is an error, never read as "absent".
func pantryDoc(pin, recipe string) (doc map[string]any, found bool, err error) {
	url := "https://raw.githubusercontent.com/pkgxdev/pantry/" + pin + "/projects/" + recipe + "/package.yml"
	resp, err := client.Get(url)
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, false, err
	}
	hcl, err := artifact.YAMLToHCL(body, recipe+"/package.yml")
	if err != nil {
		return nil, true, err
	}
	doc, err = artifact.HCLToMap(hcl, recipe+"/package.yml")
	return doc, true, err
}

// ourDoc parses this repository's own projects/<recipe>/package.hcl.
func ourDoc(recipe string) (map[string]any, error) {
	b, err := os.ReadFile(filepath.Join("..", "..", "projects", filepath.FromSlash(recipe), "package.hcl"))
	if err != nil {
		return nil, err
	}
	return artifact.HCLToMap(b, recipe+"/package.hcl")
}

func TestREADMEExamplesHold(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	pin, rows, err := parseTable(string(b))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		t.Run(fmt.Sprintf("%s/%s/%s", r.side, r.recipe, r.key), func(t *testing.T) {
			switch r.side {
			case "pantry":
				doc, found, err := pantryDoc(pin, r.recipe)
				if err != nil {
					t.Fatalf("README.md:%d: %v", r.line, err)
				}
				if r.key == "-" { // the whole recipe
					got := "absent"
					if found {
						got = "present"
					}
					if got != r.shape {
						t.Errorf("README.md:%d: pantry %s is %s upstream, README says %s", r.line, r.recipe, got, r.shape)
					}
					return
				}
				if !found {
					t.Fatalf("README.md:%d: pantry has no recipe %s at %s", r.line, r.recipe, pin)
				}
				if got := shapeOf(doc, r.key); got != r.shape {
					t.Errorf("README.md:%d: pantry %s `%s` is a %s, README says %s", r.line, r.recipe, r.key, got, r.shape)
				}
			case "ours":
				doc, err := ourDoc(r.recipe)
				if err != nil {
					t.Fatalf("README.md:%d: %v", r.line, err)
				}
				if got := shapeOf(doc, r.key); got != r.shape {
					t.Errorf("README.md:%d: our %s `%s` is a %s, README says %s", r.line, r.recipe, r.key, got, r.shape)
				}
			default:
				t.Fatalf("README.md:%d: side %q is neither pantry nor ours", r.line, r.side)
			}
		})
	}
}

// TestParseTableRefusesMalformed holds the reader itself: a README the gate
// cannot read must fail, not pass for want of rows.
func TestParseTableRefusesMalformed(t *testing.T) {
	good := "<!-- readmecheck:pantry-commit 0123456789012345678901234567890123456789 -->\n" +
		beginMarker + "\n| side | recipe | key | shape |\n|---|---|---|---|\n| pantry | `a.b` | `test` | list |\n" + endMarker + "\n"
	pin, rows, err := parseTable(good)
	if err != nil {
		t.Fatal(err)
	}
	if pin != "0123456789012345678901234567890123456789" || len(rows) != 1 || rows[0].shape != "list" || rows[0].recipe != "a.b" {
		t.Fatalf("good table misread: %q %+v", pin, rows)
	}
	for name, bad := range map[string]string{
		"no pin":  strings.Replace(good, "readmecheck:pantry-commit", "readmecheck:x", 1),
		"no rows": strings.Replace(good, "| pantry | `a.b` | `test` | list |\n", "", 1),
		"3 cells": strings.Replace(good, "| `test` |", "", 1),
	} {
		if _, _, err := parseTable(bad); err == nil {
			t.Errorf("%s: parseTable accepted a malformed README", name)
		}
	}
}
