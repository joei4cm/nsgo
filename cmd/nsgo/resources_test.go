package main

import (
	projectcfg "github.com/nsgo-dev/nsgo/project"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestWalkMobileResourcesLeavesOutExcludedPaths(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"servers/linux/server", "servers.txt", "icons/a.png"} {
		path := filepath.Join(dir, resourcesDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := &project{Config: projectcfg.Config{Dir: dir}}
	p.Mobile.ExcludeResources = []string{"servers/"}
	var got []string
	if err := walkMobileResources(p, func(rel string, _ []byte) error { got = append(got, rel); return nil }); err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	if want := []string{"icons/a.png", "servers.txt"}; !slices.Equal(got, want) {
		t.Fatalf("walked %q, want %q", got, want)
	}
}

func TestWalkResourcesLeavesDotfilesOutAndAllowsThem(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"resources/.env":                  "API_KEY=secret",
		"resources/.git/credentials.json": "token",
		"resources/.well-known/acme":      "token",
		"resources/assets/cover.png":      "png",
	})
	p := &project{Config: projectcfg.Config{Dir: dir}}
	var got []string
	if err := walkResources(p, func(rel string, _ []byte) error { got = append(got, rel); return nil }); err != nil {
		t.Fatal(err)
	}
	if want := []string{"assets/cover.png"}; !slices.Equal(got, want) {
		t.Fatalf("walked %q, want %q", got, want)
	}
	p.Resources.Allow = []string{".well-known"}
	got = nil
	if err := walkResources(p, func(rel string, _ []byte) error { got = append(got, rel); return nil }); err != nil {
		t.Fatal(err)
	}
	if want := []string{".well-known/acme", "assets/cover.png"}; !slices.Equal(got, want) {
		t.Fatalf("walked %q, want %q", got, want)
	}
}

func TestWalkResourcesRefusesACredential(t *testing.T) {
	for _, c := range []struct {
		name, content string
	}{
		{"deploy.pem", "not really"},
		{"id_ed25519", "not really"},
		{"service-account-2.json", "{}"},
		{"keys/secret.txt", "-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXktdjEAAAAA\n"},
	} {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"resources/" + c.name: c.content,
			"resources/notes.txt": "plain",
		})
		p := &project{Config: projectcfg.Config{Dir: dir}}
		err := walkResources(p, func(rel string, _ []byte) error { return nil })
		if err == nil || !strings.Contains(err.Error(), c.name) || !strings.Contains(err.Error(), "resources.allow") {
			t.Fatalf("%s: walked without a refusal (%v)", c.name, err)
		}
	}
	// A certificate and an ordinary file are not credentials.
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"resources/cert.crt":  "-----BEGIN CERTIFICATE-----\nabc\n-----END CERTIFICATE-----\n",
		"resources/notes.txt": "plain",
	})
	var got []string
	if err := walkResources(&project{Config: projectcfg.Config{Dir: dir}}, func(rel string, _ []byte) error { got = append(got, rel); return nil }); err != nil {
		t.Fatal(err)
	}
	if want := []string{"cert.crt", "notes.txt"}; !slices.Equal(got, want) {
		t.Fatalf("walked %q, want %q", got, want)
	}
	// resources.allow names what ships anyway.
	writeFiles(t, dir, map[string]string{"resources/deploy.pem": "not really"})
	p := &project{Config: projectcfg.Config{Dir: dir}}
	p.Resources.Allow = []string{"deploy.pem"}
	got = nil
	if err := walkResources(p, func(rel string, _ []byte) error { got = append(got, rel); return nil }); err != nil {
		t.Fatal(err)
	}
	if want := []string{"cert.crt", "deploy.pem", "notes.txt"}; !slices.Equal(got, want) {
		t.Fatalf("walked %q, want %q", got, want)
	}
}

func TestWalkResourcesRefusesASymbolicLink(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	writeFiles(t, dir, map[string]string{"resources/notes.txt": "plain"})
	writeFiles(t, outside, map[string]string{"private.txt": "outside"})
	if err := os.Symlink(filepath.Join(outside, "private.txt"), filepath.Join(dir, resourcesDir, "key.pub")); err != nil {
		t.Skip(err)
	}
	p := &project{Config: projectcfg.Config{Dir: dir}}
	err := walkResources(p, func(rel string, _ []byte) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "symbolic link") || !strings.Contains(err.Error(), "key.pub") {
		t.Fatalf("walked a symbolic link (%v)", err)
	}
}

// The web target ships each resource beside the page, named by its
// content; the desktop package writes the resource tree beside the
// executable. Both take the rule.
func TestTargetResourcesTakeTheRule(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"resources/.env":       "API_KEY=secret",
		"resources/cover.png":  "png",
		"resources/deploy.key": "not really",
	})
	p := &project{Config: projectcfg.Config{Dir: dir}}
	web := t.TempDir()
	_, err := copyHashedResources(p, web)
	if err == nil || !strings.Contains(err.Error(), "deploy.key") {
		t.Fatalf("the web output took a credential (%v)", err)
	}
	p.Resources.Allow = []string{"deploy.key"}
	names, err := copyHashedResources(p, web)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"cover.png", "deploy.key"} {
		if _, ok := names[name]; !ok {
			t.Fatalf("the web output has no %s: %q", name, names)
		}
	}
	if _, ok := names[".env"]; ok {
		t.Fatalf("the web output ships .env, which resources.allow does not name: %q", names)
	}

	desktop := t.TempDir()
	if err := copyResources(p, desktop); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"cover.png", "deploy.key"} {
		if _, err := os.Stat(filepath.Join(desktop, filepath.FromSlash(name))); err != nil {
			t.Fatalf("the desktop package has no %s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(desktop, ".env")); !os.IsNotExist(err) {
		t.Fatalf("the desktop package ships .env (%v)", err)
	}

	other := t.TempDir()
	writeFiles(t, other, map[string]string{"resources/notes.txt": "plain"})
	outside := t.TempDir()
	writeFiles(t, outside, map[string]string{"private.txt": "outside"})
	link := filepath.Join(other, resourcesDir, "key.pub")
	if err := os.Symlink(filepath.Join(outside, "private.txt"), link); err != nil {
		t.Skip(err)
	}
	q := &project{Config: projectcfg.Config{Dir: other}}
	err = copyResources(q, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("the desktop package took a symbolic link (%v)", err)
	}
}
