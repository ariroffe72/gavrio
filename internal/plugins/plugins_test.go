package plugins

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func skillMD(name, desc, extra string) string {
	return "---\nname: " + name + "\ndescription: " + desc + "\n" + extra + "---\nbody\n"
}

// fakeHome lays out two installed plugins the way Claude Code does and
// returns the home folder and a repo folder.
func fakeHome(t *testing.T) (home, repo string) {
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GAVRIO_HOME", filepath.Join(home, ".gavrio"))
	cache := filepath.Join(home, ".claude", "plugins", "cache")
	deploy := filepath.Join(cache, "mkt", "deploy", "1.0.0")
	docs := filepath.Join(cache, "mkt", "docs", "2.0.0")
	installed := `{"version": 2, "plugins": {
	  "deploy@mkt": [{"scope": "project", "installPath": ` + q(filepath.Join(cache, "old")) + `},
	                 {"scope": "user", "installPath": ` + q(deploy) + `}],
	  "docs@mkt": [{"scope": "user", "installPath": ` + q(docs) + `}]}}`
	write(t, filepath.Join(home, ".claude", "plugins", "installed_plugins.json"), installed)

	write(t, filepath.Join(deploy, "skills", "ship", "SKILL.md"), skillMD("ship", "Ship to production", ""))
	write(t, filepath.Join(deploy, "skills", "rollback", "SKILL.md"), skillMD("rollback", "Roll back a deploy", ""))
	write(t, filepath.Join(deploy, "skills", "secret", "SKILL.md"), skillMD("secret", "User only", "disable-model-invocation: true\n"))
	write(t, filepath.Join(deploy, "skills", "notes.txt"), "not a skill")
	// Extra skill folder named by the manifest, and one escaping the plugin.
	write(t, filepath.Join(deploy, ".claude-plugin", "plugin.json"), `{"name": "deploy", "skills": ["./extra", "../../escape"]}`)
	write(t, filepath.Join(deploy, "extra", "SKILL.md"), skillMD("extra", "Extra skill", ""))
	write(t, filepath.Join(docs, "skills", "write-docs", "SKILL.md"), skillMD("write-docs", "Write docs", ""))

	write(t, filepath.Join(home, ".claude", "settings.json"), `{"enabledPlugins": {"deploy@mkt": true, "docs@mkt": false}}`)
	repo = filepath.Join(home, "repo")
	write(t, filepath.Join(repo, ".claude", "settings.json"), `{"enabledPlugins": {"docs@mkt": true}}`)
	write(t, filepath.Join(repo, ".claude", "settings.local.json"), `{"enabledPlugins": {"deploy@mkt": false}}`)
	return home, repo
}

func q(s string) string { return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"` }

func TestInstalledPrefersUserScope(t *testing.T) {
	home, _ := fakeHome(t)
	ps, err := Installed()
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 2 || ps[0].ID != "deploy@mkt" || ps[0].Name != "deploy" {
		t.Fatalf("got %+v", ps)
	}
	if !strings.HasSuffix(ps[0].Root, filepath.Join("deploy", "1.0.0")) {
		t.Fatalf("want the user-scope install, got %s (home %s)", ps[0].Root, home)
	}
}

func TestSkills(t *testing.T) {
	fakeHome(t)
	ps, _ := Installed()
	var names []string
	for _, s := range Skills(ps[0]) {
		names = append(names, s.Name)
		if s.Plugin != "deploy@mkt" || s.Title != s.Name || s.Description == "" {
			t.Fatalf("bad skill %+v", s)
		}
	}
	if got := strings.Join(names, ","); got != "deploy:extra,deploy:rollback,deploy:ship" {
		t.Fatalf("got %s", got)
	}
	all, err := AllSkills()
	if err != nil || len(all) != 4 {
		t.Fatalf("AllSkills: %d skills, err %v", len(all), err)
	}
}

func TestEnabled(t *testing.T) {
	_, repo := fakeHome(t)
	user := Enabled("")
	if !user["deploy@mkt"] || user["docs@mkt"] {
		t.Fatalf("user settings: %v", user)
	}
	// The repo's settings.json turns docs on; settings.local.json turns deploy off.
	inRepo := Enabled(repo)
	if inRepo["deploy@mkt"] || !inRepo["docs@mkt"] {
		t.Fatalf("repo settings: %v", inRepo)
	}
}

func TestNoPluginsInstalled(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	ps, err := Installed()
	if err != nil || len(ps) != 0 {
		t.Fatalf("got %v, %v", ps, err)
	}
}
