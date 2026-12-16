package services

import (
	"clustta/internal/auth_service"
	"clustta/internal/constants"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type DashboardService struct{}

type DashboardActivityItem struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	StudioID    string `json:"studio_id"`
	StudioName  string `json:"studio_name"`
	ProjectID   string `json:"project_id"`
	ProjectName string `json:"project_name"`
	ActorID     string `json:"actor_id"`
	ActorName   string `json:"actor_name"`
	Summary     string `json:"summary"`
	CreatedAt   string `json:"created_at"`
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

var dashboardHTTPClient = &http.Client{Timeout: 10 * time.Second}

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

func doDashboardRequest(method string, targetURL string, out interface{}) error {
	req, err := http.NewRequest(method, targetURL, nil)
	if err != nil {
		return err
	}
	auth_service.AttachBearerToken(req)
	req.Header.Set("Clustta-Agent", constants.USER_AGENT)

	resp, err := dashboardHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("server returned %d: %s", resp.StatusCode, string(body))
	}

	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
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
	targetURL, ok := d.resolveEndpoint("/api/me/activity"+qs, "/v1/activity"+qs)
	if !ok {
		return []DashboardActivityItem{}, nil
	}
	var result struct {
		Items []DashboardActivityItem `json:"items"`
	}
	if err := doDashboardRequest(http.MethodGet, targetURL, &result); err != nil {
		return []DashboardActivityItem{}, nil
	}
	if result.Items == nil {
		return []DashboardActivityItem{}, nil
	}
	return result.Items, nil
}

// GetContributions fetches daily contribution counts for a given year.
func (d *DashboardService) GetContributions(year int) (DashboardContributions, error) {
	if year <= 0 {
		year = time.Now().UTC().Year()
	}
	qs := "?year=" + strconv.Itoa(year)
	empty := DashboardContributions{Year: year, Days: []DashboardContributionDay{}}
	targetURL, ok := d.resolveEndpoint("/api/me/contributions"+qs, "/v1/contributions"+qs)
	if !ok {
		return empty, nil
	}
	var result DashboardContributions
	if err := doDashboardRequest(http.MethodGet, targetURL, &result); err != nil {
		return empty, nil
	}
	if result.Days == nil {
		result.Days = []DashboardContributionDay{}
	}
	return result, nil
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
	empty := DashboardNotificationsResponse{Items: []DashboardNotificationItem{}}
	targetURL, ok := d.resolveEndpoint("/api/me/notifications"+qs, "/v1/me/notifications"+qs)
	if !ok {
		return empty, nil
	}
	var result DashboardNotificationsResponse
	if err := doDashboardRequest(http.MethodGet, targetURL, &result); err != nil {
		return empty, nil
	}
	if result.Items == nil {
		result.Items = []DashboardNotificationItem{}
	}
	return result, nil
}

// MarkNotificationRead marks one notification read.
func (d *DashboardService) MarkNotificationRead(id string) error {
	if id == "" {
		return nil
	}
	escaped := url.PathEscape(id)
	targetURL, ok := d.resolveEndpoint("/api/me/notifications/"+escaped+"/read", "/v1/me/notifications/"+escaped+"/read")
	if !ok {
		return nil
	}
	return doDashboardRequest(http.MethodPost, targetURL, nil)
}

// MarkAllNotificationsRead marks all notifications read for the current user.
func (d *DashboardService) MarkAllNotificationsRead() error {
	targetURL, ok := d.resolveEndpoint("/api/me/notifications/read-all", "/v1/me/notifications/read-all")
	if !ok {
		return nil
	}
	return doDashboardRequest(http.MethodPost, targetURL, nil)
}
