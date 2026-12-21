// Package update implements the non-destructive background replica sync merge
// using RFC 054's 3-way baseline applicator, keeping network I/O outside SQLite
// transactions.
package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"clustta/internal/auth_service"
	"clustta/internal/constants"
	"clustta/internal/projecthttp"
	pb "clustta/internal/repository/repositorypb"
	"clustta/internal/utils"

	kzstd "github.com/klauspost/compress/zstd"
	"google.golang.org/protobuf/proto"
)

const (
	MaxMetadataBytes     = 64 << 20
	snapshotFetchTimeout = 60 * time.Second
)

var (
	ErrUnauthorized     = errors.New("authentication required")
	ErrAccessRevoked    = errors.New("project access revoked")
	ErrProjectNotFound  = errors.New("project not found")
	ErrUnsupportedRoute = errors.New("snapshot endpoint not supported")
)

// SyncOptions configures an atomic snapshot fetch-and-apply cycle.
type SyncOptions struct {
	BearerToken   string
	ExpectedToken string
	ExpectedGen   int64
	Admit         func(context.Context, string) (context.Context, func(), bool, error)
	ShouldApply   func() bool
}

// SnapshotURL converts a project URL into its RFC 054 snapshot endpoint.
func SnapshotURL(remoteURL string) (string, error) {
	return projectSyncURL(remoteURL, "snapshot")
}

// PublishURL converts a project URL into its RFC 054 publish endpoint.
func PublishURL(remoteURL string) (string, error) {
	return projectSyncURL(remoteURL, "publish")
}

func projectSyncURL(remoteURL, action string) (string, error) {
	parsed, err := url.Parse(strings.TrimRight(remoteURL, "/"))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid remote url: %s", remoteURL)
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/sync/" + action
	return parsed.String(), nil
}

// SyncEventsURL converts a project URL into its SSE sync-events endpoint.
func SyncEventsURL(remoteURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimRight(remoteURL, "/"))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid remote url: %s", remoteURL)
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/sync-events"
	return parsed.String(), nil
}

// UpdateProject fetches an authorized snapshot and merges it safely into the local replica.
func UpdateProject(ctx context.Context, projectPath, remoteUrl, userId string) error {
	_, err := UpdateProjectWithResult(ctx, projectPath, remoteUrl, userId)
	return err
}

// UpdateProjectWithResult runs a metadata-only RFC 054 snapshot merge cycle.
func UpdateProjectWithResult(ctx context.Context, projectPath, remoteUrl, userId string) (ApplyResult, error) {
	result, _, err := SyncProjectOnce(ctx, projectPath, remoteUrl, userId, SyncOptions{
		BearerToken: auth_service.GetActiveBearerToken(),
	})
	return result, err
}

// SyncProjectOnce fetches a snapshot outside locks, optionally acquires admission
// for the SQLite commit phase, and applies the 3-way baseline merge.
func SyncProjectOnce(
	ctx context.Context,
	projectPath, remoteURL, userID string,
	opts SyncOptions,
) (result ApplyResult, deferred bool, err error) {
	if err = ctx.Err(); err != nil {
		return ApplyResult{}, false, err
	}
	snap, err := FetchSnapshotWithToken(ctx, remoteURL, opts.BearerToken)
	if err != nil {
		if errors.Is(err, ErrAccessRevoked) {
			markProjectAccessRevoked(projectPath, userID)
		}
		return ApplyResult{}, false, err
	}
	if err = ctx.Err(); err != nil {
		return ApplyResult{}, false, err
	}
	if opts.ShouldApply != nil && !opts.ShouldApply() {
		return ApplyResult{}, false, nil
	}

	applyCtx := ctx
	release := func() {}
	if opts.Admit != nil {
		var admitted bool
		applyCtx, release, admitted, err = opts.Admit(ctx, projectPath)
		if err != nil || !admitted {
			return ApplyResult{}, true, err
		}
	}
	defer release()

	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return ApplyResult{}, false, err
	}
	defer dbConn.Close()

	tx, err := dbConn.Beginx()
	if err != nil {
		return ApplyResult{}, false, err
	}
	defer tx.Rollback()

	if (opts.ShouldApply != nil && !opts.ShouldApply()) || applyCtx.Err() != nil {
		return ApplyResult{}, false, applyCtx.Err()
	}
	projectID, err := utils.GetProjectId(tx)
	if err != nil {
		return ApplyResult{}, false, err
	}
	result, err = ApplySnapshot(applyCtx, tx, userID, projectID, snap, opts.ExpectedToken, opts.ExpectedGen)
	if err != nil {
		return ApplyResult{}, false, err
	}
	if err = tx.Commit(); err != nil {
		return ApplyResult{}, false, err
	}
	return result, false, nil
}

func FetchSnapshot(ctx context.Context, remoteURL string) (*pb.ReplicaSnapshot, error) {
	return FetchSnapshotWithToken(ctx, remoteURL, auth_service.GetActiveBearerToken())
}

func FetchSnapshotWithToken(ctx context.Context, remoteURL, bearerToken string) (*pb.ReplicaSnapshot, error) {
	snapshotURL, err := SnapshotURL(remoteURL)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, snapshotURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Clustta-Agent", constants.USER_AGENT)
	auth_service.AttachSpecificBearerToken(req, bearerToken)

	client := &http.Client{Timeout: snapshotFetchTimeout}
	resp, err := projecthttp.New(client).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return nil, ErrUnauthorized
	case http.StatusForbidden:
		return nil, ErrAccessRevoked
	case http.StatusNotFound:
		return nil, ErrProjectNotFound
	case http.StatusMethodNotAllowed:
		return nil, ErrUnsupportedRoute
	case http.StatusOK:
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("snapshot request failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	raw, err := readBoundedBody(resp.Body, MaxMetadataBytes)
	if err != nil {
		return nil, err
	}
	if resp.Header.Get("Content-Encoding") == "zstd" {
		raw, err = decompressZstd(raw, MaxMetadataBytes)
		if err != nil {
			return nil, err
		}
	}
	snapshot := &pb.ReplicaSnapshot{}
	if err := proto.Unmarshal(raw, snapshot); err != nil {
		return nil, fmt.Errorf("invalid snapshot protobuf: %w", err)
	}
	return snapshot, nil
}

func markProjectAccessRevoked(projectPath, accountID string) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return
	}
	defer tx.Rollback()
	projectID, err := utils.GetProjectId(tx)
	if err != nil || projectID == "" {
		return
	}
	if err := SetAccessRevoked(tx, accountID, projectID, true); err != nil {
		return
	}
	_ = tx.Commit()
}

func readBoundedBody(r io.Reader, limit int) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, fmt.Errorf("response exceeds %d bytes", limit)
	}
	return data, nil
}

func decompressZstd(src []byte, limit int) ([]byte, error) {
	dec, err := kzstd.NewReader(nil, kzstd.WithDecoderMaxMemory(uint64(limit)))
	if err != nil {
		return nil, err
	}
	defer dec.Close()
	out, err := dec.DecodeAll(src, nil)
	if err != nil {
		return nil, err
	}
	if len(out) > limit {
		return nil, fmt.Errorf("decompressed payload exceeds %d bytes", limit)
	}
	return out, nil
}
