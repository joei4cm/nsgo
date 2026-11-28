package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// resourcesDir is the directory beside nsgo.yaml whose files packages
// carry. Files the project keeps but does not ship, such as its icons, go
// in assets instead.
const resourcesDir = "resources"

// copyResources copies the app's resources directory into root, the
// package's resource root, where "asset:" images resolve. An executable
// stays executable, for programs the app ships and starts.
func copyResources(p *project, root string) error {
	return copyWalked(p, root, func(p *project, write func(string, []byte) error) error {
		return walkResources(p, func(rel string, data []byte) error {
			if (p.channel() == channelSteam || p.steamDevelopment()) && strings.EqualFold(filepath.Base(rel), steamAppIDFile) {
				return nil
			}
			return write(rel, data)
		})
	})
}

// copyMobileResources is copyResources for a phone's package.
func copyMobileResources(p *project, root string) error {
	return copyWalked(p, root, walkMobileResources)
}

func copyWalked(p *project, root string, walk func(*project, func(string, []byte) error) error) error {
	return walk(p, func(rel string, data []byte) error {
		out := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		if info, err := os.Stat(filepath.Join(p.resourceRoot(), rel)); err == nil && info.Mode()&0o111 != 0 {
			mode = 0o755
		}
		if err := os.WriteFile(out, data, mode); err != nil {
			return err
		}
		// WriteFile keeps the mode of a file that was there.
		return os.Chmod(out, mode)
	})
}

// walkMobileResources is walkResources without what nsgo.yaml's
// mobile.exclude_resources leaves out of phones' packages.
func walkMobileResources(p *project, f func(rel string, data []byte) error) error {
	return walkResourcesFiltered(p, func(rel string) bool {
		if p.inAssetPack(filepath.Join(p.resourceRoot(), filepath.FromSlash(rel))) {
			return true
		}
		for _, out := range p.Mobile.ExcludeResources {
			if out = strings.Trim(out, "/"); rel == out || strings.HasPrefix(rel, out+"/") {
				return true
			}
		}
		return false
	}, f)
}

func (p *project) resourceRoot() string {
	if p.resourceDir != "" {
		return p.resourceDir
	}
	return filepath.Join(p.Dir, resourcesDir)
}

// walkResources calls f with each file under the app's resources
// directory, by its slash-separated path inside it.
func walkResources(p *project, f func(rel string, data []byte) error) error {
	return walkResourcesFiltered(p, nil, f)
}

func walkResourcesFiltered(p *project, excluded func(string) bool, f func(string, []byte) error) error {
	src := p.resourceRoot()
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		if err := walkResourceDir(src, func(rel string, isDir bool) bool {
			return rel != "." && dotRel(rel) && !allowedBy(p.Resources.Allow, rel)
		}, func(rel string, data []byte) error {
			if rel == noticesName && p.thirdPartyNotices != "" {
				return fmt.Errorf("resources/%s is reserved for generated license notices", noticesName)
			}
			skip, err := p.resourcesRule(rel, data)
			if skip || err != nil {
				return err
			}
			if excluded != nil && excluded(rel) {
				return nil
			}
			return f(rel, data)
		}); err != nil {
			return err
		}
	}
	if p.thirdPartyNotices != "" {
		return f(noticesName, []byte(p.thirdPartyNotices))
	}
	return nil
}

func walkResourceDir(src string, skip func(rel string, isDir bool) bool, f func(rel string, data []byte) error) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if skip != nil && skip(rel, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		// A link's content ships under the link's name, even from outside
		// the project, so a package takes no link.
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symbolic link, and a package ships no link: put the file itself in resources/, or its directory's files under a directory there", path)
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return f(rel, data)
	})
}

// credentialSuffixes are the name suffixes of private keys and key stores a
// package refuses to ship.
var credentialSuffixes = []string{".pem", ".key", ".p8", ".p12", ".pfx", ".jks", ".keystore"}

// credentialNames are the names of credential files a package refuses to
// ship, each with * for the rest of a name, as filepath.Match reads it.
var credentialNames = []string{"id_rsa*", "id_ecdsa*", "id_ed25519*", "credentials.json", "service-account*.json"}

// looksPrivate reports whether data starts a PEM block of a private key,
// as "-----BEGIN OPENSSH PRIVATE KEY-----" starts one.
func looksPrivate(data []byte) bool {
	header, _, _ := bytes.Cut(bytes.TrimLeft(data, " \t\r\n"), []byte("\n"))
	return bytes.HasPrefix(header, []byte("-----BEGIN")) && bytes.Contains(header, []byte("PRIVATE KEY-----"))
}

// dotRel reports whether a name of rel's path starts with a dot, as the
// source tree's walk leaves dotfiles and dot-directories out.
func dotRel(rel string) bool {
	for _, part := range strings.Split(rel, "/") {
		if strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}

// allowedBy reports whether allow, nsgo.yaml's resources.allow, names rel:
// each entry is a slash-separated path inside resources/, and names it and,
// for a directory, everything under it.
func allowedBy(allow []string, rel string) bool {
	for _, a := range allow {
		if a = strings.Trim(a, "/"); a != "" && (rel == a || strings.HasPrefix(rel, a+"/")) {
			return true
		}
	}
	return false
}

// resourcesRule says what a package does with the resource rel, whose
// content is data: the error refuses it, skip leaves it out without a
// word. A package takes no file that looks like a credential, and leaves
// out dotfiles and dot-directories, unless resources.allow names them —
// on the web every resource is a URL anyone can fetch, so a secret in
// resources/ would be public once the build is hosted.
func (p *project) resourcesRule(rel string, data []byte) (skip bool, err error) {
	if allowedBy(p.Resources.Allow, rel) {
		return false, nil
	}
	if dotRel(rel) {
		return true, nil
	}
	base := filepath.Base(rel)
	for _, pattern := range credentialNames {
		if ok, _ := filepath.Match(pattern, base); ok {
			return false, fmt.Errorf("resources/%s looks like a credential, which a package refuses to ship: move the file out of resources/, or name it under nsgo.yaml's resources.allow", rel)
		}
	}
	for _, suffix := range credentialSuffixes {
		if strings.HasSuffix(base, suffix) {
			return false, fmt.Errorf("resources/%s looks like a private key or key store, which a package refuses to ship: move the file out of resources/, or name it under nsgo.yaml's resources.allow", rel)
		}
	}
	if looksPrivate(data) {
		return false, fmt.Errorf("resources/%s starts a PEM private key, which a package refuses to ship: move the file out of resources/, or name it under nsgo.yaml's resources.allow", rel)
	}
	return false, nil
}
