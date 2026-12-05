# Matriz de implementação e aceite

Aberta em 05/12/2026 a partir de `f73f84c`, em `feat/community-platform`. As [68 decisões](decisions.md) continuam como referência de escopo. A numeração abaixo usa etapa e item do registro de decisões. O [roadmap](roadmap.md) mantém a sequência de aceite e a [direção visual](visual-direction.md) registra o refinamento posterior.

## Diagnóstico na branch de implementação

O código inicial servia apenas a landing page, arquivos estáticos, `/health` e o endpoint de analytics. A navegação por âncoras, o tema fixo e o conteúdo estático divergiam da experiência aprovada. A home carregava um widget externo de contribuidores e scripts sem uso comprovado. As tabelas `events` e `sessions` eram exclusivas do analytics. O SQLite usava schema idempotente sem trilha numerada. Não havia CMS, agenda, acervo, catálogo, gestão de solicitações, integração diária, backup verificável ou rotas de indexação. O workflow existente rodava para PR e push na `main`. O ponto de partida passou em `make check`, `go test ./...` e no teste JavaScript em 05/12/2026.

| Decisões | Escopo e critério de aceite | Estado inicial |
| --- | --- | --- |
| 1.1–1.10 e revisão de 05/12 | Marca, pt-BR, WhatsApp, foco no Sul de SC, home com conteúdo verificável, rotas independentes e vagas em construção. Primeiro acesso escuro, tema opcional estável no carregamento seguinte, inclusive no painel. Usar teclado e mobile, reduzir movimento, conferir ausência de contas públicas. | Parcial na landing |
| 2.1–2.2, 2.5–2.8, 2.11–2.12 | Publicar eventos próprios e parceiros. Conferir lista, mês, fuso, histórico, cancelamento, detalhe, .ics e compartilhamento. Inscrição e pagamento externos. | Ausente |
| 2.3–2.4, 2.9–2.10 | Enviar sugestão e palestra sem conta, converter após decisão privada, duplicar como novo rascunho e manter categorias históricas. Nenhum contato publicado. | Ausente |
| 3.1–3.5, 3.7–3.8 | Galeria cronológica com filtros, foto persistente, vídeo por link, upload moderado, crédito, ampliação, materiais e ZIP somente com fotos autorizadas. Revogar acesso testando a URL já conhecida. | Ausente |
| 3.6, 3.9–3.10 | Retrospectiva filtrável por ano, métricas rastreáveis e cards baseados em dados públicos e direitos separados. Retirada prevalece sobre versões derivadas. | Ausente |
| 4.1–4.4, 4.9–4.10 | Catálogo de iniciativas adotadas, proposta privada, issues públicas para contribuição, atividade recente e CTA externo. Reconhecimento editorial autorizado, sem ranking ou conta de membro. | Link do site no GitHub |
| 4.5–4.8 | Diretórios gratuitos moderados e biblioteca com autoria. Filtrar itens e conferir links, fontes e estados vazios. | Ausente |
| 5.1–5.4, 5.10 | Entrar via GitHub previamente autorizado, testar recusa, revogação e três papéis. Criar, revisar, publicar, editar, restaurar e retirar com histórico. Manter versão pública anterior até nova publicação. | Ausente |
| 5.5, 5.8–5.9, 5.12 | Atribuição, prioridade, filtros, comentários, histórico, conduta, privacidade e retenção por categoria. Restringir detalhes, contagens e notificações. Falha no SMTP preserva a solicitação. | Ausente |
| 5.6–5.7, 5.11 | Configurar textos e canais, reconhecer apoios transparentes e acompanhar indicadores agregados, com cliques distintos de ingresso no WhatsApp. | Coleta bruta de analytics |
| 6.1–6.6, 6.9–6.10 | Preservar stack e licença. Demonstrar os dois backends, configuração de upload com tetos, atualização GitHub com fallback, analytics interno, Docker/Coolify e SMTP protegido por chave externa. | Stack, licença e Docker existentes |
| 6.7–6.8 | Backup online diário, cópia externa cifrada e restauração isolada, incluindo mídias e remoções. Metadata, URLs, sitemap/robots e dados estruturados factuais. | Metadata da home |
| 6.11–6.14 | Gates existentes, incrementos com revisão, testes de integração, navegador desktop/mobile nos dois temas e homologação voluntária antes de publicar. | Checks iniciais executados |

## Contratos de integração

- Layout SSR único e caminhos públicos estáveis. Páginas independentes funcionam com GET e formulários HTML. HTMX melhora fluxos sem substituir navegação normal.
- Migrações SQLite incorporadas, numeradas e transacionais após a compatibilidade com o schema legado. Uma conexão de escrita ao processo. Tipos editoriais validam campos por domínio e usam revisões públicas distintas do rascunho atual.
- Sessões GitHub e autorização servidor-side precedem os handlers administrativos. O fluxo público grava solicitações privadas. A equipe decide se uma proposta origina rascunho editorial. Objetos de mídia ficam privados e sua entrega sempre consulta autorização atual.
- Orquestração por arquivos disjuntos entre layout, identidade, CMS, agenda, acervo, catálogo, solicitações, SMTP, analytics, retrospectivas e operação. A integração, os commits, os pushes e o aceite da branch ficam com o orquestrador.

## Auditoria de implementação em 05/12/2026

| Decisões | Resultado observado na branch | Aceite a completar na homologação |
| --- | --- | --- |
| 1.1–1.10 e revisão visual | Layout SSR público e administrativo com marca original, tema persistido no servidor, home dinâmica e estados vazios. Chrome em 1440×900 e 390×844. Alternância e recarga, menu por teclado, foco, movimento reduzido, carrossel de teste por teclado/toque e navegação sem scripts nas jornadas exercitadas. `/vagas` abre com os dois links oficiais de contribuição. | Membros voluntários e dispositivos físicos. Fotos editoriais autênticas dependem de autorização. |
| 2.1–2.2, 2.5–2.8, 2.11–2.12 | Agenda SSR/HTMX, calendário mensal e fuso de Brasília, histórico, detalhe e inscrição externa. Evento sintético publicado pelo CMS e encontrado na lista. Chrome acessou o detalhe, viu a programação e baixou `.ics` com início e fim UTC. Testes verificaram cancelamento e ocultação de rascunho. | Conteúdo, programação e links de inscrição reais definidos pelos organizadores. |
| 2.3–2.4, 2.9–2.10 | Em Chrome, formulário público de palestra recebeu ideia sem conta, com confirmação visível. A equipe sintética analisou, aprovou, criou rascunho e publicou. O conteúdo só apareceu na agenda após publicação. Testes verificaram retenção de categorias históricas e duplicação como novo rascunho. | Procedimento de contato e triagem pelos organizadores reais. |
| 3.1–3.5, 3.7–3.8 | Em Chrome, envio anônimo de PNG sintético ficou privado. Após triagem, autorização e publicação, foto em JPEG, download individual e ZIP responderam 200. Após remoção editorial, registro, foto, download, ZIP e card responderam 404. Testes Go exercitaram limites, conteúdo inválido, PDFs, direitos e remoção nos backends. | Garantir autorização editorial e ensaiar os direitos de imagem e material com registros reais autorizados. |
| 3.6, 3.9–3.10 | Retrospectiva em Chrome nos dois temas, filtros SSR/HTMX e anos anteriores. Testes HTTP/SQLite verificaram recortes do ano, métricas baseadas em publicados, cards 1200×630 e fallback quando a permissão da foto expira durante a geração. | Validar fontes e acervo com responsáveis. |
| 4.1–4.4, 4.9–4.10 | Projetos oficiais do site e de vagas, proposta privada e adoção editorial. O worker fez GETs reais na API pública para `CriciDev/site`, `CriciDev/vagas-backend` e `CriciDev/vagas-frontend`. Testes cobriram limite diário, fallback, retirada de dados de repositório que deixou de ser público e filtragem de issues. | Confirmar responsáveis dos projetos e critérios editoriais de adoção. |
| 4.5–4.8 | Diretórios, biblioteca e reconhecimento passaram em testes SSR com dados sintéticos publicados, filtros e ocultação de conteúdo sem autorização. | Curadoria regional, permissões para imagens e revisão de materiais. |
| 5.1–5.4, 5.10 | Testes de GitHub OAuth com provedor simulado, PKCE, identificação numérica, sessão revogável, CSRF e três papéis. Em Chrome, Editor recebeu 403 ao abrir gestão de acessos, e Administrador operou as filas. Testes de CMS cobriram revisão anterior, comparação, restauração como rascunho e remoção reaplicável. A prévia mostra campos e revisões do CMS. | OAuth App em HTTPS com identidades autorizadas reais, confirmação de revogação e piloto de operação com os três papéis. |
| 5.5, 5.8–5.9, 5.12 | Testes SQLite e HTTP para triagem, prioridade, designação, impedimento, comentários, histórico, sigilo em contagens, retenção com suspensões e fila de notificação. Relay simulado com TLS e STARTTLS, falha/retry e recusa após revogação. | Aprovar os textos públicos e prazos. Designar responsáveis por denúncias e privacidade. Verificar SMTP e entrega em caixa de homologação autorizada. |
| 5.6–5.7, 5.11 | Configuração editorial publicada de canais, apresentação e políticas, apoiadores, painel agregado, minimização de ingestão e preservação do analytics legado. O painel mede cliques de saída para WhatsApp. O descarte automático começa após publicação da política de privacidade. | Conferir convite, contato institucional, apoios reais e prazos antes de ativar a operação. |
| 6.1–6.6, 6.9–6.10 | Stack e MIT preservadas. Imagem Docker construída e iniciada em loopback, com `/health` e estado `healthy`. Migração local ↔ S3 simulado conferiu hash, recusou divergência e permitiu rollback. Limites e SMTP protegidos pelo servidor. O endpoint S3 usa o SDK oficial Go e o processamento das fotos usa `golang.org/x/image`. | Instância Coolify com volumes e proxy HTTPS, bucket S3/R2 e credenciais próprias do ambiente. |
| 6.7–6.8 | Testes de SQLite em WAL com backup diário, cópia externa cifrada em diretório temporário, restauração isolada e reaplicação de exclusões. Round trip de objetos local e S3 simulado. `sitemap.xml`, `robots.txt`, metadata por página e dados estruturados públicos testados. Perfil de homologação envia `Disallow: /`. | Demonstrar montagem externa e restauração em domínio de falha distinto, assegurar fonte autoritativa recente de exclusões e agendar o ensaio periódico. Confirmar URL pública antes de indexação. |
| 6.11–6.14 | Revisão e testes dos módulos com os mecanismos existentes. Workflow preservado. Fluxos críticos exercitados no servidor real sobre SQLite descartável. | Homologação com mantenedores e membros voluntários, revisão de feedback e autorização de publicação. |

### Verificações automatizadas

- `templ generate` com v0.3.1020, `make check`, `go test -count=1 ./...` e `go test -race ./...` concluídos com sucesso.
- `node --test assets/js/analytics.test.js` passou nos quatro casos. A cobertura inclui sessão entre páginas, minimização, DNT/GPC e retry com ID estável.
- `docker compose build` passou com a imagem base Go 1.26.1. O binário em container scratch iniciou em volume descartável e o health check marcou `healthy`.
- `site backup` e `site restore` passaram com uma cópia cifrada de 301.664 bytes em diretórios temporários separados. O SQLite recuperado passou em `integrity_check` e manteve o evento de analytics de teste e os dois projetos oficiais.

### Navegador, acessibilidade e desempenho

- Chromium em 1366×900 e 1440×900 no desktop, com emulação móvel de 390×844 e 393×852. Conferidos os dois temas, o menu, o envio de formulário, a agenda, o painel, a galeria e a retrospectiva. A retrospectiva também foi conferida em 320×680.
- A agenda e a retrospectiva permitiram filtrar sem JavaScript. O axe registrou zero violações automáticas nos recortes avaliados da home, agenda móvel e retrospectiva móvel. Checks inconclusivos de ícones foram complementados por contraste manual. A inspeção também cobriu navegação por teclado, foco, contraste e movimento reduzido.
- Os estados vazios usam contorno uniforme de 1 px. A agenda foi conferida nos dois temas a 390 px e 1440 px. O detector Impeccable retornou zero achados em `assets/css/app.css`.
- Em uma amostra local da home em 390 px, com cache frio, 150 ms de RTT, 200 kB/s de download, 90 kB/s de upload e CPU a 4×, LCP de 692 ms e CLS de 0. As medições são de laboratório. INP, dados de campo e dispositivos físicos aguardam homologação.

O [procedimento de operação](operations.md) identifica a configuração requerida para o piloto. A plataforma permanece em preparação para revisão e homologação comunitária.
