package services

import (
	"bytes"
	"clustta/internal/auth_service"
	"clustta/internal/constants"
	"clustta/internal/settings"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"
)

type DashboardService struct{}

type DashboardActivityItem struct {
	ID             string `json:"id"`
	Type           string `json:"type"`
	StudioID       string `json:"studio_id"`
	StudioName     string `json:"studio_name"`
	ProjectID      string `json:"project_id"`
	ProjectName    string `json:"project_name"`
	AssetID        string `json:"asset_id"`
	CheckpointID   string `json:"checkpoint_id"`
	ActorID        string `json:"actor_id"`
	ActorName      string `json:"actor_name"`
	Summary        string `json:"summary"`
	CreatedAt      string `json:"created_at"`
	NotificationID string `json:"notification_id"`
}

type DashboardContributionDay struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type DashboardContributions struct {
	Year          int                        `json:"year"`
	Total         int                        `json:"total"`
	ProjectsCount int                        `json:"projects_count"`
	StudiosCount  int                        `json:"studios_count"`
	Days          []DashboardContributionDay `json:"days"`
}

type DashboardNotificationItem struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	ActionURL string `json:"action_url"`
	ReadAt    string `json:"read_at"`
	CreatedAt string `json:"created_at"`
}

type DashboardNotificationsResponse struct {
	Items       []DashboardNotificationItem `json:"items"`
	UnreadCount int                         `json:"unread_count"`
}

type NotificationChannelPref struct {
	UserID         string `json:"user_id"`
	Channel        string `json:"channel"`
	ExternalHandle string `json:"external_handle"`
	Verified       bool   `json:"verified"`
	Enabled        bool   `json:"enabled"`
	EventMask      string `json:"event_mask"`
	UpdatedAt      string `json:"updated_at"`
}

type AssetSubscriptionState struct {
	ProjectID  string `json:"project_id"`
	AssetID    string `json:"asset_id"`
	UserID     string `json:"user_id"`
	Subscribed bool   `json:"subscribed"`
	Muted      bool   `json:"muted"`
	CreatedAt  string `json:"created_at"`
}

var (
	dashboardHTTPClient       = &http.Client{Timeout: 10 * time.Second}
	dashboardFanoutHTTPClient = &http.Client{Timeout: 3 * time.Second}
	notificationOrigins       sync.Map
)

type privateStudioSession struct {
	host      string
	sessionID string
}

func savedPrivateStudioSessions() []privateStudioSession {
	if auth_service.GetActiveAuthMode() != auth_service.AuthModeGlobal {
		return nil
	}
	activeUser, activeErr := auth_service.GetActiveUser()
	multiToken, tokErr := auth_service.GetMultiAccountToken()
	if activeErr != nil || tokErr != nil || len(multiToken.Accounts) == 0 {
		return nil
	}
	seen := make(map[string]bool)
	sessions := make([]privateStudioSession, 0, len(multiToken.Accounts))
	for _, acct := range multiToken.Accounts {
		if acct.AuthMode != auth_service.AuthModeStudio || acct.SessionId == "" {
			continue
		}
		host := strings.TrimRight(acct.GetEffectiveHost(), "/")
		if host == "" || seen[host] {
			continue
		}
		if activeUser.Email != "" && acct.User.Email != "" && !strings.EqualFold(acct.User.Email, activeUser.Email) {
			continue
		}
		seen[host] = true
		sessions = append(sessions, privateStudioSession{
			host:      host,
			sessionID: acct.SessionId,
		})
	}
	return sessions
}

func (d *DashboardService) resolveEndpoint(globalPath string, studioPath string) (string, bool) {
	mode := auth_service.GetActiveAuthMode()
	if mode == auth_service.AuthModeOffline {
		return "", false
	}
	if mode == auth_service.AuthModeStudio {
		host := strings.TrimRight(auth_service.GetAuthHost(), "/")
		if host == "" {
			return "", false
		}
		return host + studioPath, true
	}
	return strings.TrimRight(constants.HOST, "/") + globalPath, true
}

func doDashboardRequestWithClient(client *http.Client, method, targetURL, bearerToken string, payload interface{}, out interface{}) error {
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, targetURL, bodyReader)
	if err != nil {
		return err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+bearerToken)
	} else {
		auth_service.AttachBearerToken(req)
	}
	req.Header.Set("Clustta-Agent", constants.USER_AGENT)

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("server returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func doDashboardRequest(method string, targetURL string, out interface{}) error {
	return doDashboardRequestWithClient(dashboardHTTPClient, method, targetURL, "", nil, out)
}

func loadLocalPersonalContributions(year int) (map[string]int, int) {
	dayCounts := make(map[string]int)
	projectsDir, err := settings.GetProjectDirectory()
	if err != nil || strings.TrimSpace(projectsDir) == "" {
		return dayCounts, 0
	}
	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		return dayCounts, 0
	}

	yearPrefix := fmt.Sprintf("%04d", year)
	projectsWithContribs := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".clst") {
			continue
		}
		clstPath := filepath.Join(projectsDir, entry.Name())
		db, err := sqlx.Open("sqlite3", clstPath+"?_busy_timeout=1500&mode=ro")
		if err != nil {
			continue
		}
		type dayRow struct {
			Day   string `db:"day"`
			Count int    `db:"cnt"`
		}
		var rows []dayRow
		queryErr := db.Select(&rows, `
			SELECT day, COUNT(*) AS cnt
			FROM (
				SELECT
					CASE
						WHEN typeof(created_at) IN ('integer', 'real') THEN strftime('%Y-%m-%d', created_at, 'unixepoch')
						ELSE substr(created_at, 1, 10)
					END AS day
				FROM asset_checkpoint
				WHERE trashed = 0
					AND created_at IS NOT NULL
					AND (
						(typeof(created_at) IN ('integer', 'real') AND created_at > 0)
						OR length(created_at) >= 10
					)
			)
			WHERE substr(day, 1, 4) = ?
			GROUP BY day
		`, yearPrefix)
		_ = db.Close()
		if queryErr != nil || len(rows) == 0 {
			continue
		}
		projectsWithContribs++
		for _, r := range rows {
			dayCounts[r.Day] += r.Count
		}
	}
	return dayCounts, projectsWithContribs
}

func mergeContributionDays(dayCounts map[string]int, days []DashboardContributionDay) int {
	added := 0
	for _, d := range days {
		if d.Date == "" || d.Count <= 0 {
			continue
		}
		dayCounts[d.Date] += d.Count
		added += d.Count
	}
	return added
}

// GetActivity fetches recent cross-project activity items for the current user.
func (d *DashboardService) GetActivity(limit int, studioId string) ([]DashboardActivityItem, error) {
	if limit <= 0 {
		limit = 20
	}
	params := url.Values{}
	params.Set("limit", strconv.Itoa(limit))
	if studioId != "" {
		params.Set("studio_id", studioId)
	}
	qs := "?" + params.Encode()

	seen := make(map[string]bool)
	merged := make([]DashboardActivityItem, 0, limit)
	appendUnique := func(items []DashboardActivityItem) {
		for _, item := range items {
			if item.ID != "" {
				if seen[item.ID] {
					continue
				}
				seen[item.ID] = true
			}
			merged = append(merged, item)
		}
	}

	if targetURL, ok := d.resolveEndpoint("/api/me/activity"+qs, "/v1/activity"+qs); ok {
		var result struct {
			Items []DashboardActivityItem `json:"items"`
		}
		if err := doDashboardRequest(http.MethodGet, targetURL, &result); err == nil {
			appendUnique(result.Items)
		}
	}

	if studioId == "" {
		if sessions := savedPrivateStudioSessions(); len(sessions) > 0 {
			var (
				mu sync.Mutex
				wg sync.WaitGroup
			)
			for _, s := range sessions {
				wg.Add(1)
				go func(sess privateStudioSession) {
					defer wg.Done()
					var result struct {
						Items []DashboardActivityItem `json:"items"`
					}
					if err := doDashboardRequestWithClient(
						dashboardFanoutHTTPClient,
						http.MethodGet,
						sess.host+"/v1/activity"+qs,
						sess.sessionID,
						nil,
						&result,
					); err != nil || len(result.Items) == 0 {
						return
					}
					mu.Lock()
					defer mu.Unlock()
					appendUnique(result.Items)
				}(s)
			}
			wg.Wait()
		}
	}

	sort.SliceStable(merged, func(i, j int) bool {
		return merged[i].CreatedAt > merged[j].CreatedAt
	})
	if len(merged) > limit {
		merged = merged[:limit]
	}
	return merged, nil
}

// GetContributions fetches daily contribution counts for a given year across Cloud, reachable Private studios, and Personal .clst projects.
func (d *DashboardService) GetContributions(year int) (DashboardContributions, error) {
	if year <= 0 {
		year = time.Now().UTC().Year()
	}
	qs := "?year=" + strconv.Itoa(year)
	dayCounts := make(map[string]int)
	projectsCount := 0
	studiosCount := 0

	if targetURL, ok := d.resolveEndpoint("/api/me/contributions"+qs, "/v1/contributions"+qs); ok {
		var result DashboardContributions
		if err := doDashboardRequest(http.MethodGet, targetURL, &result); err == nil {
			mergeContributionDays(dayCounts, result.Days)
			projectsCount += result.ProjectsCount
			studiosCount += result.StudiosCount
		}
	}

	// Include local Personal .clst contributions.
	localCounts, localProjects := loadLocalPersonalContributions(year)
	if localProjects > 0 {
		for day, cnt := range localCounts {
			dayCounts[day] += cnt
		}
		projectsCount += localProjects
		studiosCount++
	}

	// When authenticated on Cloud, fan out in parallel to any saved Private Studio sessions matching the same email.
	if sessions := savedPrivateStudioSessions(); len(sessions) > 0 {
		var (
			mu sync.Mutex
			wg sync.WaitGroup
		)
		for _, s := range sessions {
			wg.Add(1)
			go func(sess privateStudioSession) {
				defer wg.Done()
				var studioRes DashboardContributions
				err := doDashboardRequestWithClient(
					dashboardFanoutHTTPClient,
					http.MethodGet,
					sess.host+"/v1/contributions"+qs,
					sess.sessionID,
					nil,
					&studioRes,
				)
				if err != nil || studioRes.Total == 0 {
					return
				}
				mu.Lock()
				defer mu.Unlock()
				mergeContributionDays(dayCounts, studioRes.Days)
				projectsCount += studioRes.ProjectsCount
				studiosCount++
			}(s)
		}
		wg.Wait()
	}

	dates := make([]string, 0, len(dayCounts))
	total := 0
	for date, cnt := range dayCounts {
		if cnt > 0 {
			dates = append(dates, date)
			total += cnt
		}
	}
	sort.Strings(dates)

	days := make([]DashboardContributionDay, 0, len(dates))
	for _, date := range dates {
		days = append(days, DashboardContributionDay{Date: date, Count: dayCounts[date]})
	}

	return DashboardContributions{
		Year:          year,
		Total:         total,
		ProjectsCount: projectsCount,
		StudiosCount:  studiosCount,
		Days:          days,
	}, nil
}

// GetNotifications fetches user notifications and unread count.
func (d *DashboardService) GetNotifications(unreadOnly bool, limit int) (DashboardNotificationsResponse, error) {
	if limit <= 0 {
		limit = 20
	}
	params := url.Values{}
	params.Set("limit", strconv.Itoa(limit))
	if unreadOnly {
		params.Set("unread_only", "true")
	}
	qs := "?" + params.Encode()

	seen := make(map[string]bool)
	merged := make([]DashboardNotificationItem, 0, limit)
	totalUnread := 0

	appendNotifications := func(items []DashboardNotificationItem, origin *privateStudioSession) {
		for _, item := range items {
			if item.ID != "" {
				if seen[item.ID] {
					continue
				}
				seen[item.ID] = true
				if origin != nil {
					notificationOrigins.Store(item.ID, *origin)
				} else {
					notificationOrigins.Delete(item.ID)
				}
			}
			merged = append(merged, item)
		}
	}

	if targetURL, ok := d.resolveEndpoint("/api/me/notifications"+qs, "/v1/me/notifications"+qs); ok {
		var result DashboardNotificationsResponse
		if err := doDashboardRequest(http.MethodGet, targetURL, &result); err == nil {
			appendNotifications(result.Items, nil)
			totalUnread += result.UnreadCount
		}
	}

	if sessions := savedPrivateStudioSessions(); len(sessions) > 0 {
		var (
			mu sync.Mutex
			wg sync.WaitGroup
		)
		for _, s := range sessions {
			wg.Add(1)
			go func(sess privateStudioSession) {
				defer wg.Done()
				var result DashboardNotificationsResponse
				if err := doDashboardRequestWithClient(
					dashboardFanoutHTTPClient,
					http.MethodGet,
					sess.host+"/v1/me/notifications"+qs,
					sess.sessionID,
					nil,
					&result,
				); err != nil {
					return
				}
				mu.Lock()
				defer mu.Unlock()
				origin := sess
				appendNotifications(result.Items, &origin)
				totalUnread += result.UnreadCount
			}(s)
		}
		wg.Wait()
	}

	sort.SliceStable(merged, func(i, j int) bool {
		return merged[i].CreatedAt > merged[j].CreatedAt
	})
	if len(merged) > limit {
		merged = merged[:limit]
	}
	return DashboardNotificationsResponse{
		Items:       merged,
		UnreadCount: totalUnread,
	}, nil
}

// MarkNotificationRead marks one notification read.
func (d *DashboardService) MarkNotificationRead(id string) error {
	if id == "" {
		return nil
	}
	escaped := url.PathEscape(id)
	if origin, ok := notificationOrigins.Load(id); ok {
		if sess, valid := origin.(privateStudioSession); valid && sess.host != "" && sess.sessionID != "" {
			return doDashboardRequestWithClient(
				dashboardFanoutHTTPClient,
				http.MethodPost,
				sess.host+"/v1/me/notifications/"+escaped+"/read",
				sess.sessionID,
				nil,
				nil,
			)
		}
	}
	targetURL, ok := d.resolveEndpoint("/api/me/notifications/"+escaped+"/read", "/v1/me/notifications/"+escaped+"/read")
	if !ok {
		return nil
	}
	return doDashboardRequest(http.MethodPost, targetURL, nil)
}

// MarkAllNotificationsRead marks all notifications read for the current user.
func (d *DashboardService) MarkAllNotificationsRead() error {
	var firstErr error
	if targetURL, ok := d.resolveEndpoint("/api/me/notifications/read-all", "/v1/me/notifications/read-all"); ok {
		firstErr = doDashboardRequest(http.MethodPost, targetURL, nil)
	}
	if sessions := savedPrivateStudioSessions(); len(sessions) > 0 {
		var wg sync.WaitGroup
		for _, s := range sessions {
			wg.Add(1)
			go func(sess privateStudioSession) {
				defer wg.Done()
				_ = doDashboardRequestWithClient(
					dashboardFanoutHTTPClient,
					http.MethodPost,
					sess.host+"/v1/me/notifications/read-all",
					sess.sessionID,
					nil,
					nil,
				)
			}(s)
		}
		wg.Wait()
	}
	return firstErr
}

// GetNotificationChannels fetches notification channel preferences for the active account.
func (d *DashboardService) GetNotificationChannels() ([]NotificationChannelPref, error) {
	targetURL, ok := d.resolveEndpoint("/api/me/notification-channels", "/v1/me/notification-channels")
	if !ok {
		return []NotificationChannelPref{}, nil
	}
	var result struct {
		Items []NotificationChannelPref `json:"items"`
	}
	if err := doDashboardRequest(http.MethodGet, targetURL, &result); err != nil {
		return nil, err
	}
	if result.Items == nil {
		return []NotificationChannelPref{}, nil
	}
	return result.Items, nil
}

// SaveNotificationChannel updates a user's channel preference (handle, enabled, event mask).
func (d *DashboardService) SaveNotificationChannel(channel string, handle string, enabled bool, eventMask string) (NotificationChannelPref, error) {
	escaped := url.PathEscape(strings.TrimSpace(channel))
	targetURL, ok := d.resolveEndpoint("/api/me/notification-channels/"+escaped, "/v1/me/notification-channels/"+escaped)
	if !ok {
		return NotificationChannelPref{}, fmt.Errorf("offline mode does not support notification channels")
	}
	var out NotificationChannelPref
	err := doDashboardRequestWithClient(
		dashboardHTTPClient,
		http.MethodPut,
		targetURL,
		"",
		map[string]interface{}{
			"external_handle": handle,
			"enabled":         enabled,
			"event_mask":      eventMask,
		},
		&out,
	)
	return out, err
}

// RequestChannelVerification sends a 6-digit Studio Bot verification DM to the user's handle.
func (d *DashboardService) RequestChannelVerification(channel string, handle string, studioId string) error {
	escaped := url.PathEscape(strings.TrimSpace(channel))
	targetURL, ok := d.resolveEndpoint("/api/me/notification-channels/"+escaped+"/verify", "/v1/me/notification-channels/"+escaped+"/verify")
	if !ok {
		return fmt.Errorf("offline mode does not support channel verification")
	}
	return doDashboardRequestWithClient(
		dashboardHTTPClient,
		http.MethodPost,
		targetURL,
		"",
		map[string]string{
			"external_handle": handle,
			"studio_id":       studioId,
		},
		nil,
	)
}

// ConfirmChannelVerification validates the 6-digit verification code for Discord/Slack.
func (d *DashboardService) ConfirmChannelVerification(channel string, code string) (NotificationChannelPref, error) {
	escaped := url.PathEscape(strings.TrimSpace(channel))
	targetURL, ok := d.resolveEndpoint("/api/me/notification-channels/"+escaped+"/confirm", "/v1/me/notification-channels/"+escaped+"/confirm")
	if !ok {
		return NotificationChannelPref{}, fmt.Errorf("offline mode does not support channel verification")
	}
	var out NotificationChannelPref
	err := doDashboardRequestWithClient(
		dashboardHTTPClient,
		http.MethodPost,
		targetURL,
		"",
		map[string]string{"code": code},
		&out,
	)
	return out, err
}

// GetAssetSubscription returns watch/mute state for an asset.
func (d *DashboardService) GetAssetSubscription(projectId string, assetId string) (AssetSubscriptionState, error) {
	if projectId == "" || assetId == "" {
		return AssetSubscriptionState{}, nil
	}
	path := fmt.Sprintf("/subscriptions/%s/%s", url.PathEscape(projectId), url.PathEscape(assetId))
	targetURL, ok := d.resolveEndpoint("/api/me"+path, "/v1/me"+path)
	if !ok {
		return AssetSubscriptionState{ProjectID: projectId, AssetID: assetId}, nil
	}
	var out AssetSubscriptionState
	if err := doDashboardRequest(http.MethodGet, targetURL, &out); err != nil {
		return AssetSubscriptionState{ProjectID: projectId, AssetID: assetId}, nil
	}
	return out, nil
}

// SetAssetSubscription creates, updates, or removes an asset watch/mute override.
func (d *DashboardService) SetAssetSubscription(projectId string, assetId string, subscribed bool, muted bool) (AssetSubscriptionState, error) {
	path := fmt.Sprintf("/subscriptions/%s/%s", url.PathEscape(projectId), url.PathEscape(assetId))
	targetURL, ok := d.resolveEndpoint("/api/me"+path, "/v1/me"+path)
	if !ok {
		return AssetSubscriptionState{}, fmt.Errorf("offline mode does not support asset subscriptions")
	}
	var out AssetSubscriptionState
	err := doDashboardRequestWithClient(
		dashboardHTTPClient,
		http.MethodPut,
		targetURL,
		"",
		map[string]bool{
			"subscribed": subscribed,
			"muted":      muted,
		},
		&out,
	)
	return out, err
}

// GetUserPhoto fetches a user's avatar photo as a data URI, or empty string if unset.
func (d *DashboardService) GetUserPhoto(userId string) (string, error) {
	if strings.TrimSpace(userId) == "" {
		return "", nil
	}
	raw, err := auth_service.FetchUserPhoto(strings.TrimSpace(userId))
	if err != nil || len(raw) == 0 {
		return "", nil
	}
	mimeType := http.DetectContentType(raw)
	if !strings.HasPrefix(mimeType, "image/") {
		mimeType = "image/png"
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(raw), nil
}
