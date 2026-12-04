# Arquitetura e operação propostas

Elaborado em 04/12/2026. Não constitui arquitetura já implementada; ver [diagnóstico](audit-2026-12-04.md) e [produto](product.md).

## Decisão de base

Preservar o monólito Go 1.26, net/http, templ, HTMX, SQLite modernc, CSS e Docker. O volume esperado inicialmente não justifica SPA, microserviços, ORM ou PostgreSQL. Não substituir a base nem a licença comunitária. Reconsiderar SQLite apenas com evidência de concorrência, volume, operação ou necessidade de múltiplas réplicas. Registrar ADR se mudar a decisão.

O WhatsApp é externo e central para conversa; o site não acessa grupos, mensagens, contatos ou usuários. Vagas é projeto separado: somente links públicos na página /vagas, sem API, banco, autenticação ou fluxo compartilhado. GitHub é origem dos repositórios, não identidade obrigatória da comunidade.

## Organização sugerida

Manter cmd/site, internal/app (bootstrap), internal/server (HTTP), internal/analytics e pages/home. Evoluir incrementalmente: pages/layout e componentes compartilhados, pages/events, gallery, projects, jobs, about e admin; internal/content (serviços e regras), internal/auth (somente administração), internal/media (armazenamento e validação), internal/storage ou repositórios SQLite, db/migrations. Nomes finais adaptados ao código, sem pastas vazias nem abstração sem uso.

Handlers validam entrada e respondem HTML SSR/fragmentos HTMX; serviços concentram regras e autorização; repositórios usam database/sql parametrizado. Rotas HTTP por método, 404/405 consistentes, redirects seguros, formulários comuns como fallback. HTMX para filtros, formulários e feedback sem perda de URL/histórico. JS pequeno e sem dependência obrigatória para navegar no conteúdo público.

## Dados propostos

| Entidade | Dados principais |
| --- | --- |
| events_community | id, slug único, título, descrição, categoria_id, formato, início/fim UTC, timezone, local/link, origem própria/parceira, organizador, gratuito/pago, preço informativo opcional, inscrição externa, estado, capa, publicação, retrospectiva |
| event_categories | id, nome, slug, ativo; preservar referências históricas |
| event_program_items | event_id, horário, título, descrição, ordem e palestrantes autorizados |
| event_speakers | identificação editorial autorizada, bio, links e referência de autorização |
| event_suggestions | tema, descrição, nome e contato privado, estado, data e notas privadas |
| talk_proposals | tema, descrição, nome e contato privado, campos opcionais, estado, data e notas privadas; independe de evento |
| event_talk_proposals | vínculo privado entre proposta e evento (inclusive novo rascunho); nunca expor submissões/contatos |
| media | id, event_id opcional, tipo foto/URL de vídeo, data do registro, título, chave/URL validada, alt, legenda, crédito, estado, autorização de publicação, autorização de download e de uso em card, referência privada de origem |
| media_submissions | origem formulário/WhatsApp, contato privado, contexto, referências de mídias em quarentena, créditos, declarações de direitos, estado, notas de moderação e datas |
| event_media_credits | event_id, crédito geral editorial autorizado; sem entidade de álbum |
| retrospective_milestones | ano, data, tipo, título, texto público e referências a registros/projetos/eventos publicados; não duplicar métricas sem fonte |
| projects | id, slug, título, resumo, objetivo, tecnologias, status, necessidades de colaboração, adoção oficial validada, publicado |
| project_proposals | id, tema, objetivo, descrição, links opcionais, nome/contato privado, origem formulário/WhatsApp, estado, notas, vínculo privado com projeto adotado |
| project_repositories | project_id, owner/repo validado e público, URL oficial, configuração editorial de issues/atividade |
| repository_public_cache | repo_id, metadados públicos selecionados, issues abertas e atividade recente filtradas, fetched_at, estado/erro sem segredos |
| ecosystem_entries | id, slug, tipo empresa/instituição/curso/iniciativa/comunidade parceira, nome, cidade, categoria, resumo, links oficiais, logo autorizado, revisão, status |
| contributors | id, nome público autorizado, tipo/descrição de contribuição, avatar e links opcionais, autorização privada, estado |
| contribution_links | contributor_id, projeto/evento opcional, tipo e descrição de contribuição editorial |
| partners | nome, categoria, site, logo autorizado, ordem, publicado |
| resources | id, título, tipo PDF/link/artigo editorial/tutorial, tema, resumo, chave/URL ou conteúdo autorizado, autor/crédito, autorização, event_id/program_item_id opcionais, estado de publicação |
| admins / sessions_admin | identidade administrativa, papel, sessão revogável e expiração |
| content_settings | links e conteúdo público editável com validação |
| audit_log | agente administrativo, ação, tipo/id do recurso, instante, motivo quando pertinente |
| removal_requests | referência de conteúdo, contato privado mínimo, estado e resolução (se formulário aprovado) |

Tabelas existentes sessions/events são de analytics: preservar e diferenciar do domínio de eventos. Migrações numeradas, idempotência, foreign keys em conexões, transações, constraints, índices por slug/status/data, UTC e exibição local. Planejar upgrade sem destruir dados de analytics; backups testados; WAL e estratégia segura de snapshot, não copiar arquivo aberto isoladamente. Nada de tabelas de vagas, membros de WhatsApp, contas públicas, presença, inscrições ou pagamentos próprios. Formulários públicos de proposta são registros privados de contato, não contas de membro. Implementar filtros/agenda mensal com limites de data, .ics correto, duplicação de evento transacional como rascunho e categorias que preservem integridade histórica. Nomes e esquema acima são sugestões de implementação.

## Administração, segurança e privacidade

Antes de publicar admin, definir bootstrap seguro (sem senha padrão), identidade/autenticação, recuperação, sessões com cookies HttpOnly/Secure/SameSite, expiração e logout, CSRF, controle de acesso servidor a servidor e permissões mínimas. Preferir conta administrativa restrita com solução simples revisada; OAuth GitHub opcional somente para admins se aprovado. Rate limit para login, analytics e formulários; validar corpo, MIME e tamanho; não aceitar caminhos/HTML/URLs arbitrários; proteção XSS, redirects, upload e travessia de diretório. Logs sem segredos nem contato pessoal; auditoria de alterações e exclusões. Segredos em ambiente/bootstrap; configurações editoriais no admin. HTTPS no proxy, security headers, CSP compatível com templ/HTMX e bibliotecas revisadas. Manter dados privados fora de páginas e caches públicos.

Mídias: não criar tabelas nem CRUD de álbuns; consultar registros publicados por data e contexto de evento (event_id opcional), com índices adequados e paginação estável. Crédito geral por evento e crédito individual. Fotos e PDFs servidos pelo site em armazenamento persistente local ou S3 compatível, com decisão de provedor na etapa 6. Não gravar no filesystem efêmero nem no Git. Vídeos são exclusivamente links externos autorizados; sem upload/transcodificação/download de vídeos. Evitar autoplay e embeds rastreadores por padrão; validar provedores/URLs sem buscar arbitrariamente endereços internos (SSRF).

Formulário público de fotos/links: limites por arquivo, submissão e frequência, validação de conteúdo real, quarentena privada, autorização por função, antispam, rejeição segura e confirmação. Limites propostos (a validar na etapa 6): 10 MB por imagem, JPEG/PNG/WebP, reprocessamento, remoção de EXIF/localização, versões responsivas, rejeição de SVG/executáveis. PDFs com MIME/assinatura válidos, limite de tamanho, validação e tratamento seguro (evitar execução de conteúdo ativo), sem acesso público antes da aprovação. Usar chaves opacas geradas no servidor; separar mídia privada e publicada.

Downloads: servir somente imagens publicadas e autorizadas; lote ZIP de evento composto a partir da seleção autorizada no instante da geração/acesso, limites de volume/tempo, nomes sanitizados e créditos; não incluir vídeos. URLs expiradas ou revogadas e pacotes/cache invalidados quando houver mudança de autorização, despublicação ou remoção; nenhuma promessa de impedir cópia de arquivo público. Compartilhamento com URL pública, OG e geração de card estático com conteúdo e imagens autorizados, fallback sem foto; não persistir contatos ou imagens privadas nos derivados. Retrospectiva anual por consultas a eventos/mídias/materiais/marcos publicados no período; métricas calculadas com fontes explícitas, sem contagem inferida de membros/presença. Preservar histórico público legítimo e separar retenção de dados privados/quarentena/backups. Formatos, limites operacionais e política de armazenamento ainda sujeitos às etapas 5 e 6.

Analytics: revisar minimização (não enviar query strings, referrer completo, texto livre ou dados pessoais; reduzir user-agent), consentimento/base adequada, retenção e purge antes de expandir. Identificador aleatório não deve ser tratado como anonimato garantido. Separar métricas de CTA de ingresso confirmado no grupo: site não conhece membros nem mensagens. Contar clique como clique, não adesão. Limitar ingestão e duplicatas, testar retorno de aba e navegação multipágina.

## Integração pública GitHub e curadoria (etapa 4)

Apenas repositórios públicos vinculados a projetos oficialmente adotados. Validar owner/repo e host permitido; usar API oficial do GitHub em leitura, com timeouts, limites, paginação e cache no servidor. Consumir metadados (descrição, linguagens, stars, contribuidores públicos), issues abertas selecionadas por labels/curadoria e eventos/atividade públicos relevantes, distinguindo PRs de issues. Nenhuma escrita, webhook obrigatório, scraping, acesso a repositórios privados, execução de código ou cópia integral de discussões. Se usar credencial para limites de API, deve ficar apenas no servidor, com menor privilégio e sem acesso desnecessário a recursos privados. Intervalo de atualização e política de credencial a definir na etapa 6. Registrar timestamp/fonte; servir último snapshot válido com indicação de desatualização quando API falhar, retornar estados vazios honestos quando não houver dados. Tratar conteúdo externo como não confiável, escapar HTML, validar links e respeitar rate limits; não buscar hosts arbitrários.

Propostas de projeto e dados de contato ficam restritos à moderação; somente projetos aprovados e marcados como oficiais aparecem em catálogo, buscas, sitemap e home. Não copiar proposta privada para registro público sem revisão editorial. O cadastro editorial de colaboradores é diferente de usuário, identidade de autenticação ou membro de grupo; autoria pública e créditos exigem autorização apropriada. Diretório do ecossistema diferencia tipo, cidade, categoria e vínculo confirmado com a comunidade; empresas gratuitas sem cobrança/promoção de vagas. Biblioteca usa classificação editorial, recursos de evento já existentes, PDFs tratados conforme etapa 3 e links oficiais; não criar plataforma de publicação por visitantes. Campos/esquema são propostas técnicas; papéis, política de retenção e aprovação final na etapa 5.

## SEO, desempenho e acessibilidade

SSR, title/description/canonical/OG por página; sitemap.xml e robots.txt; dados estruturados Organization e Event somente para conteúdo real e publicado; evitar indexar admin/rascunhos; URLs estáveis e redirects quando necessário. Centralizar URL pública e canais, confirmar domínio antes de produção. Reduzir logos grandes, lazy-load da galeria, dimensões explícitas, imagens responsivas, fontes e scripts locais ou dependências auditadas. Medir mobile com rede limitada e dispositivos reais: metas propostas LCP ≤2,5s, INP ≤200ms, CLS ≤0,1 no p75 quando houver dados de campo; antes disso testes de laboratório como aproximação. Testar teclado, foco, contraste, reduced motion, alt, navegação sem JS; não alegar conformidade sem auditoria.

## Operação e testes

Preservar comandos do README, health check e persistência Docker. Adicionar ao plano de implantação migração/backups, rollback, TLS, volume de mídia, health, logs e graceful shutdown. Separar dev/homologação/produção; fixtures sintéticas; restaurar backup em ambiente isolado antes de upgrade relevante. Não acionar serviços externos pagos sem acordo. O workflow GitHub existente deve ser avaliado com mantenedores; preferir gates locais. Testes unitários de regras, integração HTTP/SQLite, autorização, upload, migração, filtros, datas/fuso, .ics, estados de página, link WhatsApp e links de vagas, browser mobile e desktop. Rodar make check e testes JS; adicionar format-check não mutável, geração determinística de templ e hooks quando implementados. Registrar comandos e resultados reais.
