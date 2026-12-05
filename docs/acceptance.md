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

A auditoria final registrará a verificação de cada grupo e as pendências de ambiente, mantenedores e comunidade.
