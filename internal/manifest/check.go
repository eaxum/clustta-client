package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"strings"
)

const (
	StateOK           = "ok"
	StateMissing      = "missing"
	StateModified     = "modified"
	StateSizeMismatch = "size_mismatch"
)

type CheckEntryResult struct {
	AssetID        string `json:"asset_id"`
	AssetPath      string `json:"asset_path"`
	TargetPath     string `json:"target_path"`
	CheckpointID   string `json:"checkpoint_id"`
	State          string `json:"state"`
	ExpectedSHA256 string `json:"expected_sha256"`
	ActualSHA256   string `json:"actual_sha256,omitempty"`
}

type CheckReport struct {
	OK      bool               `json:"ok"`
	Entries []CheckEntryResult `json:"entries"`
}

func fileSHA256(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// CheckLockfile compares on-disk files under output_dir against lockfile hashes offline.
func CheckLockfile(repoRoot string, lock Lockfile) (CheckReport, error) {
	outputRoot, err := OutputRoot(repoRoot, lock.OutputDir)
	if err != nil {
		return CheckReport{}, err
	}
	report := CheckReport{
		OK:      true,
		Entries: make([]CheckEntryResult, 0, len(lock.Entries)),
	}
	for _, entry := range lock.Entries {
		target, err := SafeTargetPath(outputRoot, entry.AssetPath)
		if err != nil {
			return CheckReport{}, err
		}
		res := CheckEntryResult{
			AssetID:        entry.AssetID,
			AssetPath:      entry.AssetPath,
			TargetPath:     target,
			CheckpointID:   entry.CheckpointID,
			ExpectedSHA256: strings.ToLower(entry.SHA256),
		}
		_, statErr := os.Stat(target)
		if os.IsNotExist(statErr) {
			res.State = StateMissing
			report.OK = false
			report.Entries = append(report.Entries, res)
			continue
		}
		if statErr != nil {
			return CheckReport{}, statErr
		}
		actualHash, actualSize, hashErr := fileSHA256(target)
		if hashErr != nil {
			return CheckReport{}, hashErr
		}
		res.ActualSHA256 = actualHash
		switch {
		case entry.SHA256 != "" && !strings.EqualFold(actualHash, entry.SHA256):
			res.State = StateModified
			report.OK = false
		case entry.Size > 0 && actualSize != entry.Size:
			res.State = StateSizeMismatch
			report.OK = false
		default:
			res.State = StateOK
		}
		report.Entries = append(report.Entries, res)
	}
	return report, nil
}
