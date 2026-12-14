package media

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"cricidev/site/db"
	"cricidev/site/internal/auth"
	"cricidev/site/internal/content"
	"cricidev/site/internal/requests"
	"cricidev/site/internal/web"
	_ "modernc.org/sqlite"
)

type mediaFixture struct {
	db      *sql.DB
	service *Service
	store   *content.Store
	mux     *http.ServeMux
	cookie  *http.Cookie
	csrf    string
}

const testOrigin = "http://127.0.0.1:18182"

func mediaTestFixture(t *testing.T) mediaFixture {
	return mediaTestFixtureWithConfig(t, Config{})
}

func mediaTestFixtureWithConfig(t *testing.T, cfg Config) mediaFixture {
	t.Helper()
	ctx := t.Context()
	conn, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "site.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetMaxOpenConns(1)
	if err := db.ApplyLegacy(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if err := db.Apply(ctx, conn); err != nil {
		t.Fatal(err)
	}
	cfg.LocalDir = t.TempDir()
	service, err := New(ctx, conn, cfg)
	if err != nil {
		t.Fatal(err)
	}
	site := &web.Site{BaseURL: testOrigin}
	gate, err := auth.New(ctx, conn, site, auth.Config{ClientID: "fixture", ClientSecret: "fixture-secret", BootstrapIDs: []int64{701}})
	if err != nil {
		t.Fatal(err)
	}
	kinds := append(service.Kinds(), content.Kind{Key: "event", Label: "Evento de teste"})
	store := content.New(conn, kinds)
	mux := http.NewServeMux()
	service.Register(mux, store, site, gate, requests.New(conn))
	content.Register(mux, store, gate, site)
	token := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{32}, 32))
	csrf := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{133}, 32))
	hash := sha256.Sum256([]byte(token))
	if _, err := conn.ExecContext(ctx, "INSERT INTO sessions_admin(token_hash,github_id,csrf,expires_at,idle_until) VALUES(?,701,?,unixepoch()+600,unixepoch()+600)", hash[:], csrf); err != nil {
		t.Fatal(err)
	}
	return mediaFixture{conn, service, store, mux, &http.Cookie{Name: "cricidev_admin_session", Value: token}, csrf}
}

func (f mediaFixture) send(t *testing.T, r *http.Request, status int) *httptest.ResponseRecorder {
	t.Helper()
	response := httptest.NewRecorder()
	f.mux.ServeHTTP(response, r)
	if response.Code != status {
		t.Fatalf("%s %s status %d, desejado %d: %q", r.Method, r.URL.Path, response.Code, status, response.Body.String()[:min(230, response.Body.Len())])
	}
	return response
}

func (f mediaFixture) form(t *testing.T, path string, values url.Values, status int) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, testOrigin+path, strings.NewReader(values.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", testOrigin)
	r.AddCookie(f.cookie)
	return f.send(t, r, status)
}

func (f mediaFixture) exec(t *testing.T, statement string, args ...any) {
	t.Helper()
	if _, err := f.db.ExecContext(t.Context(), statement, args...); err != nil {
		t.Fatal(err)
	}
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	var bin bytes.Buffer
	if err := png.Encode(&bin, image.NewNRGBA(image.Rect(0, 0, 48, 36))); err != nil {
		t.Fatal(err)
	}
	bin.WriteString("nome-privado Coordenadas GPS confidenciais")
	return bin.Bytes()
}

func testUpload(t *testing.T, data []byte, event, origin string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for field, value := range map[string]string{
		"name": "Nome privado sintético", "contact": "contato-privado@example.test", "title": "Foto de teste",
		"details": "Contexto não publicável", "kind": "photo", "date": "2026-12-05", "event": event,
		"publication": "true", "download": "true", "card": "true",
	} {
		if err := form.WriteField(field, value); err != nil {
			t.Fatal(err)
		}
	}
	piece, err := form.CreateFormFile("files", "arquivo-privado.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := piece.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, testOrigin+"/galeria/enviar", &body)
	r.Header.Set("Content-Type", form.FormDataContentType())
	r.Header.Set("Origin", origin)
	return r
}

func TestPublicUploadApprovalAndRevocation(t *testing.T) {
	checkUploadApprovalAndRevocation(t, mediaTestFixture(t))
}

func checkUploadApprovalAndRevocation(t *testing.T, f mediaFixture) {
	t.Helper()
	ctx := t.Context()
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	event, err := f.store.CreateDraftTx(ctx, tx, "event", "Encontro de teste", 701)
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	f.form(t, adminDocURL(event.Kind, event.ID), url.Values{
		"csrf": {f.csrf}, "action": {"publish"}, "revision": {strconv.FormatInt(event.Revision, 10)}, "title": {event.Title},
	}, http.StatusSeeOther)

	f.send(t, testUpload(t, testPNG(t), event.Slug, "https://estranho.example"), http.StatusForbidden)
	f.send(t, testUpload(t, []byte("<svg xmlns='http://www.w3.org/2000/svg'/>"), event.Slug, testOrigin), http.StatusUnprocessableEntity)
	response := f.send(t, testUpload(t, testPNG(t), event.Slug, testOrigin), http.StatusSeeOther)
	if response.Header().Get("Location") != "/galeria/enviar?enviado=1" {
		t.Fatalf("retorno do envio: %v", response.Header())
	}

	var requestID int64
	var assetID string
	row := f.db.QueryRowContext(ctx, "SELECT request_id,id FROM media_assets")
	if err := row.Scan(&requestID, &assetID); err != nil {
		t.Fatal(err)
	}
	hiddenDrafts, err := f.store.ListPublic(ctx, "media")
	if err != nil || len(hiddenDrafts) != 0 {
		t.Fatalf("envio privado exposto: %v %v", hiddenDrafts, err)
	}
	quarantine := testOrigin + "/admin/midia/quarentena/" + assetID
	f.send(t, httptest.NewRequest(http.MethodGet, quarantine, nil), http.StatusSeeOther)
	approved := httptest.NewRequest(http.MethodGet, quarantine, nil)
	approved.AddCookie(f.cookie)
	preview := f.send(t, approved, http.StatusOK)
	if preview.Header().Get("Content-Type") != "image/jpeg" || bytes.Contains(preview.Body.Bytes(), []byte("GPS")) {
		t.Fatal("prévia não foi normalizada ou manteve dados do arquivo original")
	}

	reviewPath := "/admin/midia/solicitacoes/" + strconv.FormatInt(requestID, 10)
	values := url.Values{
		"csrf": {f.csrf}, "publication": {"true"}, "download": {"true"}, "card": {"true"},
		"file": {assetID}, "title": {"Registro público"}, "credit": {"Autoria pública"},
		"alt-" + assetID: {"Foto de teste autorizada para a galeria."},
	}
	f.form(t, reviewPath, values, http.StatusUnprocessableEntity)
	f.exec(t, "UPDATE admin_requests SET status='approved' WHERE id=?", requestID)
	delete(values, "csrf")
	f.form(t, reviewPath, values, http.StatusForbidden)
	values.Set("csrf", f.csrf)
	draft := f.form(t, reviewPath, values, http.StatusSeeOther)
	draftPath := draft.Header().Get("Location")
	var revision string
	var slug string
	if err := f.db.QueryRowContext(ctx, `SELECT d.current_revision_id,d.slug FROM content_documents d
		JOIN media_promotion_links l ON d.id=l.document_id WHERE request_id=?`, requestID).Scan(&revision, &slug); err != nil {
		t.Fatal(err)
	}
	photoPath := testOrigin + mediaURL(slug)
	f.send(t, httptest.NewRequest(http.MethodGet, photoPath+"/foto", nil), http.StatusNotFound)
	pubFields := url.Values{
		"csrf": {f.csrf}, "action": {"publish"}, "revision": {revision}, "title": {"Registro público"},
		"field_kind": {"photo"}, "field_event": {event.Slug}, "field_date": {"2026-12-05"}, "field_credit": {"Autoria pública"},
		"field_alt": {"Foto de teste autorizada para a galeria."}, "field_asset": {assetID}, "field_publication": {"true"},
		"field_download": {"true"}, "field_card": {"true"},
	}
	f.form(t, draftPath, pubFields, http.StatusSeeOther)
	page := f.send(t, httptest.NewRequest(http.MethodGet, photoPath, nil), http.StatusOK)
	for _, private := range []string{"Nome privado", "contato-privado", "Contexto não publicável", "arquivo-privado"} {
		if strings.Contains(page.Body.String(), private) {
			t.Fatalf("dado privado em página pública: %q", private)
		}
	}
	if !strings.Contains(page.Body.String(), "Ampliar foto") || !strings.Contains(page.Body.String(), "Autoria pública") {
		t.Fatal("detalhe público sem ampliação ou créditos")
	}
	download := f.send(t, httptest.NewRequest(http.MethodGet, photoPath+"/baixar", nil), http.StatusOK)
	if !strings.HasPrefix(download.Header().Get("Content-Disposition"), "attachment") || !strings.Contains(download.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("cabeçalhos do download: %v", download.Header())
	}
	bundlePath := testOrigin + "/galeria/evento/" + event.Slug + "/fotos.zip"
	bundle := f.send(t, httptest.NewRequest(http.MethodGet, bundlePath, nil), http.StatusOK)
	z, err := zip.NewReader(bytes.NewReader(bundle.Body.Bytes()), int64(bundle.Body.Len()))
	if err != nil || len(z.File) != 2 || z.File[0].Name != slug+".jpg" || z.File[1].Name != "creditos.txt" {
		t.Fatalf("ZIP tem conteúdo inesperado: %v %v", z, err)
	}
	public, err := f.store.Public(ctx, "media", slug)
	if err != nil {
		t.Fatal(err)
	}
	if allowed, err := f.service.CardAllowed(ctx, public); err != nil || !allowed {
		t.Fatalf("card autorizado = %v (%v)", allowed, err)
	}

	pubFields.Set("revision", strconv.FormatInt(public.Revision, 10))
	pubFields.Set("field_download", "false")
	pubFields.Set("field_card", "false")
	f.form(t, draftPath, pubFields, http.StatusSeeOther)
	f.send(t, httptest.NewRequest(http.MethodGet, photoPath+"/baixar", nil), http.StatusNotFound)
	f.send(t, httptest.NewRequest(http.MethodGet, bundlePath, nil), http.StatusNotFound)
	f.send(t, httptest.NewRequest(http.MethodGet, photoPath+"/foto", nil), http.StatusOK)
	revised, err := f.store.Public(ctx, "media", slug)
	if err != nil {
		t.Fatal(err)
	}
	if allowed, err := f.service.CardAllowed(ctx, revised); err != nil || allowed {
		t.Fatalf("card com permissão revogada = %v (%v)", allowed, err)
	}

	f.form(t, "/admin/midia/quarentena/"+assetID+"/revogar", url.Values{"csrf": {f.csrf}, "confirm": {"revogar"}}, http.StatusSeeOther)
	f.send(t, httptest.NewRequest(http.MethodGet, photoPath+"/foto", nil), http.StatusNotFound)
	f.send(t, httptest.NewRequest(http.MethodGet, photoPath+"/miniatura", nil), http.StatusNotFound)
	f.send(t, httptest.NewRequest(http.MethodGet, photoPath, nil), http.StatusNotFound)
	if _, err := lookupAsset(ctx, f.db, assetID); err != nil {
		t.Fatal("revogação deve manter a trilha mínima do objeto")
	}
	if objects, err := Inventory(ctx, f.db); err != nil || len(objects) != 0 {
		t.Fatalf("inventário incluiu arquivo revogado: %v %v", objects, err)
	}
	if object, err := f.service.OpenObject(ctx, Object{Backend: f.service.active, Key: assetID}); !missingObject(err) {
		if object != nil {
			object.Close()
		}
		t.Fatalf("objeto revogado permaneceu em %s ou houve falha de leitura: %v", f.service.active, err)
	}
}

func TestQuarantineHonorsHoldAndUploadLimits(t *testing.T) {
	checkQuarantineHonorsHoldAndUploadLimits(t, mediaTestFixture(t))
}

func checkQuarantineHonorsHoldAndUploadLimits(t *testing.T, f mediaFixture) {
	t.Helper()
	f.form(t, "/admin/uploads", url.Values{
		"csrf": {f.csrf}, "photo": {"11"}, "pdf": {"20"}, "count": {"10"}, "total": {"50"},
	}, http.StatusUnprocessableEntity)
	f.form(t, "/admin/uploads", url.Values{
		"csrf": {f.csrf}, "photo": {"1"}, "pdf": {"20"}, "count": {"2"}, "total": {"2"},
	}, http.StatusSeeOther)
	data := testPNG(t)
	exact := append(append([]byte(nil), data...), make([]byte, (1<<20)-len(data))...)
	f.send(t, testUpload(t, append(append([]byte(nil), exact...), 0), "", testOrigin), http.StatusUnprocessableEntity)
	f.send(t, testUpload(t, exact, "", testOrigin), http.StatusSeeOther)
	f.exec(t, "UPDATE admin_requests SET hold_until=unixepoch()+3600")
	if n, err := f.service.PruneQuarantine(t.Context(), time.Now().Add(time.Minute)); err != nil || n != 0 {
		t.Fatalf("limpeza com retenção suspensa: removidos %d, erro %v", n, err)
	}
	f.exec(t, "UPDATE admin_requests SET hold_until=NULL")
	if n, err := f.service.PruneQuarantine(t.Context(), time.Now().Add(time.Minute)); err != nil || n != 1 {
		t.Fatalf("limpeza de pendentes: removidos %d, erro %v", n, err)
	}
}

func mockS3(t *testing.T, dir string) Config {
	t.Helper()
	const prefix = "/galeria-privada/comunidade/"
	var mu sync.Mutex
	objects := make(map[string][]byte)
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		key, ok := strings.CutPrefix(r.URL.Path, prefix)
		if !ok || !validObjectKey(key) || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
			t.Errorf("requisição S3 sem destino ou assinatura esperados: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch r.Method {
		case http.MethodPut:
			if r.Header.Get("If-None-Match") != "*" || r.Header.Get("X-Amz-Acl") != "" {
				t.Error("Put S3 não preserva objeto privado e imutável")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if _, exists := objects[key]; exists {
				w.WriteHeader(http.StatusPreconditionFailed)
				_, _ = io.WriteString(w, "<Error><Code>PreconditionFailed</Code></Error>")
				return
			}
			payload, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
			}
			objects[key] = payload
		case http.MethodGet:
			payload, exists := objects[key]
			if !exists {
				w.WriteHeader(http.StatusNotFound)
				_, _ = io.WriteString(w, "<Error><Code>NoSuchKey</Code></Error>")
				return
			}
			_, _ = w.Write(payload)
		case http.MethodDelete:
			delete(objects, key)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(endpoint.Close)
	return Config{
		Backend: "s3", LocalDir: dir, S3Endpoint: endpoint.URL, S3Region: "auto",
		S3Bucket: "galeria-privada", S3Prefix: "comunidade", S3AccessKey: "teste", S3SecretKey: "segredo-sintetico",
	}
}

func TestS3PrivateObjectsConditionalWrite(t *testing.T) {
	service, err := New(t.Context(), nil, mockS3(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	const body = "conteúdo preservado"
	object := Object{Backend: "s3", Key: strings.Repeat("a", 32), SHA256: hashString(body), Bytes: int64(len(body))}
	if err := service.PutObject(t.Context(), object, strings.NewReader(body)); err != nil {
		t.Fatal(err)
	}
	if err := service.PutObject(t.Context(), object, strings.NewReader(body)); err == nil {
		t.Fatal("objeto do backend foi sobrescrito")
	}
	result, err := service.OpenObject(t.Context(), object)
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(result)
	_ = result.Close()
	if err != nil || string(out) != body {
		t.Fatalf("objeto S3 = %q, %v", out, err)
	}
	if err := service.DeleteObject(t.Context(), object); err != nil {
		t.Fatal(err)
	}
	if restored, err := service.OpenObject(t.Context(), object); err == nil {
		restored.Close()
		t.Fatal("objeto removido continuou disponível")
	}
}

func TestBackendMigrationVerifiesBeforeCutoverAndKeepsRevocation(t *testing.T) {
	f := mediaTestFixture(t)
	checkBackendMigration(t, f, mockS3(t, f.service.localDir))
}

func checkBackendMigration(t *testing.T, f mediaFixture, cfg Config) {
	t.Helper()
	ctx := t.Context()
	f.send(t, testUpload(t, testPNG(t), "", testOrigin), http.StatusSeeOther)
	objects, err := Inventory(ctx, f.db)
	if err != nil || len(objects) != 2 {
		t.Fatalf("inventário inicial = %v (%v)", objects, err)
	}
	cfg.LocalDir = f.service.localDir
	service, err := New(ctx, f.db, cfg)
	if err != nil {
		t.Fatal(err)
	}
	wrong := Object{Backend: "s3", Key: objects[0].Key, SHA256: hashString("dados errados"), Bytes: 13}
	if err := service.PutObject(ctx, wrong, strings.NewReader("dados errados")); err != nil {
		t.Fatal(err)
	}
	if n, err := service.CopyToBackend(ctx, "s3"); n != 0 || err == nil {
		t.Fatalf("destino divergente aceito: arquivos = %d, erro %v", n, err)
	}
	if err := service.DeleteObject(ctx, wrong); err != nil {
		t.Fatal(err)
	}
	if n, err := service.CopyToBackend(ctx, "s3"); n != 1 || err != nil {
		t.Fatalf("migração local → S3: arquivos = %d, erro %v", n, err)
	}
	for _, original := range objects {
		if err := service.verifyObject(ctx, original); err != nil {
			t.Fatal("origem indisponível para rollback", err)
		}
		destination := original
		destination.Backend = "s3"
		if err := service.verifyObject(ctx, destination); err != nil {
			t.Fatal("objeto migrado não confere", err)
		}
	}
	if n, err := service.CopyToBackend(ctx, "local"); n != 1 || err != nil {
		t.Fatalf("rollback S3 → local: arquivos = %d, erro %v", n, err)
	}
	if n, err := service.PruneQuarantine(ctx, time.Now().Add(time.Minute)); n != 1 || err != nil {
		t.Fatalf("descarte de mídia migrada: arquivos = %d, erro %v", n, err)
	}
	for _, object := range objects {
		for _, backend := range []string{"local", "s3"} {
			object.Backend = backend
			if err := service.verifyObject(ctx, object); !missingObject(err) {
				t.Fatalf("arquivo continua no backend %s após descarte: %v", backend, err)
			}
		}
	}
}

func TestPDFRejectsCorruptAndPhotoFile(t *testing.T) {
	document := "%PDF-1.4\n1 0 obj\n<</Type /Catalog>>\nendobj\n"
	pdf := fmt.Sprintf("%sxref\n0 2\n0000000000 65535 f \n0000000009 00000 n \ntrailer\n<</Size 2 /Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", document, len(document))
	if !validPDF([]byte(pdf)) {
		t.Fatal("PDF estrutural foi rejeitado")
	}
	for _, invalid := range [][]byte{testPNG(t), []byte(pdf[:len(pdf)-8]), []byte(strings.Replace(pdf, "startxref", "missing-xref", 1))} {
		if validPDF(invalid) {
			t.Fatal("PDF inválido aceito")
		}
	}
}

func TestPhotoRotationAndMetadataRemoval(t *testing.T) {
	var original bytes.Buffer
	if err := jpeg.Encode(&original, image.NewRGBA(image.Rect(0, 0, 12, 7)), nil); err != nil {
		t.Fatal(err)
	}
	tiff := []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 1, 3, 0, 1, 0, 0, 0, 6, 0, 0, 0}
	metadata := append(append([]byte("Exif\x00\x00"), tiff...), []byte("origem-privada")...)
	segment := binary.BigEndian.AppendUint16([]byte{0xff, 0xe1}, uint16(len(metadata)+2))
	input := append(append(append(append([]byte(nil), original.Bytes()[:2]...), segment...), metadata...), original.Bytes()[2:]...)
	photo, thumb, dimensions, _, err := preparePhoto(input, ".jpg")
	if err != nil || dimensions.Dx() != 7 || dimensions.Dy() != 12 {
		t.Fatalf("orientação EXIF não foi aplicada: %v (%v)", dimensions, err)
	}
	if bytes.Contains(photo, []byte("Exif")) || bytes.Contains(thumb, []byte("origem-privada")) {
		t.Fatal("metadados do original sobreviveram ao processamento")
	}
	if _, _, _, _, err := preparePhoto(input, ".png"); err == nil {
		t.Fatal("extensão incompatível foi aceita")
	}
}

type failThumbnail struct {
	objectStorage
	written *string
}

func (s failThumbnail) put(ctx context.Context, key string, body io.ReadSeeker, size int64) error {
	if strings.HasSuffix(key, "-mini") {
		return errors.New("falha sintética no backend")
	}
	if err := s.objectStorage.put(ctx, key, body, size); err != nil {
		return err
	}
	*s.written = key
	return nil
}

func TestUploadStorageFailureLeavesNoPublicOrPendingRecord(t *testing.T) {
	checkUploadStorageFailure(t, mediaTestFixture(t))
}

func checkUploadStorageFailure(t *testing.T, f mediaFixture) {
	t.Helper()
	backend := f.service.active
	original := f.service.stores[backend]
	var written string
	f.service.stores[backend] = failThumbnail{objectStorage: original, written: &written}
	f.send(t, testUpload(t, testPNG(t), "", testOrigin), http.StatusServiceUnavailable)
	if written == "" {
		t.Fatal("a falha precisa ocorrer após a gravação do original")
	}
	if object, err := original.open(t.Context(), written); !missingObject(err) {
		if object != nil {
			object.Close()
		}
		t.Fatalf("arquivo parcial permaneceu em %s ou houve erro de leitura: %v", backend, err)
	}
	var active, requests int
	if err := f.db.QueryRowContext(t.Context(), "SELECT (SELECT count(*) FROM media_assets WHERE deleted_at IS NULL), (SELECT count(*) FROM admin_requests)").Scan(&active, &requests); err != nil || active != 0 || requests != 0 {
		t.Fatalf("falha deixou dados ativos: %d arquivos, %d solicitações, %v", active, requests, err)
	}
	f.service.stores[backend] = original
	f.send(t, testUpload(t, testPNG(t), "", testOrigin), http.StatusSeeOther)
}
