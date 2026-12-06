package auth

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

const (
	oauthCookie     = "cricidev_admin_oauth"
	sessionCookie   = "cricidev_admin_session"
	githubAuthorize = "https://github.com/login/oauth/authorize"
	githubToken     = "https://github.com/login/oauth/access_token"
	githubUser      = "https://api.github.com/user"
)

type oauthAttempt struct {
	state, verifier, next string
	expires               time.Time
}

var callbackProblems = map[string]struct {
	status  int
	message string
}{
	"expirado":   {http.StatusBadRequest, "Esta tentativa de acesso é inválida ou expirou."},
	"cancelado":  {http.StatusBadRequest, "O GitHub não concluiu a autorização. Tente novamente."},
	"github":     {http.StatusBadGateway, "Não foi possível confirmar sua identidade com o GitHub."},
	"sem-acesso": {http.StatusForbidden, "Esta conta do GitHub não tem acesso ao painel."},
	"sessao":     {http.StatusInternalServerError, "Não foi possível iniciar a sessão."},
}

func (s *Service) login(w http.ResponseWriter, r *http.Request) {
	status := http.StatusOK
	var message string
	query := r.URL.Query()
	if !s.enabled() {
		status = http.StatusServiceUnavailable
	} else if issue, found := callbackProblems[query.Get("erro")]; found {
		status, message = issue.status, issue.message
	}
	pending := status == http.StatusOK && query.Get("pedido") == "pendente"
	s.render(w, r, status, "Acesso administrativo", loginPage(s.enabled(), pending, safeReturn(query.Get("next")), message))
}

func (s *Service) beginOAuth(w http.ResponseWriter, r *http.Request) {
	privateHeaders(w)
	if !s.enabled() {
		s.problem(w, r, http.StatusServiceUnavailable, "O acesso pelo GitHub ainda não está configurado.")
		return
	}
	if !s.localRequest(r) {
		s.problem(w, r, http.StatusForbidden, "Abra a página de acesso para entrar com o GitHub.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		s.problem(w, r, http.StatusBadRequest, "Não foi possível iniciar o acesso.")
		return
	}
	peer, _, _ := net.SplitHostPort(r.RemoteAddr)
	now := time.Now()
	attempt := oauthAttempt{state: randomToken(), verifier: randomToken(), next: safeReturn(r.PostForm.Get("next")), expires: now.Add(attemptLifetime)}
	cookie := randomToken()
	if !s.saveAttempt(now, peer, s.token(r, oauthCookie), cookie, attempt) {
		w.Header().Set("Retry-After", "60")
		s.problem(w, r, http.StatusTooManyRequests, "Aguarde um minuto antes de tentar novamente.")
		return
	}
	s.cookie(w, oauthCookie, cookie, attemptLifetime)
	query := url.Values{
		"client_id":             {s.cfg.ClientID},
		"redirect_uri":          {s.redirect},
		"state":                 {attempt.state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(digest(attempt.verifier))},
		"code_challenge_method": {"S256"},
		"allow_signup":          {"false"},
	}
	http.Redirect(w, r, githubAuthorize+"?"+query.Encode(), http.StatusSeeOther)
}

func (s *Service) saveAttempt(now time.Time, peer, oldCookie, cookie string, attempt oauthAttempt) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	window := now.Unix() / 60
	if s.rateWindow != window {
		s.rateWindow, s.starts = window, 0
		s.peerStarts = make(map[string]int)
		for key, previous := range s.attempts {
			if !now.Before(previous.expires) {
				delete(s.attempts, key)
			}
		}
	}
	if s.starts >= 120 || s.peerStarts[peer] >= 40 {
		return false
	}
	s.starts++
	s.peerStarts[peer]++
	delete(s.attempts, oldCookie)
	s.attempts[cookie] = attempt
	return true
}

func (s *Service) consumeAttempt(cookie, state string, now time.Time) (oauthAttempt, bool) {
	if cookie == "" || !tokenShape(state) {
		return oauthAttempt{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	attempt, ok := s.attempts[cookie]
	if !ok || !now.Before(attempt.expires) || subtle.ConstantTimeCompare([]byte(attempt.state), []byte(state)) != 1 {
		return oauthAttempt{}, false
	}
	delete(s.attempts, cookie)
	return attempt, true
}

func (s *Service) completeOAuth(w http.ResponseWriter, r *http.Request) {
	privateHeaders(w)
	w.Header().Set("Referrer-Policy", "no-referrer")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !s.enabled() {
		http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(query["state"]) != 1 {
		callbackError(w, r, "expirado")
		return
	}
	attempt, ok := s.consumeAttempt(s.token(r, oauthCookie), query.Get("state"), time.Now())
	if !ok {
		callbackError(w, r, "expirado")
		return
	}
	s.cookie(w, oauthCookie, "", -time.Second)
	code := query.Get("code")
	if query.Has("error") || len(query["code"]) != 1 || code == "" || len(code) > 4096 {
		callbackError(w, r, "cancelado")
		return
	}
	identity, err := s.githubIdentity(r.Context(), code, attempt.verifier)
	if err != nil {
		callbackError(w, r, "github")
		return
	}
	token, err := s.createSession(r.Context(), identity, s.token(r, sessionCookie))
	if errors.Is(err, errAccessPending) {
		s.cookie(w, sessionCookie, "", -time.Second)
		http.Redirect(w, r, "/admin/login?pedido=pendente", http.StatusSeeOther)
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		callbackError(w, r, "sem-acesso")
		return
	}
	if err != nil {
		callbackError(w, r, "sessao")
		return
	}
	s.cookie(w, sessionCookie, token, sessionLifetime)
	http.Redirect(w, r, attempt.next, http.StatusSeeOther)
}

func callbackError(w http.ResponseWriter, r *http.Request, issue string) {
	http.Redirect(w, r, "/admin/login?erro="+url.QueryEscape(issue), http.StatusSeeOther)
}

func (s *Service) githubIdentity(ctx context.Context, code, verifier string) (User, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	form := url.Values{
		"client_id": {s.cfg.ClientID}, "client_secret": {s.cfg.ClientSecret},
		"code": {code}, "code_verifier": {verifier}, "redirect_uri": {s.redirect},
	}
	tokenRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, githubToken, strings.NewReader(form.Encode()))
	if err != nil {
		return User{}, err
	}
	tokenRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokenRequest.Header.Set("Accept", "application/json")
	var token struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
	}
	if err := s.githubJSON(tokenRequest, &token); err != nil {
		return User{}, err
	}
	if !strings.EqualFold(token.TokenType, "bearer") || len(token.AccessToken) == 0 || len(token.AccessToken) > 4096 || strings.IndexFunc(token.AccessToken, unicode.IsSpace) >= 0 {
		return User{}, errors.New("invalid GitHub token response")
	}
	userRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, githubUser, nil)
	if err != nil {
		return User{}, err
	}
	userRequest.Header.Set("Authorization", "Bearer "+token.AccessToken)
	userRequest.Header.Set("Accept", "application/vnd.github+json")
	userRequest.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	var member struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
	}
	if err := s.githubJSON(userRequest, &member); err != nil {
		return User{}, err
	}
	if member.ID <= 0 {
		return User{}, errors.New("invalid GitHub user ID")
	}
	if len(member.Login) > 128 || strings.IndexFunc(member.Login, unicode.IsControl) >= 0 {
		member.Login = ""
	}
	return User{ID: member.ID, Login: member.Login}, nil
}

func (s *Service) githubJSON(r *http.Request, destination any) error {
	response, err := s.client.Do(r)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New("GitHub request failed")
	}
	const limit = 64 << 10
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return err
	}
	if len(body) > limit {
		return errors.New("GitHub response exceeded limit")
	}
	return json.Unmarshal(body, destination)
}
