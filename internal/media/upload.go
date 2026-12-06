package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"net/mail"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"cricidev/site/internal/auth"
	"cricidev/site/internal/content"
	"cricidev/site/internal/requests"
	"cricidev/site/internal/web"
)

const submissionOverhead = 256 << 10

var errErasedAsset = errors.New("Um dos arquivos não pode ser aceito.")

type uploadInput struct {
	Kind, Name, Contact, Title, Details, Date, Event, Credit, License, Alt, Summary, URL string
	Publication, Download, Card                                                          bool
}

type submissionRate struct {
	expires time.Time
	count   int
}

func (s *Service) allowTransfer(kind, addr string, now time.Time) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = "unknown"
	}
	key := kind + " " + host
	s.rateMutex.Lock()
	defer s.rateMutex.Unlock()
	if len(s.rate) > 1024 {
		for ip, entry := range s.rate {
			if !entry.expires.After(now) {
				delete(s.rate, ip)
			}
		}
	}
	if len(s.rate) > 2048 {
		return false
	}
	window := s.rate[key]
	if !window.expires.After(now) {
		window = submissionRate{expires: now.Add(10 * time.Minute)}
	}
	if window.count >= 8 {
		return false
	}
	window.count++
	s.rate[key] = window
	return true
}

func sameSubmissionOrigin(r *http.Request, site *web.Site) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	origin := r.Header.Get("Origin")
	scheme := "http://"
	if r.TLS != nil {
		scheme = "https://"
	}
	return origin == "" || strings.EqualFold(origin, site.BaseURL) || strings.EqualFold(origin, scheme+r.Host)
}

func (s *Service) uploadPost(site *web.Site, gate *auth.Service, store *content.Store, inbox *requests.Store, admin bool) http.HandlerFunc {
	handle := func(w http.ResponseWriter, r *http.Request) {
		if admin && !canModerate(auth.Current(r)) {
			site.Error(w, r, http.StatusForbidden, "Você não tem acesso ao envio administrativo de mídia.")
			return
		}
		limits, err := s.uploadLimits(r.Context())
		if err != nil {
			site.Error(w, r, http.StatusServiceUnavailable, "O envio de registros está indisponível. Tente mais tarde.")
			return
		}
		if r.MultipartForm == nil {
			r.Body = http.MaxBytesReader(w, r.Body, (int64(limits.TotalMB)<<20)+submissionOverhead)
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				var maxBytes *http.MaxBytesError
				if errors.As(err, &maxBytes) {
					s.renderUpload(w, r, site, store, admin, limits, uploadInput{}, http.StatusRequestEntityTooLarge, "O envio ultrapassou o limite total.")
					return
				}
				s.renderUpload(w, r, site, store, admin, limits, uploadInput{}, http.StatusBadRequest, "Não foi possível ler o formulário de mídia.")
				return
			}
			defer r.MultipartForm.RemoveAll()
		}
		input := readUpload(r.MultipartForm)
		if len(r.MultipartForm.Value["website"]) != 0 && r.MultipartForm.Value["website"][0] != "" {
			site.Error(w, r, http.StatusBadRequest, "Não foi possível receber este envio.")
			return
		}
		files, err := s.prepareUpload(r.Context(), store, input, r.MultipartForm.File, limits, admin)
		if err != nil {
			s.renderUpload(w, r, site, store, admin, limits, input, http.StatusUnprocessableEntity, err.Error())
			return
		}
		origin := requests.Web
		if admin {
			origin = requests.WhatsApp
		}
		ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
		defer cancel()
		id, err := s.recordUpload(ctx, inbox, input, files, origin)
		if err != nil {
			if errors.Is(err, errErasedAsset) {
				s.renderUpload(w, r, site, store, admin, limits, input, http.StatusUnprocessableEntity, errErasedAsset.Error())
				return
			}
			log.Print("falha ao persistir envio de mídia")
			s.renderUpload(w, r, site, store, admin, limits, input, http.StatusServiceUnavailable, "Não foi possível guardar o envio. Selecione os arquivos e tente novamente.")
			return
		}
		if admin {
			http.Redirect(w, r, "/admin/solicitacoes/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/galeria/enviar?enviado=1", http.StatusSeeOther)
	}
	if admin {
		handle = gate.Require(handle)
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if !admin && !sameSubmissionOrigin(r, site) {
			site.Error(w, r, http.StatusForbidden, "Não foi possível receber este envio.")
			return
		}
		if !admin && !s.allowTransfer("upload", r.RemoteAddr, time.Now()) {
			w.Header().Set("Retry-After", "600")
			site.Error(w, r, http.StatusTooManyRequests, "Muitas tentativas. Aguarde alguns minutos para enviar novamente.")
			return
		}
		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
		default:
			w.Header().Set("Retry-After", "15")
			site.Error(w, r, http.StatusServiceUnavailable, "Estamos processando outros envios. Tente novamente em instantes.")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, (int64(maxTotalMB)<<20)+submissionOverhead)
		handle(w, r)
	}
}

func readUpload(form *multipart.Form) uploadInput {
	value := func(name string) string {
		if values := form.Value[name]; len(values) == 1 {
			return strings.TrimSpace(values[0])
		}
		return ""
	}
	return uploadInput{
		Kind: value("kind"), Name: value("name"), Contact: value("contact"), Title: value("title"), Details: value("details"),
		Date: value("date"), Event: value("event"), Credit: value("credit"), License: value("license"), Alt: value("alt"),
		Summary: value("summary"), URL: value("url"), Publication: flag(value("publication")), Download: flag(value("download")), Card: flag(value("card")),
	}
}

func validUploadText(s string, limit int, required bool) bool {
	if required && s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > limit {
		return false
	}
	for _, character := range s {
		if unicode.IsControl(character) && character != '\n' && character != '\r' && character != '\t' {
			return false
		}
	}
	return true
}

func validContact(value string) bool {
	if addr, err := mail.ParseAddress(value); err == nil && addr.Name == "" && addr.Address == value {
		return true
	}
	digits := 0
	value = strings.TrimPrefix(value, "+")
	for _, c := range value {
		switch {
		case c >= '0' && c <= '9':
			digits++
		case strings.ContainsRune(" ()-", c):
		default:
			return false
		}
	}
	return digits >= 10 && digits <= 15
}

type preparedFile struct {
	asset           asset
	main, thumbnail []byte
}

func (s *Service) prepareUpload(ctx context.Context, store *content.Store, input uploadInput, files map[string][]*multipart.FileHeader, limits UploadLimits, admin bool) ([]preparedFile, error) {
	if !validUploadText(input.Name, 120, true) || !validUploadText(input.Contact, 180, true) || !validContact(input.Contact) {
		return nil, errors.New("Informe seu nome e um e-mail ou número de WhatsApp válido.")
	}
	if !validUploadText(input.Title, 140, true) || !validUploadText(input.Details, 6000, true) ||
		!validUploadText(input.Summary, 1200, false) || !validUploadText(input.Credit, 160, false) || !validUploadText(input.Alt, 200, false) ||
		!validUploadText(input.License, 180, false) {
		return nil, errors.New("Preencha o título e o contexto, respeitando os limites dos campos.")
	}
	if !validDate(input.Date) || !input.Publication {
		return nil, errors.New("Informe a data do registro e confirme a autorização para envio e análise.")
	}
	if input.Event != "" {
		if !slugFormat.MatchString(input.Event) || len(input.Event) > 100 {
			return nil, errors.New("Selecione um evento publicado.")
		}
		if _, err := store.Public(ctx, "event", input.Event); err != nil {
			return nil, errors.New("Selecione um evento publicado.")
		}
	}
	attachments := files["files"]
	if len(files) > 1 || len(files) == 1 && len(attachments) == 0 {
		return nil, errors.New("Envie anexos somente no campo de arquivos.")
	}
	limitMB := limits.PhotoMB
	switch input.Kind {
	case "video":
		if len(attachments) != 0 || !validVideo(input.URL) || input.Download || input.Card {
			return nil, errors.New("Para vídeo use somente uma URL pública de provedor aceito, sem enviar arquivo nem selecionar download ou card.")
		}
		return nil, nil
	case "photo":
		if len(attachments) == 0 || len(attachments) > limits.Photos || input.URL != "" {
			return nil, fmt.Errorf("Envie de 1 a %d fotos, sem preencher o link de vídeo.", limits.Photos)
		}
	case "pdf":
		if !admin || len(attachments) != 1 || input.URL != "" || input.Card || input.Download || input.Credit == "" || input.License == "" {
			return nil, errors.New("Para material, use apenas um PDF, informe a autoria e a autorização editorial e deixe as opções de vídeo e foto vazias.")
		}
		limitMB = limits.PDFMB
	default:
		return nil, errors.New("Selecione um tipo de registro.")
	}
	var total int64
	for _, attachment := range attachments {
		total += attachment.Size
		if attachment.Size <= 0 || attachment.Size > int64(limitMB)<<20 {
			return nil, fmt.Errorf("Cada arquivo deve ter de 1 byte a %d MiB.", limitMB)
		}
	}
	if total > int64(limits.TotalMB)<<20 {
		return nil, fmt.Errorf("Os arquivos juntos ultrapassam %d MiB.", limits.TotalMB)
	}
	var uploaded []preparedFile
	for _, attachment := range attachments {
		item, err := s.prepareFile(input, attachment, int64(limitMB)<<20)
		if err != nil {
			return nil, err
		}
		uploaded = append(uploaded, item)
	}
	return uploaded, nil
}

func (s *Service) prepareFile(input uploadInput, attachment *multipart.FileHeader, limit int64) (preparedFile, error) {
	var item preparedFile
	f, err := attachment.Open()
	if err != nil {
		return item, errors.New("Não foi possível ler um dos arquivos.")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) != attachment.Size || int64(len(data)) > limit {
		return item, errors.New("Um dos arquivos não pôde ser lido ou ultrapassa o limite.")
	}
	id, err := randomID()
	if err != nil {
		return item, errors.New("Não foi possível preparar o envio. Tente novamente.")
	}
	a := asset{id: id, backend: s.active, kind: input.Kind, publication: input.Publication, download: input.Download, card: input.Card}
	item.main = data
	extension := strings.ToLower(filepath.Ext(attachment.Filename))
	if input.Kind == "pdf" {
		if extension != ".pdf" || !validPDF(data) {
			return item, errors.New("O PDF é inválido ou está incompleto.")
		}
	} else {
		full, thumb, dim, thumbDim, err := preparePhoto(data, extension)
		if err != nil {
			return item, err
		}
		item.main, item.thumbnail = full, thumb
		a.width, a.height = dim.Dx(), dim.Dy()
		a.thumbnailWidth, a.thumbnailHeight = thumbDim.Dx(), thumbDim.Dy()
		a.thumbnailBytes = int64(len(thumb))
		a.thumbnailSHA256 = fmt.Sprintf("%x", sha256.Sum256(thumb))
	}
	a.bytes = int64(len(item.main))
	a.sha256 = fmt.Sprintf("%x", sha256.Sum256(item.main))
	item.asset = a
	return item, nil
}

func (s *Service) recordUpload(ctx context.Context, inbox *requests.Store, in uploadInput, files []preparedFile, origin string) (int64, error) {
	unlock := s.LockSnapshot()
	defer unlock()
	ids, err := s.stageUpload(ctx, files)
	if err != nil {
		return 0, err
	}
	resolved := false
	defer func() {
		if resolved || len(ids) == 0 {
			return
		}
		timeout, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, id := range ids {
			_, _ = s.db.ExecContext(timeout, "UPDATE media_assets SET revoked_at=unixepoch() WHERE id=? AND request_id IS NULL AND revoked_at IS NULL", id)
		}
		if _, err := s.cleanupAssets(timeout); err != nil {
			log.Print("limpeza de envio interrompido pendente")
		}
	}()
	for _, file := range files {
		a := file.asset
		store := s.stores[a.backend]
		if err := store.put(ctx, a.id, bytes.NewReader(file.main), a.bytes); err != nil {
			return 0, err
		}
		if a.thumbnailBytes > 0 {
			if err := store.put(ctx, a.id+"-mini", bytes.NewReader(file.thumbnail), a.thumbnailBytes); err != nil {
				return 0, err
			}
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	id, err := inbox.SubmitTx(ctx, tx, requests.Submission{
		Type: requests.Media, Origin: origin, Name: in.Name, Contact: in.Contact, Title: in.Title, Description: in.Details, Attachments: ids,
	})
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO media_submissions(request_id,kind,record_date,event_slug,credit,license,alt_text,summary,external_url,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,unixepoch())`, id, in.Kind, in.Date, in.Event, in.Credit, in.License, in.Alt, in.Summary, in.URL)
	if err != nil {
		return 0, err
	}
	for _, key := range ids {
		res, err := tx.ExecContext(ctx, "UPDATE media_assets SET request_id=? WHERE id=? AND revoked_at IS NULL", id, key)
		if err != nil {
			return 0, err
		}
		if n, err := res.RowsAffected(); err != nil {
			return 0, err
		} else if n != 1 {
			return 0, errErasedAsset
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	resolved = true
	return id, nil
}

func (s *Service) stageUpload(ctx context.Context, files []preparedFile) ([]string, error) {
	if len(files) == 0 {
		return nil, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.bindBackend(ctx, tx, s.active); err != nil {
		return nil, err
	}
	var ids []string
	for _, file := range files {
		a := file.asset
		res, err := tx.ExecContext(ctx, `INSERT INTO media_assets(id,backend,kind,byte_size,sha256,width,height,thumbnail_bytes,thumbnail_sha256,
			thumbnail_width,thumbnail_height,publication,download,card,created_at)
			SELECT ?,?,?,?,?,?,?,?,?,?,?,?,?,?,unixepoch()
			WHERE NOT EXISTS (SELECT 1 FROM media_erasure_fingerprints WHERE sha256=?)`,
			a.id, a.backend, a.kind, a.bytes, a.sha256, a.width, a.height, a.thumbnailBytes, a.thumbnailSHA256, a.thumbnailWidth, a.thumbnailHeight, a.publication, a.download, a.card, a.sha256)
		if err != nil {
			return nil, err
		}
		if n, err := res.RowsAffected(); err != nil {
			return nil, err
		} else if n != 1 {
			return nil, errErasedAsset
		}
		ids = append(ids, a.id)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return ids, nil
}

func canModerate(user auth.User) bool {
	return user.Role == auth.Admin || user.Role == auth.Organizer
}
