# Matriz de implementação e aceite

Revisão de 05/12/2026 no fork `gabrielpgava/criciumadevs-site`, branch `feat/community-platform`. O ponto de partida da auditoria foi `bf9cb11`. A numeração acompanha as [68 decisões aprovadas](decisions.md). A [direção visual](visual-direction.md) e os refinamentos posteriores aparecem separadamente. O fluxo de pedidos de acesso foi validado em 06/12/2026.

- **V** · Implementado e validado no ambiente local descrito.
- **P** · Implementado parcialmente ou com uma parte do aceite local ainda sem evidência.
- **N** · Não implementado.
- **E** · Dependente de homologação externa. A evidência local consta na mesma linha.

## 1. Identidade e experiência

| Decisão | Estado | Evidência e limite |
| --- | --- | --- |
| 1.1 · Identidade | V | Marca original, cores e tipografia no layout SSR. Revisão no Chrome em telas públicas e administrativas. |
| 1.2 · Home dinâmica | V | SQLite editorial abastece eventos, registros, projetos e novidades. Jornadas com base sintética preenchida e instalação inicial sem acervo. |
| 1.3 · Público amplo | V | Home, sobre e chamada de palestras em pt-BR, com entrada pelo WhatsApp e formulários públicos sem conta. |
| 1.4 · Região Sul de SC | V | Posicionamento regional na home e nos metadados. O diretório exige verificação regional para publicar. |
| 1.5 · Sem cadastro público | V | Visita e submissões pelo navegador sem sessão. URLs administrativas exigem sessão autorizada. |
| 1.6 · Português brasileiro | V | Locale da página, datas da agenda e interfaces de navegação, formulários e administração revisados em pt-BR. |
| 1.7 · Dois temas | V | Escolha persistida no servidor. Chrome confirmou primeira visita escura, alternância, recarga e navegação em ambos os temas. |
| 1.8 · Interações sutis | V | Foco, teclado, menu, controles de galeria e preferência de movimento reduzido exercitados em Chromium. |
| 1.9 · Páginas independentes | V | Navegação por rotas e formulários SSR. Filtros de agenda com melhoria HTMX e fallback por GET, exercitados no Chrome. |
| 1.10 · Mobile-first | E | Chrome em cinco resoluções nos dois temas, incluindo formulários e tabelas. Falta aceite em dispositivos físicos e com leitor de tela. |

## 2. Eventos e participação

| Decisão | Estado | Evidência e limite |
| --- | --- | --- |
| 2.1 · Eventos próprios e parceiros | V | Editor de evento valida origem e organizador. Listagem e detalhes com SQLite sintético e testes de agenda. |
| 2.2 · Inscrições externas | V | Cadastro valida o destino HTTPS e o detalhe direciona para o canal escolhido. |
| 2.3 · Sugestões públicas | V | Formulário e CTA WhatsApp. Navegador confirmou recebimento privado, triagem e rascunho vinculado. |
| 2.4 · Palestras | V | Chamada permanente, formulário sem evento prévio, triagem privada e conversão editorial em novo rascunho exercitadas. |
| 2.5 · Lista e calendário | V | Alternância e filtros no Chrome com HTMX e navegação por GET. Teste Go cobre fuso, virada de dia e eventos de vários dias. |
| 2.6 · Histórico | V | Eventos passados consultáveis e vínculos mantidos na presença de categorias desativadas. Rota individual preservada durante atualizações. |
| 2.7 · Presença | V | Fluxo de inscrição externo. A inspeção de rotas e cadastros confirma a ausência de RSVP, presença ou check-in no portal. |
| 2.8 · Divulgação e calendário | V | Compartilhamento iniciado pelo visitante e download de `.ics` na jornada. Testes de escaping, quebra de linhas e cancelamento. |
| 2.9 · Duplicação | V | Organizador duplica como rascunho, sem datas, inscrições ou resultados da edição original. Testes HTTP e editor. |
| 2.10 · Categorias | V | CMS e seletor de categorias publicadas. Testes de desativação, proteção da referência e criação de nova edição. |
| 2.11 · Eventos pagos | V | Preço informativo e inscrição externa. Validação no editor exige encaminhamento HTTPS para evento pago. |
| 2.12 · Detalhe completo | V | Programação, palestrantes autorizados, formato, inscrição, galeria e materiais associados à edição na fixture e nos testes de agenda. |

## 3. Galeria e memória

| Decisão | Estado | Evidência e limite |
| --- | --- | --- |
| 3.1 · Galeria única | V | Consulta cronológica paginada no SQLite, filtros e vizinhos no contexto. Teste com volume suficiente para a segunda página. |
| 3.2 · Fotos e vídeos | V | Fotografias geridas pelo site nos dois adaptadores de laboratório. Links validados para vídeo externo. |
| 3.3 · Envio moderado | V | Envio público e registro administrativo de origem WhatsApp. Quarentena e promoção para rascunho exercitadas. |
| 3.4 · Downloads | V | GET e HEAD para fotos autorizadas, seleção em ZIP por evento e bloqueio de URLs conhecidas após revogação. |
| 3.5 · Materiais | V | PDF sintético validado no backend e links externos curados com autoria, evento e visibilidade editorial. |
| 3.6 · Retrospectiva | V | Filtros, anos e indicadores de registros públicos exercitados com SQLite sintético. Teste de histórico inclui datas, eventos realizados e projetos oficiais. |
| 3.7 · Créditos | V | Campos de crédito individual e geral do evento no CMS, na galeria e no material de download. Conferidos com fixture. |
| 3.8 · Visualização | V | Imagem responsiva, navegação contextual, interação de galeria e alternativa por rota individual sem JavaScript. |
| 3.9 · Cards | V | PNG gerado pelo site para compartilhamento. Testes de edição/revogação, inclusive durante a geração, e fallback com dados públicos. |
| 3.10 · Retenção do acervo | E | Remoção definitiva, histórico redigido, revogação e falha física com nova tentativa exercitadas. Falta validar versões e réplicas no provedor escolhido e confirmar direitos das fotos reais. |

## 4. Projetos e ecossistema

| Decisão | Estado | Evidência e limite |
| --- | --- | --- |
| 4.1 · Projetos oficiais | V | Validação de adoção antes de publicar, filtro em lista e recusa na rota direta. Inclui site e projeto separado de vagas. |
| 4.2 · Propostas | V | Formulário e CTA WhatsApp. Solicitação privada e conversão moderada, com adoção antes da publicação. |
| 4.3 · GitHub público | V | API simulada cobre metadados, issues, atividade, fallback e mudança de visibilidade. Na consulta real do laboratório, site e vagas-backend atualizaram. A API limitou vagas-frontend, e o catálogo continuou atendendo. |
| 4.4 · Reconhecimento | V | Tipos de contribuição técnica e não técnica com autorização, disponíveis nas páginas editoriais. |
| 4.5 · Empresas gratuitas | E | Filtros e moderação do diretório local verificados. Mantenedores confirmam o conteúdo e os critérios de curadoria reais. |
| 4.6 · Instituições e cursos | V | Editor e diretório com cidade, tipo, área, link e revisão. Testes de catálogo com dados descartáveis. |
| 4.7 · Comunidades parceiras | E | Validação de parceria e links antes da publicação. Convites e vínculos reais dependem dos responsáveis. |
| 4.8 · Biblioteca | V | Busca, filtros, autoria e vínculo editorial. Materiais cuja autorização deixa de valer saem da consulta pública. |
| 4.9 · Colaboradores | V | Reconhecimento editorial com nome e links opcionais autorizados. Visibilidade e remoção verificadas sem conta de visitante. |
| 4.10 · Como colaborar | V | Campo editorial de necessidades e links para GitHub e WhatsApp no detalhe do projeto. |

## 5. Administração e governança

| Decisão | Estado | Evidência e limite |
| --- | --- | --- |
| 5.1 · Painel e CMS | V | Menu persistente por papel, dashboard, busca, filtros, paginação, editor e fila de aprovações em navegador e testes HTTP. |
| 5.2 · GitHub exclusivo | E | Login real da conta administradora confirmado no Docker local. Testes com OAuth simulado cobrem os três papéis, pedido pendente, aprovação, revogação, logout e falha do provedor. A OAuth App de produção requer homologação própria. |
| 5.3 · Papéis fixos | V | Testes com administrador, organizador e editor. Autorização conferida no servidor e na navegação, inclusive acesso por URL direta. |
| 5.4 · Aprovação | V | Rascunho, revisão, devolução, publicação autorizada e manutenção da revisão pública durante edição. Exercitados com fixtures e testes HTTP. |
| 5.5 · Central | V | Busca por POST, filtros, atribuição, prioridade, comentários e histórico. Testes de escopo protegem lista, busca, contadores e URLs restritas. |
| 5.6 · Configurações | V | Administração de canais, apresentação, apoio, limites, SMTP e retenção. Segredos de infraestrutura ficam fora da edição editorial. |
| 5.7 · Apoiadores | E | Publicação com autorização de identidade, tipo, vigência e links verificada no catálogo. Falta confirmar quem deve constar na lista real. |
| 5.8 · Conduta | E | Página pública e denúncia privada exercitadas. Usuário sem designação não acessa o caso por URL, lista ou notificações. Faltam texto final e responsáveis. |
| 5.9 · Retenção | E | Testes de prazos por categoria, suspensão, descartes e reaplicação após restauração. Políticas, prazos de backups e autorizações de exceção dependem dos mantenedores. |
| 5.10 · Revisões | V | Comparação, edição concorrente e restauração como nova revisão. Testes de remoção e retenção bloqueiam dados retirados em snapshots antigos. |
| 5.11 · Indicadores | V | Dashboard com métricas agregadas e contagens ajustadas ao papel. SQLite legado preservado, com minimização dos campos brutos. |
| 5.12 · Notificações | V | Notificação interna e outbox persistentes. Relay local autenticado confirma conteúdo mínimo, tentativas e recuperação. |

## 6. Infraestrutura e implementação

| Decisão | Estado | Evidência e limite |
| --- | --- | --- |
| 6.1 · Stack | V | Build da imagem Go, geração templ, filtros HTMX locais e instalação SQLite pelos comandos do projeto. |
| 6.2 · Storage local e S3/R2 | E | Local e RustFS por TLS, com upload, download, migração, falhas e restore. Falta repetir no Cloudflare R2 ou provedor escolhido. |
| 6.3 · Docker/Coolify | E | Compose isolado, health, volumes persistentes, reinício e SIGTERM no Docker local. Falta validar ambiente Coolify e volume externo independente. |
| 6.4 · Analytics | V | Testes Go e JS de ingestão, limites, deduplicação, exclusão e agregação. Upgrade pelo binário da main preserva eventos e sessões válidos. |
| 6.5 · SMTP protegido | E | Teste com SMTP local autenticado e TLS verificado, segredo cifrado, mensagens capturadas, tentativas e recuperação. Falta verificação no relay real. |
| 6.6 · Atualização diária | V | Teste Go em relógio controlado confirma cadência, intervalo de retry, fallback e alerta de falha persistente. |
| 6.7 · Backup e recuperação | E | Cópias cifradas e verificadas e ensaio isolado de perda da origem, com reaplicação de permissões e exclusões. Falta ensaio com montagem externa de produção e política aprovada. [Procedimento](backup.md) |
| 6.8 · SEO/GEO | V | SSR, metadados, JSON-LD factual, links canônicos, robots, sitemap e ausência de indexação na homologação. |
| 6.9 · Limites de upload | V | Limites administrativos dentro do teto técnico, rejeição de arquivo inválido, concorrência e quarentena. Multipart acima de 1 MiB exercitado em Docker. |
| 6.10 · MIT | V | `LICENSE` preservada. Dependências vendorizadas têm avisos próprios. |
| 6.11 · Verificações existentes | V | Gates locais mantidos. O diff conserva o workflow existente. |
| 6.12 · Trabalho por módulos | V | Lotes integrados na branch de implementação com revisão técnica, regressões e evidência de uso pelo ponto de entrada. |
| 6.13 · Homologação | E | Testes automatizados, laboratório Docker e Chrome local. Membros voluntários, dispositivos físicos e leitor de tela continuam como critérios de lançamento. |
| 6.14 · Agentes especializados | V | Orquestração por escopo de recuperação, mídia, retenção, identidade, interface, integrações e navegação, seguida de revisão de integração. |

## Refinamentos aprovados

| Refinamento | Estado | Evidência e limite |
| --- | --- | --- |
| WhatsApp como casa da comunidade | V | Home, menu, contato, projetos e chamadas de contribuição referenciam os canais oficiais. A aceitação do convite atual depende dos mantenedores. |
| Vagas como projeto separado | V | `/vagas` exibe “Em construção” e os dois repositórios oficiais. Verificação por teste HTTP e Chrome. |
| Palestra capaz de originar encontro | V | Proposta avulsa sem login, triagem e vínculo com rascunho de evento. |
| Único acervo e agrupamento por evento | V | O contexto de evento restringe ampliação, crédito e lote autorizado. A galeria principal preserva a ordem cronológica. |
| Conceito visual de 05/12 | V | Formas discretas, marca original, detalhe de terminal, fontes locais, dark e light. Capturas de teste guardadas fora do Git. |
| Identidade editorial e acesso administrativo | V | Mantenedores e colaboradores no catálogo editorial. Autenticação exclusiva para funções administrativas. |
| Pedidos de acesso pelo GitHub | V | No navegador com OAuth simulado, uma conta nova ficou pendente e foi bloqueada no painel. A conta administradora aprovou o pedido como Editor e o novo login recebeu esse papel. No Docker com GitHub real, o administrador abriu o contador e a lista de pedidos. |
| Layout administrativo de 06/12 | V | O Chrome validou nove rotas em quatro larguras de 320 a 1366 px nos dois temas. Sem transbordamento horizontal nem desvios no alinhamento da navegação. A fila abre pelo teclado, a aprovação foi exercitada em base isolada e o modo de movimento reduzido foi conferido. Seis verificações axe passaram sem violações e o contraste do ícone de tema claro foi conferido à parte. |
| Qualidade aprovada | V | Go, Node, templ e Compose locais. O workflow existente conserva conteúdo e gatilhos. |
| Remoção e segurança operacional | V | Consultas vigentes bloqueiam arquivo e derivados. Alertas deduplicados por serviço e reconciliação apoiada na autoridade externa. |
| Guardrails de publicação | E | Integração ao projeto oficial e publicação dependem de homologação e aprovação dos mantenedores. |

## Evidência técnica

- **Go e JavaScript.** A instalação inicial e o upgrade são exercitados em banco descartável. Os testes percorrem limites, CSRF, tentativas sem autorização, concorrência, rollback de migração e a restauração de backups com revogações. O teste JavaScript verifica minimização, sinais de privacidade e retry.
- **Upgrade pela entrada real.** O binário de `origin/main` em `6dcb3f5` recebeu dois eventos sintéticos em `POST /api/events`. A versão de homologação abriu o mesmo arquivo duas vezes. Home, agenda, galeria, vagas e detalhe de projeto retornaram HTTP 200. `integrity_check` retornou `ok`, `foreign_key_check` ficou vazio e os IDs permanecem com os campos brutos saneados. O Docker também iniciou com o schema legado e persistiu a atualização para a versão 15. O teste de falha na migração 008 reproduz rollback e reaplicação sem perder o registro legado.
- **Docker e integrações.** SQLite local, mídia local/RustFS e captura SMTP com TLS são ensaios reais no laboratório. O provedor OAuth e as respostas de conteúdo do GitHub usadas nas regressões são simulados. [Como reproduzir](homologacao.md)
- **Recuperação via CLI no Docker.** A cópia externa cifrada foi comparada à local. Após a remoção do volume sintético original, o comando falhou com autoridade ausente e deixou o destino sem banco. Ao fornecer a autoridade externa viva, recuperou SQLite, analytics legado, original e miniatura com hashes conferidos. O caso automatizado da perda total inclui revogação de acesso, arquivos e retenção. O descarte da área transitória após interrupção abrupta de um restore segue o [procedimento de backup](backup.md).
- **Navegador.** Chrome real em 320 × 680, 390 × 844, 768 × 1024, 1366 × 768 e 1920 × 1080, nos dois temas. Passaram 18 jornadas, 450 medições em estado vazio, 700 em estado preenchido e 88 verificações axe sem violações detectadas. A coleta de analytics aplicou HTTP 429 durante a sequência rápida de navegação. A rede não precisou de CDNs. Com JavaScript desabilitado, o navegador abriu o calendário pelo menu e enviou proposta persistida. Movimento reduzido, foco, árvore de acessibilidade e alerta operacional privado foram exercitados. [Roteiro de homologação](homologacao.md)
- **Segurança.** Verificação defensiva de cookies, OAuth, CSRF, autorização por função, isolamento de casos, escopo dos arquivos, tamanho e tipo de upload, caminhos, HTTPS do relay e confidencialidade de backup. A checagem de dependências consultou a base pública do Go e verificou a versão local do HTMX. Os limites concretos por integração constam das linhas acima.

### Execução das verificações

| Comando ou ensaio | Resultado |
| --- | --- |
| `templ generate` v0.3.1020 | Gerou os templates versionados. |
| `make check` | Formatação, vet, testes e build passaram. |
| `go test -count=1 ./...` | Passou sem reutilizar o resultado anterior dos testes. |
| `go test -race ./...` | Passou com detector de corrida. |
| `node --test assets/js/analytics.test.js` | Quatro testes passaram. |
| `docker compose build` | Imagem Linux arm64 construída com Go 1.26.11. |
| `./scripts/homolog compose run --rm --no-deps verificar` | Exercitou SMTP de captura com STARTTLS e RustFS com TLS. Passou. |
| Chrome e nova execução do pacote de reprodução | Passaram 18 jornadas, as matrizes visuais e o teste de alerta por papel. |
| `govulncheck` e verificação da versão de HTMX | Nenhum alerta detectado nas consultas de dependências executadas. |

A passagem inicial encontrou transbordamento nos uploads em 320 px, um POST de login recusado no Chrome devido a `Origin: null` e erro de reabertura do SQLite da autoridade durante o ensaio da imagem em Linux arm64. As correções foram verificadas nas mesmas entradas. A segunda revisão encontrou a atribuição de uma solicitação comum sendo recuperada sem as revogações posteriores. A regressão agora verifica que o editor anterior permanece sem acesso após perda da origem.

A amostra de rede lenta no Chrome simulou 400 ms de latência e 50 kB/s. O título da home ficou visível em 1,90–2,23 s em duas medições. A galeria pagina no SQLite e o painel editorial limita a página de resultados. A amostra sintética não mede limite de capacidade do acervo ou do ambiente Coolify.

## Pendências para lançamento

A aprovação dos textos e prazos, conteúdo editorial e direitos de imagem, convites e contatos, relay, bucket, aplicação OAuth real, domínio, Coolify, volume externo, chaves, tempo de recuperação e teste com membros são condições de lançamento. A instalação local usa serviços e dados descartáveis. A conexão com cada infraestrutura real deve ter evidência própria. [Checklist de publicação](operations.md#checklist-de-publicação)
