# Arquitetura e operação

Elaborado em 04/12/2026. Atualizado em 06/12/2026. A tabela de dados documenta a proposta original e refinamentos identificados. Consulte [produto](product.md), [diagnóstico inicial](audit-2026-12-04.md) e [matriz de aceite](acceptance.md) para o estado verificável da implementação.

## Decisão de base

Preservar o monólito Go 1.26, net/http, templ, HTMX, SQLite modernc, CSS e Docker. O volume esperado inicialmente não justifica SPA, microserviços, ORM ou PostgreSQL. Não substituir a base nem a licença comunitária. Reconsiderar SQLite apenas com evidência de concorrência, volume, operação ou necessidade de múltiplas réplicas. Registrar ADR se mudar a decisão.

O WhatsApp é externo e central para conversa; o site não acessa grupos, mensagens, contatos ou usuários. Vagas é projeto separado: somente links públicos na página /vagas, sem API, banco, autenticação ou fluxo compartilhado. GitHub é origem dos repositórios, não identidade obrigatória da comunidade.

## ADR 001 · Publicação por revisões e objetos privados

Aceito para a implementação em 05/12/2026. Os tipos editoriais compartilham identidade, slug estável e regras de revisão. `content_documents` aponta para a revisão atual e para a revisão pública. Os campos permitidos são definidos e validados por cada módulo Go e armazenados em `content_revisions`. Previews, comparação e restauração usam o mesmo tipo editorial. Uma edição em revisão mantém a publicação anterior. Remoções definitivas reservam a URL e aplicam a revogação a revisões e backups posteriores. O CMS usa HTML renderizado no servidor e campos definidos no código.

Solicitações, sessões, arquivos e cache do GitHub têm tabelas próprias. Propostas ficam privadas e podem se vincular a um rascunho sem copiar dados de contato. A foto ou PDF publicado referencia um objeto privado por identificador. A entrega consulta o registro público e o direito vigente. O inventário preserva o backend de origem. A transição de backend exige copiar, verificar os objetos de destino e atualizar as referências de uma vez.

O modelo mantém cada publicação vinculada a um snapshot. Despublicar retira a revisão pública. Uma remoção definitiva redige revisões e invalida referências. Revogar um arquivo bloqueia entrega e derivados pela autorização vigente e coloca a exclusão física em uma fila com novas tentativas. Quando um arquivo possui mais de uma referência, a retirada de um documento preserva os vínculos independentes ainda válidos. A [matriz de aceite](acceptance.md) registra a escala exercitada em homologação.

## ADR 002 · Autoridade de recuperação fora do servidor

Registrado em 05/12/2026. Uma cópia cifrada contém o banco e os objetos de sua geração. A restauração usa também a projeção cifrada atual no destino externo, com identidade da instalação, geração e marca durável de alteração pendente. A marca é persistida antes de concluir uma mudança rastreada. A atualização da projeção permite reconciliar exclusões, retenção e autorizações após a perda do estado local. Indisponibilidade, corrupção ou pendência na autoridade impedem a recuperação; leia os requisitos do volume e a sequência em [backup e restauração](backup.md).

Acoplar a marca externa à transação foi necessário porque uma segunda cópia diária do banco abriria uma janela de reintrodução de dados entre a exclusão e a próxima cópia. A chamada de recuperação usa o volume atual como autoridade. O isolamento, a proteção contra restauração de uma versão antiga desse volume e a custódia das chaves fazem parte da configuração operacional.

## ADR 003 · Pedido de acesso pela identidade do GitHub

Registrado em 06/12/2026. O callback verifica a identidade antes de abrir um pedido por ID estável em `admin_access_requests`. Contas pendentes ficam sem sessão administrativa. Um administrador escolhe o papel em **Acessos**. A concessão e a remoção do pedido são atômicas, com auditoria na trilha de acessos.

O pedido guarda ID, nome de usuário e data. Identificações repetidas atualizam o nome e preservam a data. Uma conta inativa continua sob gestão de **Acessos**. A recuperação reaplica as permissões da autoridade atual e descarta os pedidos da cópia para evitar reintroduzir registros expirados. A pessoa pode fazer um novo pedido após a recuperação.

## Sinais de operação

Os jobs registram um estado por serviço no SQLite. O painel apresenta alertas para o administrador e reutiliza a navegação da central. A verificação SMTP abre uma sessão TLS e autentica no relay configurado sem enviar mensagens. O estado do serviço é independente da fila de casos restritos. A cópia externa verificada, o estado da autoridade, o cache do GitHub, a integridade referencial e as verificações de armazenamento e retenção orientam a operação local. [Ritmo e procedimentos](operations.md#tarefas-operacionais)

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
| partners | nome, tipo parceiro/apoiador/patrocinador, descrição do apoio, site, logo autorizado, vigência opcional, ordem, publicado |
| resources | id, título, tipo PDF/link/artigo editorial/tutorial, tema, resumo, chave/URL ou conteúdo autorizado, autor/crédito, autorização, event_id/program_item_id opcionais, estado de publicação |
| admins / sessions_admin | GitHub user ID único autorizado, papel fixo, ativo, sessão revogável/expiração e vínculo de autenticação |
| admin_access_requests | ID e nome de usuário confirmados pelo GitHub, data do primeiro pedido pendente |
| admin_requests | id, tipo, referência à submissão privada, estado, prioridade, responsável, classificação de acesso, origem e datas |
| request_comments | solicitação, autor administrativo, comentário interno, data e visibilidade |
| conduct_reports | referência à solicitação restrita, relato privado, contato opcional, contexto, decisão e dados mínimos de acompanhamento |
| privacy_requests | referência à solicitação restrita, escopo de direito/remoção, contato mínimo e estado |
| admin_notifications | destinatário, referência autorizada, categoria, lida_em, criada_em |
| email_outbox | evento/idempotência, destinatário autorizado, referência, estado/tentativas e próxima execução; sem conteúdo sensível |
| retention_policies / retention_runs | categoria, prazo/gatilho, versão da política, exceções autorizadas, execução e resultado agregado |
| content_revisions | tipo/id de conteúdo, revisão, estado, snapshot editorial sanitizado, autor/data, referência de restauração |
| content_settings | links e conteúdo público editável com validação |
| audit_log | agente administrativo, ação, tipo/id do recurso, revisão, instante, motivo quando pertinente, classificação; sem segredo/dados privados desnecessários |
| removal_requests | referência de conteúdo, contato privado mínimo, estado e resolução (se formulário aprovado) |

Tabelas existentes sessions/events são de analytics: preservar e diferenciar do domínio de eventos. Migrações numeradas, idempotência, foreign keys em conexões, transações, constraints, índices por slug/status/data, UTC e exibição local. Planejar upgrade sem destruir dados de analytics; backups testados; WAL e estratégia segura de snapshot, não copiar arquivo aberto isoladamente. Nada de tabelas de vagas, membros de WhatsApp, contas públicas, perfis de participantes, presença, inscrições ou pagamentos próprios. Não criar estruturas para futura integração de identidade com vagas sem aprovação. Formulários públicos de proposta são registros privados de contato, não contas de membro. Implementar filtros/agenda mensal com limites de data, .ics correto, duplicação de evento transacional como rascunho e categorias que preservem integridade histórica. Nomes e esquema acima são sugestões de implementação.

## Administração, segurança e privacidade

Antes de publicar admin, definir bootstrap seguro (sem senha padrão), identidade/autenticação, recuperação, sessões com cookies HttpOnly/Secure/SameSite, expiração e logout, CSRF, controle de acesso servidor a servidor e permissões mínimas. O GitHub OAuth confirma a identidade. O painel exige autorização local ativa pelo ID estável e um papel fixo. Identidades novas podem abrir um pedido conforme a ADR 003. Validar state de uso único, callback e redirect URI, proteção contra CSRF, PKCE, escopos mínimos; segredos no servidor, tokens não expostos ao browser ou logs e não persistir token do provedor sem necessidade. Rotacionar sessão após login, verificar papel/estado a cada operação, invalidar sessões após revogação, timeout e logout. Bootstrap inicial por ID autorizado em configuração segura e recuperação administrativa documentada. Sem senha local, Google, SSO entre projetos ou conta de participante. Rate limit para login, analytics e formulários; validar corpo, MIME e tamanho; não aceitar caminhos/HTML/URLs arbitrários; proteção XSS, redirects, upload e travessia de diretório. Logs sem segredos nem contato pessoal; auditoria de alterações e exclusões. Segredos em ambiente/bootstrap; configurações editoriais no admin. HTTPS no proxy, security headers, CSP compatível com templ/HTMX e bibliotecas revisadas. Manter dados privados fora de páginas e caches públicos.

Mídias: não criar tabelas nem CRUD de álbuns; consultar registros publicados por data e contexto de evento (event_id opcional), com índices adequados e paginação estável. Crédito geral por evento e crédito individual. Fotos e PDFs servidos pelo site por interface de armazenamento configurável com implementações local persistente e S3 compatível (incluindo R2), aprovadas na etapa 6. Não gravar no filesystem efêmero nem no Git. Vídeos são exclusivamente links externos autorizados; sem upload/transcodificação/download de vídeos. Evitar autoplay e embeds rastreadores por padrão; validar provedores/URLs sem buscar arbitrariamente endereços internos (SSRF).

Formulário público de fotos/links: limites por arquivo, submissão e frequência, validação de conteúdo real, quarentena privada, autorização por função, antispam, rejeição segura e confirmação. Limites configuráveis pelo administrador dentro de tetos técnicos; sugestões iniciais, não valores aprovados: 10 MB por imagem, 20 MB por PDF, até 10 fotos por submissão e limite total de 50 MB. Validar limites absolutos, dimensões/pixels e concorrência antes de processamento. JPEG/PNG/WebP, reprocessamento, remoção de EXIF/localização, versões responsivas, rejeição de SVG/executáveis. PDFs com MIME/assinatura válidos, limite de tamanho, validação e tratamento seguro (evitar execução de conteúdo ativo), sem acesso público antes da aprovação. Usar chaves opacas geradas no servidor; separar mídia privada e publicada.

Downloads: servir somente imagens publicadas e autorizadas; lote ZIP de evento composto a partir da seleção autorizada no instante da geração/acesso, limites de volume/tempo, nomes sanitizados e créditos; não incluir vídeos. URLs expiradas ou revogadas e pacotes/cache invalidados quando houver mudança de autorização, despublicação ou remoção; nenhuma promessa de impedir cópia de arquivo público. Compartilhamento com URL pública, OG e geração de card estático com conteúdo e imagens autorizados, fallback sem foto; não persistir contatos ou imagens privadas nos derivados. Retrospectiva anual por consultas a eventos/mídias/materiais/marcos publicados no período; métricas calculadas com fontes explícitas, sem contagem inferida de membros/presença. Preservar histórico público legítimo e separar retenção de dados privados/quarentena/backups. Armazenamento e limites configuráveis aprovados na etapa 6; valores iniciais e tetos devem ser homologados. Retenção configurável aprovada na etapa 5.

Analytics: revisar minimização (não enviar query strings, referrer completo, texto livre ou dados pessoais; reduzir user-agent), consentimento/base adequada, retenção e purge antes de expandir. Identificador aleatório não deve ser tratado como anonimato garantido. Separar métricas de CTA de ingresso confirmado no grupo: site não conhece membros nem mensagens. Contar clique como clique, não adesão. Limitar ingestão e duplicatas, testar retorno de aba e navegação multipágina.

## Administração, moderação e versões (etapa 5)

Papéis fixos e autorização centralizada por ação e domínio; negar por padrão, aplicar em rotas HTML/HTMX, APIs, buscas, filtros, contadores, notificações e dados derivados. Ver matriz proposta em governance.md. Editor, organizador e administrador não são perfis públicos. Tratar denúncias e solicitações de privacidade como classes restritas: checagem de acesso por categoria/atribuição/conflicto, sem consulta genérica que vaze registros, identificadores ou contagens. Se não houver responsável elegível, deixar pendência restrita e encaminhar pelo procedimento de escalonamento aprovado; não ampliar acesso automaticamente.

Central unificada utiliza referência tipada às tabelas de origem, evitando duplicar conteúdo privado; transições validadas em serviço, responsabilidade/prioridade/comentário auditados, vínculo de aprovação a rascunho sem publicação automática. Rascunhos não são indexados. Criar revisão de conteúdo e registrar auditoria em transação; manter ponteiro para revisão pública, tratar concorrência/edições obsoletas, restauração como nova revisão após checagem de autorização e existência dos arquivos. Não copiar dados privados para snapshot editorial. Remoção válida prevalece sobre versões, pacotes e caches; manter registro mínimo não sensível de remoção e aplicar novamente ao restaurar backup.

Notificação e outbox persistentes: gravar nova solicitação e evento de notificação na mesma transação; worker com retry limitado/backoff, idempotência, rechecagem de permissão/destinatário antes do envio e logs sem relato/contato sensível. Enviar e-mail mínimo, link autenticado e alerta no painel; não bloquear recebimento por indisponibilidade SMTP. SMTP configurável pelo administrador; senha cifrada em repouso e chave de cifragem externa ao banco, conforme operations.md. Sem integração automática WhatsApp. Retenção por categoria, rotina agendada com prévia/contagem quando útil, política versionada, exceções documentadas, purge de derivados e evidência sem preservar dados excluídos. Configuração administrativa restrita a valores válidos e sem comprometer obrigações de privacidade. Não guardar denúncias sensíveis em histórico editorial, analytics ou telemetria.

## Integração pública GitHub e curadoria (etapa 4)

Apenas repositórios públicos vinculados a projetos oficialmente adotados. Validar owner/repo e host permitido; usar API oficial do GitHub em leitura, com timeouts, limites, paginação e cache no servidor. Consumir metadados (descrição, linguagens, stars, contribuidores públicos), issues abertas selecionadas por labels/curadoria e eventos/atividade públicos relevantes, distinguindo PRs de issues. Nenhuma escrita, webhook obrigatório, scraping, acesso a repositórios privados, execução de código ou cópia integral de discussões. Se usar credencial para limites de API, deve ficar apenas no servidor, com menor privilégio e sem acesso desnecessário a recursos privados. Atualizar diariamente em job persistente/controlado, sem webhooks e sem chamadas por visita; retry com backoff e limites em falhas, mantendo último cache válido. Credencial opcional de leitura pública mínima fora do painel, nunca reaproveitar token OAuth de administrador. Registrar timestamp/fonte; servir último snapshot válido com indicação de desatualização quando API falhar, retornar estados vazios honestos quando não houver dados. Tratar conteúdo externo como não confiável, escapar HTML, validar links e respeitar rate limits; não buscar hosts arbitrários.

Propostas de projeto e dados de contato ficam restritos à moderação; somente projetos aprovados e marcados como oficiais aparecem em catálogo, buscas, sitemap e home. Não copiar proposta privada para registro público sem revisão editorial. O cadastro editorial de colaboradores é diferente de usuário, identidade de autenticação ou membro de grupo; autoria pública e créditos exigem autorização apropriada. Diretório do ecossistema diferencia tipo, cidade, categoria e vínculo confirmado com a comunidade; empresas gratuitas sem cobrança/promoção de vagas. Biblioteca usa classificação editorial, recursos de evento já existentes, PDFs tratados conforme etapa 3 e links oficiais; não criar plataforma de publicação por visitantes. Campos/esquema são propostas técnicas; papéis, retenção e aprovação seguem etapa 5 e governance.md.

## Sistema visual e tema

Layout compartilhado templ e tokens CSS em dois temas, escuro padrão e claro opcional. Persistência de preferência no navegador, sem conta de membro, com valor validado, aplicação antes da pintura inicial e fallback dark. Não adotar framework JS adicional. Ver [direção visual aprovada](visual-direction.md) para detalhes, movimento, contraste e aceite. Testar ausência de preferência, alternância, recarga, navegação, SSR, mobile/desktop e reduced motion; preservar logos oficiais e não versionar mockups. Dados demonstrativos não são conteúdo real.

## SEO, desempenho e acessibilidade

SSR, title/description/canonical/OG por página; sitemap.xml e robots.txt; dados estruturados Organization e Event somente para conteúdo real e publicado; evitar indexar admin/rascunhos; URLs estáveis e redirects quando necessário. Centralizar URL pública e canais, confirmar domínio antes de produção. Reduzir logos grandes, lazy-load da galeria, dimensões explícitas, imagens responsivas, fontes e scripts locais ou dependências auditadas. Medir mobile com rede limitada e dispositivos reais: metas propostas LCP ≤2,5s, INP ≤200ms, CLS ≤0,1 no p75 quando houver dados de campo; antes disso testes de laboratório como aproximação. Testar teclado, foco, contraste, reduced motion, alt, navegação sem JS; não alegar conformidade sem auditoria.

## Infraestrutura aprovada (etapa 6)

Docker sob Coolify; manter um serviço de aplicação e SQLite em volume persistente, sem réplicas concorrendo no mesmo arquivo ou banco sobre filesystem de rede incompatível. Implementar desligamento gracioso, health check, migração versionada e rollback. Homologação em ambiente separado, HTTPS no proxy, configuração de host público confiável. Ver [operations.md](operations.md).

Interface de storage com operações de gravar, abrir/servir, remover e verificar integridade, separação privada/publicada, IDs opacos, metadados no SQLite e referência a backend/chave. Adaptadores local e S3/R2, endpoint/região/bucket/prefixo configuráveis com segredos de infraestrutura. Validar configuração e conectividade; não mudar destino silenciosamente. Procedimento explícito de migração de objetos, hashes, inventário, corte e rollback. Evitar tornar bucket privado público; autorizar pelo servidor e usar entrega de mídia pública/URLs de curta validade conforme necessidade, sem expor quarentena. Backups precisam incluir dados, objetos e referências suficientes para recuperar ambos os backends.

SMTP no painel é exceção explícita às configurações exclusivamente de infraestrutura. Credencial armazenada cifrada por mecanismo autenticado, chave mestre injetada por segredo externo, versão de chave e rotação planejada. Campo de senha somente escrita (vazio mantém senha, apagar exige ação explícita); nunca retornar em GET, versões, logs, dumps de configuração ou métricas. Host/porta/destino e autenticação validados, TLS obrigatório para credenciais, proteção contra acesso a destinos internos não autorizados e abuso de teste; configuração explícita de allowlist de relay quando necessário. Outbox, retry e auditoria sem segredos. Segredos OAuth e storage continuam externos; não guardar chave mestre junto do banco/backup cifrado.

Jobs diários com registro da última execução, controle de duplicidade/concorrência, fuso e janela configuráveis pela operação: sincronização de GitHub público, backup consistente, cópia externa e verificação. Retenção/limpeza conforme política; e-mail outbox processado conforme pendências sem depender do backup diário. Escolher mecanismos simples e reproduzíveis; não exigir Redis, broker, microserviços ou serviço externo adicional. Backups automáticos diários e cópia externa protegida, com inventário, integridade e testes periódicos de restauração isolada; não considerar backup bem-sucedido apenas por gerar arquivo. Destino, retenção, periodicidade de testes e RPO/RTO devem ser definidos com os responsáveis antes de produção.

## Operação e testes

Preservar comandos do README, health check e persistência Docker. Adicionar ao plano de implantação migração/backups, rollback, TLS, volume de mídia, health, logs e graceful shutdown. Separar dev/homologação/produção; fixtures sintéticas; restaurar backup em ambiente isolado antes de upgrade relevante. Não acionar serviços externos pagos sem acordo. Preservar workflow GitHub existente, sem novos workflows, ferramentas, hooks, linters ou migração de CI/CD; não acionar manualmente. PR/push na main pode disparar o workflow, alinhar integração com mantenedores. Testes unitários de regras, integração HTTP/SQLite, autorização, upload, migração, filtros, datas/fuso, .ics, estados de página, link WhatsApp e links de vagas, browser mobile e desktop. Rodar make check, teste JS existente, templ generate quando alterar templates e Docker build pertinente. Acrescentar testes aos mecanismos existentes, sem criar nova infraestrutura de verificação. Homologar UX mobile/desktop, fluxos críticos manuais e com membros voluntários antes de publicar. Registrar comandos e resultados reais.
