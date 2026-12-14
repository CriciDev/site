package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const githubAPI = "https://api.github.com"

var errRepositoryHidden = errors.New("repositório público indisponível")

type githubClient struct {
	base string
	http *http.Client
}

type githubSnapshot struct {
	Name         string
	Description  string
	Stars        int
	Languages    []string
	Contributors *int
	Issues       []githubIssue
	Activity     []githubActivity
}

type githubIssue struct {
	Number int
	Title  string
	Label  string
}

type githubActivity struct {
	Title string
	Type  string
	Path  string
	Date  time.Time
}

type githubStatusError struct {
	code       int
	throttled  bool
	retryAfter time.Time
}

func (e *githubStatusError) Error() string {
	return fmt.Sprintf("GitHub retornou HTTP %d", e.code)
}

func (api githubClient) fetch(ctx context.Context, path string, target any) (http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api.base+path, nil)
	if err != nil {
		return nil, errors.New("requisição GitHub inválida")
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "CriciumaDevs-Site")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	response, err := api.http.Do(req)
	if err != nil {
		return nil, errors.New("não foi possível consultar o GitHub")
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusNoContent {
		return response.Header, nil
	}
	if response.StatusCode != http.StatusOK {
		retryHeader := response.Header.Get("Retry-After")
		exhausted := response.Header.Get("X-RateLimit-Remaining") == "0"
		return nil, &githubStatusError{
			code: response.StatusCode,
			throttled: response.StatusCode == http.StatusTooManyRequests ||
				response.StatusCode == http.StatusForbidden && (exhausted || retryHeader != ""),
			retryAfter: githubRetryTime(response.Header, time.Now()),
		}
	}
	const maxResponse = 2 << 20
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponse+1))
	if err != nil || len(data) > maxResponse || json.Unmarshal(data, target) != nil {
		return nil, errors.New("resposta do GitHub inválida")
	}
	return response.Header, nil
}

func githubRetryTime(header http.Header, now time.Time) time.Time {
	retry := header.Get("Retry-After")
	if seconds, err := strconv.Atoi(retry); err == nil && seconds > 0 {
		return now.Add(time.Duration(min(seconds, 86400)) * time.Second)
	}
	if date, err := http.ParseTime(retry); err == nil {
		return date
	}
	if header.Get("X-RateLimit-Remaining") == "0" {
		if reset, err := strconv.ParseInt(header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
			return time.Unix(reset, 0)
		}
	}
	return time.Time{}
}

func (api githubClient) snapshot(ctx context.Context, name string) (githubSnapshot, error) {
	if !validRepository(name) {
		return githubSnapshot{}, errRepositoryHidden
	}
	path := "/repos/" + name
	var repo struct {
		FullName    string `json:"full_name"`
		Description string `json:"description"`
		Visibility  string `json:"visibility"`
		Private     *bool  `json:"private"`
		HasIssues   bool   `json:"has_issues"`
		Stars       int    `json:"stargazers_count"`
	}
	if _, err := api.fetch(ctx, path, &repo); err != nil {
		var status *githubStatusError
		if errors.As(err, &status) && (status.code == http.StatusNotFound ||
			status.code == http.StatusUnavailableForLegalReasons || status.code >= 300 && status.code < 400) {
			return githubSnapshot{}, errRepositoryHidden
		}
		return githubSnapshot{}, err
	}
	if repo.Private == nil || *repo.Private || (repo.Visibility != "" && repo.Visibility != "public") ||
		!strings.EqualFold(name, repo.FullName) || !validRepository(repo.FullName) {
		return githubSnapshot{}, errRepositoryHidden
	}

	out := githubSnapshot{Name: repo.FullName, Description: concise(repo.Description), Stars: max(repo.Stars, 0)}
	var languages map[string]int64
	if _, err := api.fetch(ctx, path+"/languages", &languages); err != nil {
		return githubSnapshot{}, err
	}
	out.Languages = sortLanguages(languages)
	contributors, err := api.contributors(ctx, path)
	if err != nil {
		return githubSnapshot{}, err
	}
	out.Contributors = contributors
	if repo.HasIssues {
		out.Issues, err = api.issues(ctx, path)
		if err != nil {
			return githubSnapshot{}, err
		}
	}
	out.Activity, err = api.activity(ctx, path)
	if err != nil {
		return githubSnapshot{}, err
	}
	return out, nil
}

func sortLanguages(languages map[string]int64) []string {
	names := make([]string, 0, len(languages))
	for name := range languages {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		if languages[a] > languages[b] {
			return -1
		}
		if languages[a] < languages[b] {
			return 1
		}
		return strings.Compare(a, b)
	})
	return names[:min(len(names), 8)]
}

func (api githubClient) contributors(ctx context.Context, path string) (*int, error) {
	var profiles []struct{}
	headers, err := api.fetch(ctx, path+"/contributors?anon=false&per_page=1", &profiles)
	if err != nil {
		return nil, err
	}
	count := len(profiles)
	linkHeader := headers.Get("Link")
	if linkHeader == "" {
		return &count, nil
	}
	for link := range strings.SplitSeq(linkHeader, ",") {
		pointers, rel, found := strings.Cut(link, ";")
		if !found || strings.TrimSpace(rel) != `rel="last"` {
			continue
		}
		target, err := url.Parse(strings.Trim(strings.TrimSpace(pointers), "<>"))
		if err == nil && target.Host == "api.github.com" && target.Scheme == "https" {
			if last, err := strconv.Atoi(target.Query().Get("page")); err == nil && last > 0 {
				return &last, nil
			}
		}
	}
	return nil, nil
}

func (api githubClient) issues(ctx context.Context, path string) ([]githubIssue, error) {
	seen := make(map[int]bool)
	var issues []githubIssue
	for _, label := range []string{"good first issue", "help wanted"} {
		query := url.Values{"labels": {label}, "state": {"open"}, "per_page": {"10"}, "sort": {"updated"}, "direction": {"desc"}}
		var candidates []struct {
			Number int       `json:"number"`
			Title  string    `json:"title"`
			State  string    `json:"state"`
			Pull   *struct{} `json:"pull_request"`
		}
		if _, err := api.fetch(ctx, path+"/issues?"+query.Encode(), &candidates); err != nil {
			return nil, err
		}
		for _, candidate := range candidates {
			if candidate.Number > 0 && candidate.Title != "" && candidate.State == "open" &&
				candidate.Pull == nil && !seen[candidate.Number] {
				issues = append(issues, githubIssue{candidate.Number, concise(candidate.Title), label})
				seen[candidate.Number] = true
			}
		}
	}
	return issues[:min(len(issues), 10)], nil
}

var commitID = regexp.MustCompile(`^(?:[a-f0-9]{40}|[a-f0-9]{64})$`)

func (api githubClient) activity(ctx context.Context, path string) ([]githubActivity, error) {
	var commits []struct {
		SHA    string `json:"sha"`
		Commit struct {
			Message   string                   `json:"message"`
			Committer struct{ Date time.Time } `json:"committer"`
		} `json:"commit"`
	}
	var activity []githubActivity
	if _, err := api.fetch(ctx, path+"/commits?per_page=5", &commits); err != nil {
		var status *githubStatusError
		if !errors.As(err, &status) || status.code != http.StatusConflict {
			return nil, err
		}
	}
	for _, item := range commits {
		firstLine, _, _ := strings.Cut(item.Commit.Message, "\n")
		if commitID.MatchString(item.SHA) && !item.Commit.Committer.Date.IsZero() && strings.TrimSpace(firstLine) != "" {
			activity = append(activity, githubActivity{
				Title: concise(firstLine), Type: "Commit", Path: "/commit/" + item.SHA, Date: item.Commit.Committer.Date,
			})
		}
	}
	var pulls []struct {
		Number  int       `json:"number"`
		Title   string    `json:"title"`
		Updated time.Time `json:"updated_at"`
	}
	if _, err := api.fetch(ctx, path+"/pulls?state=all&sort=updated&direction=desc&per_page=5", &pulls); err != nil {
		return nil, err
	}
	for _, item := range pulls {
		if item.Number > 0 && !item.Updated.IsZero() && strings.TrimSpace(item.Title) != "" {
			activity = append(activity, githubActivity{
				Title: concise(item.Title), Type: "Pull request", Path: "/pull/" + strconv.Itoa(item.Number), Date: item.Updated,
			})
		}
	}
	slices.SortStableFunc(activity, func(a, b githubActivity) int { return b.Date.Compare(a.Date) })
	return activity[:min(len(activity), 6)], nil
}

func concise(text string) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) > 280 {
		return string(runes[:279]) + "…"
	}
	return string(runes)
}
