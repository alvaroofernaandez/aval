package skills

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrCollision is a target that already holds a skill with that name.
var ErrCollision = errors.New("target already has a skill with that name")

// ErrVerify is a copy that does not match its source.
var ErrVerify = errors.New("copy does not match the source")

// Move copies the skill folder fromDir/name to toDir/name, verifies the copy,
// keeps a backup of the source in backup/name and then removes the source. A
// source that is a symlink (a skill linked in from a repository) loses only
// the link. Nothing is touched when the target already has the name.
func Move(name, fromDir, toDir, backup string) error {
	src := filepath.Join(fromDir, name)
	dst := filepath.Join(toDir, name)
	if _, err := os.Stat(src); err != nil {
		return err
	}
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("%w: %s", ErrCollision, dst)
	}
	if err := copyTree(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	if err := sameTree(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	if err := copyTree(src, filepath.Join(backup, name)); err != nil {
		return fmt.Errorf("backup of %s: %w", src, err)
	}
	if fi, err := os.Lstat(src); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return os.Remove(src)
	}
	return os.RemoveAll(src)
}

// copyTree copies the directory src (following a symlink at src itself) to dst.
func copyTree(src, dst string) error {
	root, err := filepath.EvalSymlinks(src)
	if err != nil {
		return err
	}
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(p, target)
	})
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fi.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// sameTree fails with ErrVerify unless both trees hold the same files with the
// same content.
func sameTree(a, b string) error {
	ha, err := treeHashes(a)
	if err != nil {
		return err
	}
	hb, err := treeHashes(b)
	if err != nil {
		return err
	}
	if len(ha) != len(hb) {
		return fmt.Errorf("%w: %d files against %d", ErrVerify, len(ha), len(hb))
	}
	for k, v := range ha {
		if hb[k] != v {
			return fmt.Errorf("%w: %s", ErrVerify, k)
		}
	}
	return nil
}

// treeHashes maps each file of the tree, relative, to the hash of its content.
func treeHashes(dir string) (map[string]string, error) {
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		out[rel] = fmt.Sprintf("%x", h.Sum(nil))
		return nil
	})
	return out, err
}
