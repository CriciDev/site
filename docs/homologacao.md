# Homologação local

Atualizado em 05/12/2026. Execute na raiz do checkout de implementação com Docker Engine local em execução, Compose 2.24.4 ou mais novo, OpenSSL 1.1.1 ou mais novo e espaço para as imagens e os arquivos do ensaio.

## Inicializar e verificar

```sh
CRICIDEV_LAB_DIR="$(./scripts/homolog init)"
export CRICIDEV_LAB_DIR
./scripts/homolog compose build app verificar
./scripts/homolog compose up -d --wait app smtp objetos
curl -fsS http://127.0.0.1:18390/health
./scripts/homolog compose run --rm --no-deps verificar
```

O script cria um projeto Compose, credenciais descartáveis, uma CA temporária e diretórios novos a cada inicialização. O SQLite e a mídia local ficam no volume `lab_data` do projeto. O RustFS persiste em `lab_objects`. As cópias local e externa usam diretórios separados no laboratório. Em produção, o destino externo precisa estar em outro domínio de falha. A instalação de teste começa vazia, com OAuth, envio em segundo plano, atualização do GitHub e backup agendado desativados. A autoridade externa continua acompanhando mudanças do banco. O executor de testes cria seus próprios bancos e popula dados sintéticos para exercitar os fluxos.

O Compose monta `/tmp` em tmpfs de 112 MiB para os arquivos transitórios dos dois envios simultâneos, com folga sobre o teto de 51 MiB por requisição. O diretório acompanha o ciclo de vida do contêiner. Preserve essa montagem e a janela de 60 segundos do Compose, que cobre o desligamento HTTP e a sincronização final da autoridade, ao adaptar o serviço para o Coolify. O volume `/data` continua reservado para SQLite e mídia local.

O Compose padrão pode ler as variáveis de configuração de um arquivo indicado em `SITE_ENV_FILE`, com `.env` como padrão opcional. Guarde valores de produção em arquivo com permissão `0600` fora do Git ou no gerenciador de segredos do ambiente. O laboratório usa seu próprio arquivo descartável.

Abra o [portal local](http://127.0.0.1:18390) e o [capturador de SMTP](http://127.0.0.1:18391). Se precisar mudar as portas, exporte `CRICIDEV_LAB_WEB_PORT` e `CRICIDEV_LAB_MAIL_PORT` antes de subir os serviços. Os listeners HTTP publicados usam apenas loopback. O RustFS e a porta SMTP permanecem sem publicação no host. O certificado de teste expira em 14 dias. Gere um novo ambiente para outro ensaio. [TLS do RustFS](https://docs.rustfs.com/en/integration/tls-configured) · [Autenticação SMTP no Mailpit](https://mailpit.axllent.org/docs/configuration/smtp-authentication/)

O verificador executa SMTP com autenticação e STARTTLS, fila, retry, captura e checagem do conteúdo recebido. No RustFS, executa quarentena, aprovação, publicação, download, revogação, verificação de acesso anônimo, migração, falha de migração, retorno ao backend local e restauração. A publicação ocorre apenas no ambiente sintético do teste. Para o painel preenchido no navegador, use o pacote local de homologação com dados e transporte OAuth simulados disponibilizado junto com as evidências visuais.

Com acesso ao painel do Docker, o teste manual de SMTP usa `smtp.cricidev.test`, porta `1025`, STARTTLS, remetente `avisos@example.test` e usuário `operador`. A senha descartável está em `CRICIDEV_LAB_SMTP_PASSWORD` no arquivo `lab.env` da sessão. Use o destinatário de teste `operador@example.test` e confira a captura no Mailpit.

Para exercitar um envio pelo portal em execução contra o RustFS, rode o verificador para criar o bucket e inicie um laboratório vazio com `CRICIDEV_LAB_MEDIA_BACKEND=s3`. Para mudar o backend preservando mídia registrada, pare o serviço e migre pelo binário com os dois backends configurados.

```sh
./scripts/homolog compose stop app
./scripts/homolog compose run --rm --no-deps app media-migrate s3
CRICIDEV_LAB_MEDIA_BACKEND=s3 ./scripts/homolog compose up -d --wait app
```

Para testar o retorno, repita com `media-migrate local` e inicie novamente com `CRICIDEV_LAB_MEDIA_BACKEND=local`. A compilação e os testes gerais continuam usando os comandos do [README](../README.md).

Para executar um backup manual no laboratório, pare a instância, use `./scripts/homolog compose run --rm --no-deps app backup` e inicie o portal novamente. O ensaio de restauração deve usar outro diretório de destino e segue o [procedimento de recuperação](backup.md).

## Usar OAuth real de desenvolvimento

Crie ou use uma OAuth App exclusiva de desenvolvimento. Configure a URL do site `http://127.0.0.1:18390` e a callback `http://127.0.0.1:18390/admin/oauth/callback`. Caso altere a porta do portal, atualize ambas as URLs. Gere o client secret nas configurações da app e guarde-o fora do repositório. Use no bootstrap apenas IDs numéricos GitHub autorizados para este ensaio. [Como criar uma OAuth App](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/creating-an-oauth-app)

Dentro de `$CRICIDEV_LAB_DIR`, crie localmente `oauth.env` com permissões `0600` e preencha `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET` e `GITHUB_BOOTSTRAP_IDS`. Crie no mesmo diretório o arquivo `oauth.yml` abaixo, que injeta esses valores exclusivamente no portal do laboratório.

```yaml
services:
  app:
    env_file:
      - ${CRICIDEV_LAB_DIR}/oauth.env
```

```sh
./scripts/homolog compose -f "$CRICIDEV_LAB_DIR/oauth.yml" up -d --wait app
```

Entre por `/admin/login` com a conta administradora. Para testar um novo pedido, use uma segunda conta GitHub de homologação. Confira o pedido pendente no dashboard, escolha o papel e confirme o acesso em um novo login. Verifique também a revogação no painel. Ao finalizar, pare o ambiente e remova o arquivo de segredos da estação conforme a política local. A OAuth App de produção precisa de cadastro, credenciais e callback HTTPS próprios. [Configuração para implantação](operations.md)

## Reiniciar e limpar

```sh
./scripts/homolog compose restart app
./scripts/homolog compose ps
```

Para interromper o laboratório preservando dados, use `./scripts/homolog compose down`. Use `./scripts/homolog compose down -v` apenas para descartar os volumes do projeto sintético. O diretório da sessão sob `tmp/` contém credenciais e cópias deste laboratório e pode ser removido separadamente após guardar a evidência necessária. Execute a inicialização novamente para partir de um estado vazio. Preserve os artefatos visuais e bancos sintéticos fora do Git.

## Evidências de 05/12/2026

O ensaio Docker Linux arm64 validou o upgrade com SQLite sintético construído a partir do schema da `main`, upload multipart acima de 1 MiB, parada graciosa e recriação com o mesmo volume. Depois da remoção do volume sintético, a restauração isolada recusou o arquivo sem autoridade externa e recuperou o SQLite e as mídias quando os registros externos estavam disponíveis. As trilhas locais da sessão ficam em `tmp/cricidev-homolog-*/ensaio-cli.log`, `tmp/cricidev-homolog-*/ensaio-final.log` e `tmp/cricidev-homolog-*/verificar-final.log`. SMTP, RustFS e armazenamento local foram exercitados nesse laboratório. OAuth com contas autorizadas, SMTP de produção, Cloudflare R2 e Coolify continuam sujeitos à validação de infraestrutura.
