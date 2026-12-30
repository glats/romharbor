package rom

import (
	"fmt"
	"strings"
)

// InstallPlan is what the domain decides about a published file before it is
// downloaded.
type InstallPlan struct {
	folder  string
	base    string
	ext     string
	archive bool
	size    int64
}

func NewInstallPlan(folder, base, ext string, archive bool, size int64) InstallPlan {
	return InstallPlan{folder: folder, base: base, ext: ext, archive: archive, size: size}
}

func (p InstallPlan) Folder() string { return p.folder }
func (p InstallPlan) Base() string   { return p.base }
func (p InstallPlan) Ext() string    { return p.ext }
func (p InstallPlan) Archive() bool  { return p.archive }
func (p InstallPlan) Size() int64    { return p.size }

func (p Platform) PlanInstall(file File) (InstallPlan, error) {
	base, ext, err := SplitFileName(file.Name)
	if err != nil {
		return InstallPlan{}, err
	}
	folder, err := p.Destination()
	if err != nil {
		return InstallPlan{}, permanent(err)
	}
	plan := InstallPlan{folder: folder, base: base, ext: ext, size: file.Size}
	switch {
	case ArchiveExtension(ext):
		plan.archive = !AcceptsExtension(p.extensions, ext)
		return plan, nil
	case file.Archive:
		return InstallPlan{}, permanent(fmt.Errorf("romcatalog: unsupported archive format for %s", file.Name))
	case ext == "":
		return InstallPlan{}, permanent(fmt.Errorf("romcatalog: %s has no extension to install under", file.Name))
	case !AcceptsExtension(p.extensions, ext):
		return InstallPlan{}, permanent(fmt.Errorf("romcatalog: %s is not a ROM for the %s library", file.Name, folder))
	}
	return plan, nil
}

type ExistingFile struct {
	exists  bool
	regular bool
	size    int64
}

func NewExistingFile(exists, regular bool, size int64) ExistingFile {
	return ExistingFile{exists: exists, regular: regular, size: size}
}

func (f ExistingFile) Exists() bool  { return f.exists }
func (f ExistingFile) Regular() bool { return f.regular }
func (f ExistingFile) Size() int64   { return f.size }

func SkipInstall(plan InstallPlan, existing ExistingFile) bool {
	if plan.archive {
		return false
	}
	if !existing.exists || !existing.regular {
		return false
	}
	if plan.size <= 0 {
		return false
	}
	return existing.size == plan.size
}

func SkipSet(index ExistingFile) bool {
	return index.exists && index.regular
}

// LibraryPath returns the path of a file or a folder inside the library,
// relative to the library root and separated by slashes. The folder and the
// name must be plain names, so the path always stays inside the library: the
// library root itself, a parent folder and a nested path are refused.
func LibraryPath(folder, name string) (string, error) {
	if !plainName(folder) {
		return "", fmt.Errorf("romcatalog: the library folder %q is not a folder of the library: %w", folder, ErrOutsideLibrary)
	}
	if !plainName(name) {
		return "", fmt.Errorf("romcatalog: the file %q is not a file of the library: %w", name, ErrOutsideLibrary)
	}
	return folder + "/" + name, nil
}

// AcceptsExtension reports whether ext is one of the accepted extensions,
// compared exactly and without case.
func AcceptsExtension(exts []string, ext string) bool {
	for _, e := range exts {
		if strings.EqualFold(e, ext) {
			return true
		}
	}
	return false
}

// plainName reports whether the name is a single element of a path: no
// separator, no parent reference and no drive letter.
func plainName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, `/\`) {
		return false
	}
	return len(name) < 2 || name[1] != ':'
}
