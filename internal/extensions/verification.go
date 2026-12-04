package extensions

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

var trustedPackageContentChecksums = map[string]string{
	"ayon@1.0.0":     "717d7f1d8f0f92dd590a9f11c15c5b0c5fbbe8a28b4551a8dd1cfc9e5feff029",
	"kitsu@1.0.0":    "ca56af64fd37934c7db529f59b3995acf4396e472c93da0e5b2bf17d0969127b",
	"stairway@1.0.0": "6279a22a395407412775dedf2fa18393798d55923558a08b232b458fb452fa6d",
	"stairway@1.1.0": "bcade654980c8e7788ffe5c777449a0c4cf9c0824aea16e4757a462c108ae7d0",
}

func verifyInstalledPackage(extensionPath string, manifest Manifest) (bool, error) {
	expected, trusted := trustedPackageContentChecksums[manifest.ID+"@"+manifest.Version]
	if !trusted {
		return false, nil
	}
	actual, err := extensionContentChecksum(extensionPath)
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare([]byte(actual), []byte(expected)) == 1, nil
}

func extensionContentChecksum(extensionPath string) (string, error) {
	paths := []string{}
	err := filepath.WalkDir(extensionPath, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 || !entry.Type().IsRegular() {
			return fmt.Errorf("unsupported extension package file: %s", path)
		}
		relative, err := filepath.Rel(extensionPath, path)
		if err != nil {
			return err
		}
		paths = append(paths, filepath.ToSlash(relative))
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(paths)
	hash := sha256.New()
	for _, relative := range paths {
		if _, err := hash.Write([]byte(relative)); err != nil {
			return "", err
		}
		if _, err := hash.Write([]byte{0}); err != nil {
			return "", err
		}
		file, err := os.Open(filepath.Join(extensionPath, filepath.FromSlash(relative)))
		if err != nil {
			return "", err
		}
		_, copyErr := io.Copy(hash, file)
		closeErr := file.Close()
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		if _, err := hash.Write([]byte{0}); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
