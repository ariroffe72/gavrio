package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIdenticalSkillStoredOnceAndRestoredToBoth(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GAVRIO_HOME", filepath.Join(tmp, "gavrio"))
	claudeDir := filepath.Join(tmp, "home", ".claude", "skills")
	geminiDir := filepath.Join(tmp, "home", ".gemini", "skills")
	writeSkill(t, filepath.Join(claudeDir, "wrangler"), "wrangler", "Cloudflare Wrangler CLI.")
	writeSkill(t, filepath.Join(geminiDir, "wrangler"), "wrangler", "Cloudflare Wrangler CLI.")
	writeSkill(t, filepath.Join(geminiDir, "pdf"), "pdf", "Gemini's own PDF skill.")
	writeSkill(t, filepath.Join(claudeDir, "pdf"), "pdf", "A different PDF skill.")

	for _, d := range []string{claudeDir, geminiDir} {
		if _, err := MoveIntoStore(d); err != nil {
			t.Fatal(err)
		}
	}
	list, err := List()
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, s := range list {
		names[s.Name] = true
	}
	if len(list) != 3 || !names["wrangler"] || !names["pdf"] {
		t.Fatalf("want wrangler once and pdf twice, got %+v", names)
	}
	if c := Manifest()["wrangler"].Copies; len(c) != 1 || !samePath(c[0], filepath.Join(geminiDir, "wrangler")) {
		t.Fatalf("copy not recorded: %+v", Manifest()["wrangler"])
	}

	items, err := PlanRestore()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range Restore(items) {
		if it.Err != nil {
			t.Fatal(it.Err)
		}
	}
	for _, p := range []string{filepath.Join(claudeDir, "wrangler"), filepath.Join(geminiDir, "wrangler"), filepath.Join(claudeDir, "pdf"), filepath.Join(geminiDir, "pdf")} {
		if _, err := os.Stat(filepath.Join(p, "SKILL.md")); err != nil {
			t.Errorf("%s not restored", p)
		}
	}
}

func TestMergeIdenticalCopiesFoldsOldDuplicates(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("GAVRIO_HOME", filepath.Join(tmp, "gavrio"))
	claudeSrc := filepath.Join(tmp, "home", ".claude", "skills", "wrangler")
	geminiSrc := filepath.Join(tmp, "home", ".gemini", "skills", "wrangler")
	store := filepath.Join(tmp, "gavrio", "skills")
	dupName := "wrangler-" + shortHash(geminiSrc)

	// What an older gavrio left: the same skill stored twice.
	writeSkill(t, filepath.Join(store, "wrangler"), "wrangler", "Cloudflare Wrangler CLI.")
	writeSkill(t, filepath.Join(store, dupName), "wrangler", "Cloudflare Wrangler CLI.")
	if err := saveManifest(map[string]ManifestEntry{
		"wrangler": {Origin: claudeSrc, LinkChecked: true},
		dupName:    {Origin: geminiSrc, LinkChecked: true},
	}); err != nil {
		t.Fatal(err)
	}

	merged, err := MergeIdenticalCopies()
	if err != nil {
		t.Fatal(err)
	}
	if len(merged) != 1 {
		t.Fatalf("want 1 merge, got %+v", merged)
	}
	if _, err := os.Stat(filepath.Join(store, dupName)); !os.IsNotExist(err) {
		t.Fatal("duplicate still stored")
	}
	m := Manifest()
	if _, ok := m[dupName]; ok {
		t.Fatal("duplicate still in manifest")
	}
	if c := m["wrangler"].Copies; len(c) != 1 || !samePath(c[0], geminiSrc) {
		t.Fatalf("origin not kept as a copy: %+v", m["wrangler"])
	}
}
