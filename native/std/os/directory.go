package os

import "io/fs"

func openDir(name string) (*File, error) { return Open(name) }
func newDirFile(fd int, name string) (*File, error) {
	return newFile(fd, name, kindNoPoll, false), nil
}

func (f *File) lstatat(name string) (FileInfo, error) {
	info, err := lstatat(f.pfd.Sysfd, name)
	if err != nil {
		return nil, &PathError{Op: "fstatat", Path: f.name + "/" + name, Err: err}
	}
	return info, nil
}

type directoryEntry struct {
	parent, name string
	mode         FileMode
}

func (d *directoryEntry) Name() string            { return d.name }
func (d *directoryEntry) IsDir() bool             { return d.mode.IsDir() }
func (d *directoryEntry) Type() FileMode          { return d.mode }
func (d *directoryEntry) Info() (FileInfo, error) { return Lstat(d.parent + "/" + d.name) }
func (d *directoryEntry) String() string          { return fs.FormatDirEntry(d) }

func newUnixDirent(parent *File, name string, mode FileMode) (DirEntry, error) {
	// An entry opened under a Root must never be resolved later against the cwd.
	if parent.inRoot || mode == ^FileMode(0) {
		info, err := parent.lstatat(name)
		if err != nil {
			return nil, err
		}
		return fs.FileInfoToDirEntry(info), nil
	}
	return &directoryEntry{parent.name, name, mode}, nil
}
