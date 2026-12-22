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
	ErrUnsupportedRoute = errors.New("changes endpoint not supported")
)

// SyncOptions configures an atomic /sync/changes fetch-and-apply cycle.
type SyncOptions struct {
	BearerToken string
	Admit       func(context.Context, string) (context.Context, func(), bool, error)
	ShouldApply func() bool
}

// ChangesURL converts a project URL into its RFC 053 incremental changes endpoint.
func ChangesURL(remoteURL, cursor string) (string, error) {
	base, err := projectSyncURL(remoteURL, "changes")
	if err != nil {
		return "", err
	}
	if cursor == "" {
		return base, nil
	}
	parsed, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	q := parsed.Query()
	q.Set("cursor", cursor)
	parsed.RawQuery = q.Encode()
	return parsed.String(), nil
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

// UpdateProject fetches incremental changes (or a snapshot) from /sync/changes and merges them safely.
func UpdateProject(ctx context.Context, projectPath, remoteUrl, userId string) error {
	_, err := UpdateProjectWithResult(ctx, projectPath, remoteUrl, userId)
	return err
}

// UpdateProjectWithResult runs a metadata-only /sync/changes merge cycle.
func UpdateProjectWithResult(ctx context.Context, projectPath, remoteUrl, userId string) (ApplyResult, error) {
	result, _, err := SyncProjectOnce(ctx, projectPath, remoteUrl, userId, SyncOptions{
		BearerToken: auth_service.GetActiveBearerToken(),
	})
	return result, err
}

// SyncProjectOnce captures the local marker once, fetches /sync/changes outside
// locks, validates response identity, and commits the 3-way merge atomically.
func SyncProjectOnce(
	ctx context.Context,
	projectPath, remoteURL, userID string,
	opts SyncOptions,
) (result ApplyResult, deferred bool, err error) {
	if err = ctx.Err(); err != nil {
		return ApplyResult{}, false, err
	}
	projectID, capturedToken, cursor, capturedGen, err := readLocalMarker(projectPath, userID)
	if err != nil {
		return ApplyResult{}, false, err
	}

	changesResp, err := FetchChangesWithToken(ctx, remoteURL, opts.BearerToken, cursor)
	if err != nil {
		if errors.Is(err, ErrAccessRevoked) {
			markProjectAccessRevoked(projectPath, userID)
		}
		return ApplyResult{}, false, err
	}
	if err = validateChangesResponse(changesResp, userID, projectID); err != nil {
		return ApplyResult{}, false, err
	}
	if changesResp.Mode == pb.ReplicaChangesMode_REPLICA_CHANGES_MODE_UP_TO_DATE && changesResp.SyncToken == capturedToken {
		return ApplyResult{SyncToken: changesResp.SyncToken, Generation: capturedGen}, false, nil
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
	currentProjectID, err := utils.GetProjectId(tx)
	if err != nil {
		return ApplyResult{}, false, err
	}
	result, err = ApplyChanges(applyCtx, tx, userID, currentProjectID, changesResp, ExpectedMarker{
		Check:      true,
		SyncToken:  capturedToken,
		Generation: capturedGen,
	})
	if err != nil {
		return ApplyResult{}, false, err
	}
	if err = tx.Commit(); err != nil {
		return ApplyResult{}, false, err
	}
	return result, false, nil
}

func readLocalMarker(projectPath, accountID string) (projectID, token, cursor string, generation int64, err error) {
	dbConn, err := utils.OpenDbReadOnly(projectPath)
	if err != nil {
		return "", "", "", 0, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return "", "", "", 0, err
	}
	defer tx.Rollback()
	projectID, err = utils.GetProjectId(tx)
	if err != nil {
		return "", "", "", 0, err
	}
	token, err = utils.GetProjectSyncToken(tx)
	if err != nil {
		return "", "", "", 0, err
	}
	if projectID == "" {
		return "", token, "", 0, nil
	}
	state, found, err := LoadReplicaState(tx, accountID, projectID)
	if err != nil {
		return "", "", "", 0, err
	}
	if found && !state.HasDeferredUpdates && !state.AccessRevoked {
		cursor = state.AppliedCursor
	}
	return projectID, token, cursor, state.ReplicaGeneration, nil
}

func FetchChangesWithToken(ctx context.Context, remoteURL, bearerToken, cursor string) (*pb.ReplicaChangesResponse, error) {
	changesURL, err := ChangesURL(remoteURL, cursor)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, changesURL, nil)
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
		return nil, fmt.Errorf("changes request failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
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
	changes := &pb.ReplicaChangesResponse{}
	if err := proto.Unmarshal(raw, changes); err != nil {
		return nil, fmt.Errorf("invalid changes protobuf: %w", err)
	}
	return changes, nil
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
