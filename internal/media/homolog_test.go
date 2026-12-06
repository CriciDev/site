package media

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"cricidev/site/internal/testlab"
)

func TestHomologacaoS3(t *testing.T) {
	real := testlab.S3(t)
	cfg := Config{
		Backend: "s3", S3Endpoint: real.Endpoint, S3Region: real.Region, S3Bucket: real.Bucket,
		S3Prefix: real.Prefix, S3AccessKey: real.ID, S3SecretKey: real.Secret,
	}
	t.Run("envio_aprovacao_publicacao_download_revogacao", func(t *testing.T) {
		checkUploadApprovalAndRevocation(t, mediaTestFixtureWithConfig(t, cfg))
	})
	t.Run("quarentena_limites_e_suspensao", func(t *testing.T) {
		checkQuarantineHonorsHoldAndUploadLimits(t, mediaTestFixtureWithConfig(t, cfg))
	})
	t.Run("migracao_e_retorno", func(t *testing.T) {
		checkBackendMigration(t, mediaTestFixture(t), cfg)
	})
	t.Run("falha_no_derivado_limpa_o_original_gravado", func(t *testing.T) {
		checkUploadStorageFailure(t, mediaTestFixtureWithConfig(t, cfg))
	})
	t.Run("objeto_privado_e_transferencia_interrompida", func(t *testing.T) {
		cfg.LocalDir = t.TempDir()
		svc, err := New(t.Context(), nil, cfg)
		if err != nil {
			t.Fatal(err)
		}
		const body = "Objeto privado sintético"
		object := Object{Backend: "s3", Key: strings.Repeat("b", 32), SHA256: hashString(body), Bytes: int64(len(body))}
		err = svc.PutObject(t.Context(), object, strings.NewReader(body[:len(body)-1]))
		if err == nil {
			t.Fatal("transferência truncada foi aceita")
		}
		if _, err := svc.OpenObject(t.Context(), object); !missingObject(err) {
			t.Fatalf("comprovar ausência de objeto parcial: %v", err)
		}
		if err := svc.PutObject(t.Context(), object, strings.NewReader(body)); err != nil {
			t.Fatal(err)
		}
		if err := svc.PutObject(t.Context(), object, strings.NewReader(body)); err == nil {
			t.Fatal("objeto remoto foi sobrescrito")
		}
		publicURL := real.Endpoint + "/" + real.Bucket + "/" + real.Prefix + "/" + object.Key
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, publicURL, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusForbidden {
			t.Fatalf("GET anônimo do objeto privado retornou HTTP %d", response.StatusCode)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := svc.DeleteObject(ctx, object); !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelamento da operação: %v", err)
		}
		if err := svc.verifyObject(t.Context(), object); err != nil {
			t.Fatal(err)
		}
		if err := svc.DeleteObject(t.Context(), object); err != nil {
			t.Fatal(err)
		}
	})
}
