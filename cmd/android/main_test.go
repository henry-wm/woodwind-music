package main

import (
	"archive/zip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseAPKUsesConfiguredProductName(t *testing.T) {
	var p project
	p.Name, p.Version, p.Build.Output = "木听风音乐", "0.1.0", "dist"
	want := filepath.Join("dist", "releases", "wood-wind-music-0.1.0-android-arm64.apk")
	if got := p.releaseAPK(); got != want {
		t.Fatalf("release APK = %q, want %q", got, want)
	}
}

func TestPublicVersionUpgradesPrivateAndroidBuild(t *testing.T) {
	p := project{Version: "0.1.0", BuildNumber: 131}
	if got := p.versionCode(); got <= 130 {
		t.Fatalf("public versionCode %d must upgrade private 0.1.30 (130)", got)
	}
	p.BuildNumber = 0
	if got := p.versionCode(); got != 100 {
		t.Fatalf("fallback versionCode = %d, want 100", got)
	}
}

func TestMergeKeepsAndroidResourceTableStored(t *testing.T) {
	dir := t.TempDir()
	makeZip := func(name string, files map[string]string) string {
		path := filepath.Join(dir, name)
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		w := zip.NewWriter(f)
		for name, data := range files {
			e, err := w.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			io.WriteString(e, data)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		f.Close()
		return path
	}
	base := makeZip("base.apk", map[string]string{"AndroidManifest.xml": "old", "resources.arsc": "old", "classes.dex": "old", "lib/arm64-v8a/libnsgo.so": "engine", "assets/icon.png": "asset", "META-INF/OLD.SF": "old"})
	shell := makeZip("shell.apk", map[string]string{"AndroidManifest.xml": "service manifest", "resources.arsc": "resources", "res/drawable/icon.png": "logo"})
	dex := filepath.Join(dir, "classes.dex")
	os.WriteFile(dex, []byte("new runtime"), 0600)
	out := filepath.Join(dir, "merged.apk")
	if err := merge(base, shell, dex, out); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	seen := map[string]bool{}
	for _, f := range z.File {
		if seen[f.Name] {
			t.Fatalf("duplicate %s", f.Name)
		}
		seen[f.Name] = true
		r, _ := f.Open()
		b, _ := io.ReadAll(r)
		r.Close()
		if f.Name == "resources.arsc" && (f.Method != zip.Store || string(b) != "resources") {
			t.Fatal("resource table must be uncompressed")
		}
		if f.Name == "classes.dex" && string(b) != "new runtime" {
			t.Fatal("base runtime leaked")
		}
	}
	if len(seen) != 6 || seen["META-INF/OLD.SF"] {
		t.Fatalf("entries: %v", seen)
	}
}

func TestStageBackdropFrameworkSource(t *testing.T) {
	command := exec.CommandContext(t.Context(), "go", "list", "-m", "-f", "{{.Dir}}", "github.com/nsgo-dev/nsgo")
	out, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(strings.TrimSpace(string(out)), "internal", "platform", "android", "java", "dev", "oneo", "nsgo", "Backdrop.java")
	staged, err := stagePlaybackFrameworkSource(source, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if staged == source {
		t.Fatal("expected a staged copy of Backdrop.java")
	}
	code, err := os.ReadFile(staged)
	if err != nil {
		t.Fatal(err)
	}
	for _, old := range []string{"ArrayList<RenderNode>", "discardDisplayList()", "state.segment(", "state.blur("} {
		if strings.Contains(string(code), old) {
			t.Errorf("staged backdrop still contains %q", old)
		}
	}
	if got := strings.Count(string(code), "State.newSegment("); got != 7 {
		t.Errorf("found %d segment allocation sites, want 7", got)
	}
	if !strings.Contains(string(code), "State.newBlur(bw, bh)") {
		t.Error("staged backdrop did not switch to fresh blur allocations")
	}
}
