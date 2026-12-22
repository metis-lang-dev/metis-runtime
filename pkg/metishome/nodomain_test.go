package metishome

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The toolchain knows no home (nina-split step 8b, 2026-12-22; the user: "we dont need nina logic in toolchain
// repo"): a home's world and host are nina-home's, registered by a product through pkg/hostkit. Nothing in this
// module, nor its tests, imports a home, and none of its files names the home's host, its map or its variables.

// homeImports are the import paths of a home.
var homeImports = regexp.MustCompile(`^github\.com/(nina-ai-dev/nina-home|metis-lang-dev/metis-worlds/libs/semantic-world/go/home)(/|$)|/pkg/homeworld$`)

// homeWords are the home's host, its map and its variables as words in a file.
var homeWords = regexp.MustCompile(`\bHome(World|Sem|Map|Packages|View|Backend|Tables|HA|Sim|State)\b|home\.map\.json|METIS_HOME_(MAP|HA|WORLD)\b|\bhomeworld\b|\bmetis-home\b|semantic-world/go/home\b`)

type listed struct {
	ImportPath                         string
	Imports, TestImports, XTestImports []string
}

// importsOfAHome: what of a home P and its tests import.
func importsOfAHome(p listed) []string {
	var out []string
	for _, l := range [][]string{p.Imports, p.TestImports, p.XTestImports} {
		for _, i := range l {
			if homeImports.MatchString(i) {
				out = append(out, i)
			}
		}
	}
	return out
}

// wordsOfAHome: the files under ROOT that name the home (this guard aside), with the first word found.
func wordsOfAHome(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "build", ".metis":
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "nodomain_test.go" || !d.Type().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil || bytes.IndexByte(b, 0) >= 0 { // a binary file
			return nil
		}
		if w := homeWords.Find(b); w != nil {
			rel, _ := filepath.Rel(root, p)
			out[rel] = string(w)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// CONTROL: an import of nina-home's host and of metis-worlds' home are caught, and a planted word is found.
func TestTheToolchainKnowsNoHome(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", "./...")
	cmd.Dir = "../.."
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	d := json.NewDecoder(bytes.NewReader(out))
	n := 0
	for d.More() {
		var p listed
		if err := d.Decode(&p); err != nil {
			t.Fatal(err)
		}
		n++
		if h := importsOfAHome(p); len(h) > 0 {
			t.Errorf("%s imports a home %v: a home is a product's (nina-home), registered through pkg/hostkit", p.ImportPath, h)
		}
	}
	if n == 0 {
		t.Fatal("go list found no package")
	}
	for f, w := range wordsOfAHome(t, "../..") {
		t.Errorf("%s names the home (%q): the home's host is nina-home's", f, w)
	}

	if h := importsOfAHome(listed{TestImports: []string{"github.com/nina-ai-dev/nina-home/homehost", "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/home", "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"}}); len(h) != 2 {
		t.Errorf("CONTROL: the imports of a home caught: %v, want nina-home's and metis-worlds' home", h)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.go"), []byte("package x\n// reads "+strings.Join([]string{"home", "map", "json"}, ".")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := wordsOfAHome(t, dir); len(got) != 1 {
		t.Errorf("CONTROL: a planted word is not found: %v", got)
	}
}
