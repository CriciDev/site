# AGENTS.md

Última atualização: 06/12/2026.

## Branch obrigatória
- Trabalhar exclusivamente no fork `gabrielpgava/criciumadevs-site`, branch `feat/community-platform`. Verificar remote e branch antes de editar, testar, commit ou push. Não alterar `main`, `docs/community-platform-2026-12-04`, upstream ou PR #20. Não criar novas branches remotas para tarefas de agentes; orquestrador integra alterações em escopos não conflitantes na branch autorizada. Não sobrescrever trabalho existente, não usar force push, não abrir PR nem publicar sem aprovação.
- Conceito visual aprovado em 05/12/2026: leia [direção visual](docs/visual-direction.md). Iniciar implementação real, sem protótipo HTML separado, mockups ou imagens geradas no Git. Usar marca original, composição mais quadrada, leve e divertida, animações discretas e responsivas. Dark padrão e tema claro opcional persistido, em páginas públicas e administrativas.

## Antes de implementar
- Leia [README](README.md), [produto](docs/product.md), [decisões](docs/decisions.md), [arquitetura](docs/architecture.md), [roadmap](docs/roadmap.md), [operação](docs/operations.md), [implementação](docs/implementation.md), [governança](docs/governance.md) e [marca](marca.md). O diagnóstico base está em [docs/audit-2026-12-04.md](docs/audit-2026-12-04.md).
- WhatsApp é a base da comunidade; o site complementa o grupo. Não implemente chat, feed social, fórum, cadastro de membros, mensagens privadas ou vagas locais. A página /vagas é apenas um placeholder “Em construção” com os dois links oficiais de contribuição.
- Etapa 1 aprovada: preservar marca, dark como padrão e tema claro opcional; pt-BR; foco regional Sul de SC com Criciúma como referência; home dinâmica com conteúdo real; páginas independentes; mobile-first; interações leves e reduced motion. Não adicionar cadastro opcional de membros; adicionar seletor dark/light conforme decisão de 05/12/2026.
- Etapa 2 aprovada: eventos próprios e parceiros, lista e calendário mensal, categorias personalizáveis, duplicação como rascunho, histórico completo e detalhe com programação/palestrantes/galeria/materiais, compartilhamento e .ics. Sugestões públicas por formulário/WhatsApp e chamada permanente de palestras capazes de originar novos eventos. Formulários sem conta e submissões privadas. Inscrições via WhatsApp/plataforma externa, pagamento externo; sem RSVP, presença, check-in ou cobrança local.
- Etapa 3 aprovada: galeria cronológica única sem entidade/CRUD de álbuns; eventos são agrupamentos contextuais de mídia. Fotos gerenciadas pelo site (local persistente ou S3/R2, etapa 6), vídeos somente por URL externa; formulário público sem conta e WhatsApp com moderação; créditos por mídia/evento; ampliação e navegação contextual; download individual ou lote de fotos autorizadas; PDFs e links de palestras; retrospectiva anual com dados reais e cards de compartilhamento. Preservar histórico respeitando remoções, direitos e privacidade. Não servir submissões privadas, nem hospedar/transcodificar vídeos.
- Etapa 4 aprovada: catálogo exclusivamente de projetos oficiais, sugestões de novas iniciativas por formulário público/WhatsApp com aprovação de adoção; GitHub somente leitura de repositórios públicos, metadados/issues/atividade com cache e fallback; CTAs WhatsApp/GitHub. Diretório gratuito e moderado de empresas regionais, instituições/cursos/iniciativas e comunidades parceiras; biblioteca curada de materiais, artigos, tutoriais e links. Reconhecer mantenedores e contribuições técnicas/não técnicas com autorização, sem contas públicas, ranking ou diretório de membros. Sem marketplace, gestor de issues ou vagas locais.
- Etapa 5 aprovada: CMS administrativo completo e identidade verificada exclusivamente pelo GitHub. Refinamento de 06/12/2026 permite que uma conta solicite acesso pelo login. Um administrador atribui o papel pelo painel, usando o ID estável, antes da primeira sessão administrativa. Papéis fixos administrador, organizador e editor; autorização servidor-side, publicação direta só quando permitida e revisão de submissões públicas. Central unificada com atribuição, prioridade, comentários e histórico; denúncias/privacidade restritas. Configurações funcionais pelo painel; segredos/bootstrap fora, exceto SMTP protegido conforme etapa 6. Apoiadores transparentes, conduta pública, retenção por categoria, versionamento/restauração segura, dashboard agregado, notificação interna e e-mail de novas solicitações sem dados sensíveis. Matriz proposta em docs/governance.md; negar por padrão.
- Escopo reconfirmado: não implementar perfis de participantes, painel de membros, conta pública, login Google, SSO ou integração de identidade com vagas. A página editorial de colaboradores autorizados não é diretório de membros. Qualquer evolução futura exige aprovação explícita; não criar tabelas, rotas ou interfaces de perfil preventivamente.
- Etapa 6 aprovada: manter Go/templ/HTMX/SQLite/MIT; local e S3/R2 configuráveis; Docker/Coolify; analytics próprio; SMTP administrável com senha cifrada e chave externa; GitHub público atualização diária; backups diários com cópia externa e testes periódicos; SEO/GEO factual; upload configurável dentro de tetos técnicos. Implementar por módulos com orquestrador e agentes especializados, contratos comuns, tarefas pequenas e revisão. Homologar técnica/UX/fluxos e com membros voluntários antes de publicar.
- Qualidade escolhida para este projeto: manter somente ferramentas/verificações existentes. Acrescentar testes aos mecanismos atuais; não adotar novos hooks, linters, format-check, workflows, runners ou ferramentas de CI/CD por padrão. Essa decisão específica prevalece sobre recomendações gerais de qualidade. Preservar workflow já existente; não executar manualmente nem alterar sem aprovação. Não confundir testes de novas funcionalidades e homologação com troca de infraestrutura de qualidade.
- Diferencie requisitos propostos e implementados. Preserve licença MIT, autoria, identidade, canais oficiais e fluxo de contribuição; não altere o upstream sem autorização.

## Contexto
- Site oficial da comunidade Criciúma Devs.
- Stack: Go, `templ`, HTMX, SQLite e Docker.
- A home é renderizada com `templ` e os eventos de analytics são salvos em SQLite.

## Estrutura principal
- `cmd/site`: entrypoint da aplicação.
- `internal/app`: bootstrap, banco e servidor HTTP.
- `internal/server`: rotas e handlers.
- `internal/analytics`: persistência e modelo de eventos.
- `pages/home`: template da home.
- `assets/`: CSS, JS e imagens.
- `db/schema.sql`: schema do SQLite.

## Regras de edição
- Edite `pages/home/page.templ`, nunca `page_templ.go` manualmente.
- Depois de alterar `.templ`, rode `templ generate`.
- Prefira mudanças pequenas e seguras.
- Mantenha nomes de classes CSS em camelCase.
- Evite introduzir novos nomes no padrão BEM.
- Não mexa em arquivos gerados quando a mudança puder ser feita na fonte.

## Estilo
- Go: siga o estilo idiomático padrão.
- CSS: camelCase para classes.
- JS: funções pequenas, sem adicionar frameworks extras.
- HTML/templ: direto e legível, sem abstração desnecessária.

## Validação
- Use `make check` antes de concluir mudanças.
- Se alterar templates, rode `templ generate` antes de validar.
- Se mexer em analytics ou server, confirme com `go test ./...` e `make check`.

## Comandos úteis
- `make dev`: hot reload no host.
- `make dev-docker`: hot reload no Docker.
- `make up`: sobe a versão Docker.
- `make test`: roda testes.
- `make build`: compila em `tmp/site`.
- `make check`: fmt, vet, test e build.

## Banco e arquivos gerados
- Banco local padrão: `data/cricidev.db`.
- Arquivos em `data/*.db*` e `tmp/` são gerados e não devem ser versionados.
- O schema do banco vem de `db/schema.sql`.

## Boas práticas
- Leia o código existente antes de propor refatorações.
- Evite renomeações amplas sem necessidade.
- Preserve o comportamento visual e os fluxos existentes.
- Se uma mudança exigir quebra, sinalize antes.

## Evolução e qualidade
- Preserve Go, templ, HTMX, SQLite, Docker e CSS camelCase. Use Go idiomático, SQL parametrizado, serviços e repositórios proporcionais à necessidade; SSR e melhoria progressiva. Não introduza SPA, ORM, microserviços ou frameworks sem decisão registrada.
- Crie layout e componentes compartilhados quando houver mais páginas; não editar arquivos gerados manualmente. Não invente dados, contagens, fotos, parceiros ou eventos públicos.
- Priorize mobile, navegação por teclado, foco visível, contraste, alt, formulários com labels, reduced motion; WCAG 2.2 AA como meta proposta. Verifique a jornada de entrar no WhatsApp, descobrir evento, ver galeria, contribuir e operar conteúdo.
- Autorização e validação no servidor, CSRF nos fluxos administrativos e demais operações autenticadas, limites de abuso, URLs seguras, logs sem dados privados. Migrações versionadas e não destrutivas com testes de upgrade e backup/restore. Não sincronize números, conversas ou membros do WhatsApp.
- Execute `make check` e `node --test assets/js/analytics.test.js` (requer Node.js; não incluído no Makefile). Se alterar templates, rode `templ generate`; se pertinente, `docker compose build`. Confirme os estados vazio, erro, sucesso e acesso indevido; registre evidência e limitações.
- Não criar hooks pre-commit/pre-push, adicionar lint/format-check, migrar runners ou criar outro CI/CD nesta evolução. Manter verificações e workflow existentes, sem acionar manualmente ou alterar o workflow. Considerar que PR/push na main podem acioná-lo; combinar integração com mantenedores antes. Não inventar comandos nem omitir falhas.
- Atualize documentação e testes com a mudança; inclua data real, ADR para decisão difícil de reverter e PR com evidência de validação. Respeite o escopo comunitário e mantenha todos os requisitos necessários disponíveis neste repo.
