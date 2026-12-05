# Criciúma Devs Site

Site oficial da comunidade Criciúma Devs.

Última atualização: 05/12/2026.

**O WhatsApp é a base da comunidade.** O site é seu complemento público: apresenta a comunidade, facilita a entrada no grupo, divulga eventos, preserva fotos e materiais e dá visibilidade aos projetos coletivos. Não é uma rede social independente.

A etapa 1 aprovou a manutenção da marca, tema escuro (revisado em 05/12: dark padrão e tema claro opcional), pt-BR, público amplo de tecnologia no Sul de SC, home dinâmica, páginas independentes, acesso público sem cadastro de membros e prioridade mobile-first.

A etapa 2 aprovou eventos próprios e parceiros, lista e calendário mensal, categorias editáveis, duplicação de edições, histórico completo, galeria e materiais vinculados, sugestões de eventos e captação de palestras capazes de originar novos encontros. Inscrições e pagamentos são externos; não há confirmação de presença no site.

A etapa 3 aprovou galeria cronológica única, fotografias e vídeos externos, envio público moderado, downloads autorizados, PDFs e links de palestras, retrospectivas anuais interativas e cards para compartilhamento. Não há álbuns independentes: o agrupamento de fotos de cada evento permite navegar, creditar e baixar em lote.

A etapa 4 aprovou catálogo somente de projetos oficiais, propostas públicas moderadas, informações públicas do GitHub com issues e atividade, reconhecimento de colaboradores, diretórios gratuitos e curados de empresas/instituições/comunidades parceiras e biblioteca de conhecimento. Sem cadastro de membros; colaboração pelo WhatsApp e GitHub.

A etapa 5 aprovou administração completa, autenticação exclusiva pelo GitHub para responsáveis autorizados, três papéis fixos, central unificada, aprovações, notificações no painel/e-mail, configurações funcionais, apoiadores, código de conduta com denúncias privadas, retenção configurável, versionamento e indicadores. Perfis de participantes, cadastro público, login Google e integração de identidade com vagas ficam fora do escopo atual.

A etapa 6 aprovou preservação da stack e MIT, armazenamento local/S3/R2 configurável, Docker/Coolify, analytics próprio, SMTP protegido no painel, atualização GitHub diária, backups diários externos com restauração testada, SEO/GEO e limites configuráveis. Manter somente a infraestrutura de verificações existente, acrescentando testes dos novos comportamentos; implementação modular orquestrada e homologação comunitária antes da publicação.

**Estado atual:** landing page e analytics próprios. As novas páginas e fluxos descritos na documentação são requisitos de evolução, ainda não implementados.

## Branch de implementação

Trabalhar exclusivamente em `feat/community-platform`, que contém a documentação aprovada e a revisão visual de 05/12/2026. A branch `docs/community-platform-2026-12-04` permanece intacta para o [PR de documentação #20](https://github.com/CriciDev/site/pull/20); `main` não deve ser alterada. A referência visual foi aprovada em conversa, sem incluir imagens ou páginas conceituais no GitHub. Implementar as páginas reais conforme [direção visual](docs/visual-direction.md). Dark é padrão; light/white mode opcional com preferência persistida.

## Documentação de produto

- [Visão, escopo e experiência](docs/product.md)
- [Decisões aprovadas e pendentes](docs/decisions.md) (6/6 etapas aprovadas)
- [Arquitetura e requisitos técnicos](docs/architecture.md)
- [Roadmap e critérios de aceite](docs/roadmap.md)
- [Operação, implantação e recuperação](docs/operations.md)
- [Guia de implementação e prompt para Codex](docs/implementation.md)
- [Direção visual aprovada e temas](docs/visual-direction.md)
- [Governança, conteúdo e privacidade](docs/governance.md)
- [Diagnóstico do código atual](docs/audit-2026-12-04.md)
- [Manual de marca](marca.md)
- [Como contribuir](CONTRIBUTING.md) e [instruções para agentes](AGENTS.md)

A plataforma de vagas é um projeto separado: [backend](https://github.com/CriciDev/vagas-backend) e [frontend](https://github.com/CriciDev/vagas-frontend). A futura página `/vagas` mostrará “Em construção” e os dois links para contribuição. Nenhuma gestão de vagas neste site.

O projeto oficial de origem é [CriciDev/site](https://github.com/CriciDev/site); este repositório é um fork. A licença MIT existente permanece inalterada.

O projeto usa:

- Go
- `templ`
- HTMX
- SQLite
- Docker

## O que tem aqui

- landing page da comunidade
- coleta simples de analytics em SQLite
- assets estáticos em `assets/`

## Estrutura

```text
cmd/site         entrypoint da aplicação
internal/app     bootstrap da aplicação
internal/server  rotas HTTP
internal/analytics  persistência e eventos
pages/home       template da home
assets/          CSS, JS e imagens
db/              schema do SQLite
```

## Requisitos

- Go 1.26+
- Docker, se for rodar com `docker compose`

## Rodando localmente

### Com Make

Para não decorar os comandos:

```bash
make help
```

Os atalhos principais são:

- `make up`: sobe a versão empacotada com Docker
- `make down`: derruba o ambiente do Compose
- `make logs`: acompanha os logs do Compose
- `make run`: roda no host sem hot reload
- `make dev`: hot reload no host
- `make dev-docker`: hot reload no Docker
- `make test`: testes Go
- `make check`: fmt, vet, testes Go e build
- `node --test assets/js/analytics.test.js`: testes JS existentes (Node.js com suporte a node:test; fora de `make check`)
- `make build`: build local em `tmp/site`

### Com Go

```bash
go run ./cmd/site
```

Por padrão a aplicação sobe em `:8080` e grava o banco em `data/cricidev.db`.

Se quiser mudar o caminho do banco:

```bash
DB_PATH=/outro/caminho/cricidev.db go run ./cmd/site
```

### Com hot reload no modo dev

O projeto agora tem um runner de desenvolvimento com:

- `air` para rebuild/restart do binário Go
- `templ` para regenerar templates e fazer live reload no navegador

Rode:

```bash
make dev
```

No Windows nativo, o `make dev` chama automaticamente o script PowerShell correspondente.

Abra no navegador:

```text
http://localhost:7331
```

Esse endereço é o proxy do `templ`, que recarrega a página quando você altera:

- arquivos `.go`
- arquivos `.templ`
- assets em `assets/` como `.css`, `.js` e imagens

O servidor Go continua rodando internamente em `http://localhost:8080`.

Importante:

- abra `http://localhost:7331` durante o desenvolvimento
- `http://localhost:8080` serve a aplicação Go diretamente, sem live reload no navegador

Se preferir, o mesmo fluxo também pode rodar dentro do Docker.

### Com hot reload via Docker

Essa opção sobe um container de desenvolvimento com:

- `air` dentro do container
- `templ` dentro do container
- bind mount do código local
- SQLite salvo em `data/cricidev.db` no próprio repositório

Rode:

```bash
make dev-docker
```

Abra no navegador:

```text
http://localhost:7331
```

Notas:

- não rode `app` e `app-dev` ao mesmo tempo, porque ambos usam as portas `8080` e `7331`
- no modo Docker dev, o banco fica em `data/cricidev.db` no host via bind mount

### Com Docker Compose

O `docker compose` usa um volume externo chamado `sqlite_data`, mas o `Makefile` cria esse volume automaticamente antes de subir o ambiente.

Rode:

```bash
make up
```

Nessa forma, o banco fica em `/data/cricidev.db` dentro do container e é persistido pelo volume.

## Variáveis de ambiente

- `ADDR`: endereço HTTP da aplicação. Padrão `:8080`
- `DB_PATH`: caminho do arquivo SQLite. Padrão `data/cricidev.db` fora do Docker e `/data/cricidev.db` no `docker compose`

## Analytics

O site envia eventos do navegador para `POST /api/events`.

Eventos registrados:

- `pageview`
- `session_start`
- `session_end`
- `click`

O backend também aceita `heartbeat`; o script atual não o envia.

Os eventos são salvos nas tabelas `events` e `sessions`.

## HTMX

HTMX e Alpine.js são carregados via CDN na home. Ainda não existe um layout compartilhado entre páginas. Na evolução, preservar a renderização no servidor e revisar dependências externas.

## Templates

O HTML da home é gerado com `templ`.

Depois de alterar arquivos `.templ`, rode:

```bash
templ generate
```

No fluxo de desenvolvimento com `./scripts/dev`, isso acontece automaticamente.

## Build

O `Dockerfile` compila o binário a partir de `./cmd/site`.

## Qualidade e operação

Valide localmente com `make check`, `node --test assets/js/analytics.test.js`, `templ generate` (quando alterar templates) e `docker compose build` quando aplicável. O workflow existente em `.github/workflows/ci.yml` dispara em pull requests e push na main; discutir com os mantenedores custo e política de execução antes de alterar ou acionar automações. A etapa 6 aprovou manter somente as verificações existentes: não adicionar hooks, linters, novos workflows ou provedores CI/CD. Novas funcionalidades devem ter testes Go/JS executáveis pelos comandos atuais. A implantação futura será Docker/Coolify, conforme [guia de operação](docs/operations.md); não está implantada por esta revisão documental.
