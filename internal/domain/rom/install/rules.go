package install

import (
	"fmt"
	"path"

	"app.ddd/internal/domain/rom/catalog"
)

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

func PlanInstall(p catalog.Platform, file catalog.File) (InstallPlan, error) {
	base, ext, err := catalog.SplitFileName(file.Name())
	if err != nil {
		return InstallPlan{}, err
	}
	folder, err := p.Destination()
	if err != nil {
		return InstallPlan{}, permanent(err)
	}
	plan := InstallPlan{folder: folder, base: base, ext: ext, size: file.Size()}
	switch {
	case catalog.ArchiveExtension(ext):
		plan.archive = !p.Accepts(ext)
		return plan, nil
	case file.Archive():
		return InstallPlan{}, permanent(fmt.Errorf("unsupported archive format for %s", file.Name()))
	case ext == "":
		return InstallPlan{}, permanent(fmt.Errorf("%s has no extension to install under", file.Name()))
	case !p.Accepts(ext):
		return InstallPlan{}, permanent(fmt.Errorf("%s is not a ROM for the %s library", file.Name(), folder))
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

func SkipInstall(plan InstallPlan, existing ExistingFile) bool {
	if plan.archive || plan.size <= 0 {
		return false
	}
	return existing.exists && existing.regular && existing.size == plan.size
}

func SkipSet(index ExistingFile) bool {
	return index.exists && index.regular
}

func LibraryPath(folder, file string) (string, error) {
	if !catalog.IsPlainName(folder) || !catalog.IsPlainName(file) {
		return "", fmt.Errorf("%w: %s/%s", catalog.ErrOutsideLibrary, folder, file)
	}
	return path.Join(folder, file), nil
}
