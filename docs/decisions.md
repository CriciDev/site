# Registro de decisões do Criciúma Devs

Criado em 04/12/2026. Última atualização: 05/12/2026.

Este registro contém as decisões de planejamento e os refinamentos aprovados. A especificação funcional permanece em [product.md](product.md). O estado de entrega do código está na [matriz de aceite](acceptance.md).

## Premissas aprovadas

- WhatsApp é a base da comunidade; o site é complemento público, não uma rede social.
- Vagas são um projeto separado. A rota /vagas apresenta “Em construção” e os links [backend](https://github.com/CriciDev/vagas-backend) e [frontend](https://github.com/CriciDev/vagas-frontend), sem gestão local.

## Etapa 1/6: identidade e experiência

Aprovada pelo solicitante em 04/12/2026.

| Nº | Tema | Escolha aprovada |
| --- | --- | --- |
| 1 | Identidade visual | A: Preservar a identidade atual e aprimorar o design |
| 2 | Página inicial | B: Dinâmica, com próximos eventos, fotos, projetos e novidades |
| 3 | Público-alvo | B: Todos os profissionais, estudantes e interessados em tecnologia |
| 4 | Abrangência | B: Todo o Sul de Santa Catarina, com Criciúma como referência |
| 5 | Cadastro de visitantes | A: Site totalmente público, sem cadastro de membros |
| 6 | Idioma | A: Português brasileiro |
| 7 | Tema visual | Revisada em 05/12/2026: dark como padrão e white/light mode opcional, mantendo a identidade atual (substitui A original) |
| 8 | Experiência | B: Moderna, interativa, com animações sutis e personalidade dev |
| 9 | Navegação | B: Páginas independentes com menu principal e home dinâmica |
| 10 | Prioridade | A: Mobile-first, com adaptação para computadores |

### Implicações e aceite

- Preservar marca, paleta, logotipos, tipografia e tom definidos em [marca.md](../marca.md); evoluir componentes sem rebranding, com alternância dark/light e dark padrão, conforme revisão de 05/12/2026.
- Home com conteúdo atualizável, próximos eventos, últimos registros da galeria, projetos e novidades editoriais reais; apresentar estados vazios honestos. CTA WhatsApp como entrada principal.
- Linguagem pt-BR inclusiva de iniciantes, estudantes, profissionais de diferentes áreas de tecnologia e pessoas interessadas; foco regional no Sul de SC e referência em Criciúma.
- Páginas públicas acessíveis sem conta, autenticação ou perfil de membro. Administração protegida é exceção funcional, não cadastro de visitante. Nenhuma rede social própria.
- Menu consistente em rotas independentes; navegação por teclado, foco e contraste; experiência mobile-first e desktop responsiva. Animações leves, respeitando reduced motion e sem prejudicar leitura, interação ou carregamento.
- Validar jornada visitante → WhatsApp, descoberta de evento, registro da galeria, projeto e /vagas, em celular e computador; validar estados sem conteúdo. Não considerar esses critérios implementados apenas por estarem documentados.

## Etapa 2/6: eventos e participação

Aprovada pelo solicitante em 04/12/2026, com refinamento da chamada de palestras na mesma data.

| Nº | Tema | Escolha aprovada |
| --- | --- | --- |
| 1 | Eventos divulgados | B: Eventos próprios e de comunidades parceiras |
| 2 | Inscrições | B: WhatsApp ou plataformas externas de inscrição |
| 3 | Sugestões de eventos | B: Formulário público simples e WhatsApp |
| 4 | Propostas de palestras | B: Formulário dedicado para interessados em palestrar; a proposta pode originar um novo evento |
| 5 | Visualização da agenda | B: Lista e calendário mensal |
| 6 | Histórico | A: Preservar todos os eventos realizados |
| 7 | Confirmação de presença | A: Não implementar no site |
| 8 | Divulgação | B: Botões de compartilhamento e adição ao calendário pessoal |
| 9 | Eventos recorrentes | B: Permitir duplicar eventos anteriores |
| 10 | Tipos de eventos | C: Categorias personalizáveis pelos organizadores, incluindo meetups, palestras, workshops, hackathons, grupos de estudo e encontros informais |
| 11 | Eventos pagos | B: Permitir eventos gratuitos e pagos, com pagamento externo |
| 12 | Página de evento | C: Informações completas, programação, palestrantes, localização, inscrição, compartilhamento, galeria vinculada, materiais e histórico pós-evento |

### Implicações e aceite

- Publicar eventos oficiais ou de comunidades parceiras identificadas; agenda pública em lista e calendário mensal, fuso America/Sao_Paulo; histórico completo dos eventos realizados, mesmo sem fotos, com URL preservada e ressalvas de privacidade.
- Inscrição por WhatsApp/plataforma externa e pagamento exclusivamente externo. Sem RSVP, lista de presença, check-in, venda de ingressos ou checkout próprios.
- Formulário simples de sugestão de evento e alternativa pelo WhatsApp. Formulário dedicado de palestra, sempre aberto, sem depender de evento previamente marcado. Priorizar a chamada “Sua palestra pode ser o nosso próximo evento.”, com benefício coletivo, redução de barreiras e CTA “Quero compartilhar minha ideia”. O texto é uma proposta editorial derivada do refinamento solicitado; não é aprovação automática de evento.
- Propostas são privadas, sem conta de visitante. Organizadores avaliam tema, formato, público e disponibilidade; podem contatar o proponente e criar rascunho de novo evento associado à proposta, ou aproveitar a ideia em evento existente, mediante acordo. Não publicar contato, submissão ou promessa de realização automaticamente.
- Categorias personalizáveis; duplicação de evento como novo rascunho, sem copiar datas, slug, inscrições ou resultados como se fossem da nova edição. Sem recorrência automática.
- Detalhe completo, compartilhamento iniciado pelo visitante e .ics; galeria, materiais e retrospectiva pós-evento quando disponíveis. Nenhuma automação de mensagens de WhatsApp.

O detalhamento técnico e editorial em [product.md](product.md) é proposta de implementação, não código entregue. A etapa 3 abaixo substitui referências anteriores a álbuns independentes.

## Etapa 3/6: galeria e memória

Aprovada pelo solicitante em 04/12/2026.

| Nº | Tema | Escolha aprovada |
| --- | --- | --- |
| 1 | Organização | C: Galeria cronológica única, sem álbuns |
| 2 | Conteúdo | B: Fotografias e vídeos hospedados externamente (vídeos exclusivamente externos; armazenamento das fotos a definir na etapa 6) |
| 3 | Envio de registros | B: Formulário público de envio e WhatsApp, com aprovação administrativa |
| 4 | Download | C: Disponibilizar download individual e álbum completo quando autorizado |
| 5 | Materiais das palestras | B: Arquivos PDF hospedados no site e links externos |
| 6 | Retrospectiva anual | C: Retrospectiva anual interativa com linha do tempo, estatísticas e mídias |
| 7 | Créditos | B: Créditos por álbum e por mídia, quando disponíveis |
| 8 | Visualização | B: Grade responsiva, ampliação de imagens e navegação pelo álbum |
| 9 | Compartilhamento | C: Gerar também cards personalizados para divulgação nas redes sociais |
| 10 | Retenção | A: Preservar o acervo histórico, respeitando direitos de imagem e pedidos de remoção |

### Conciliação das escolhas

A decisão 1 prevalece sobre a estrutura anterior de álbuns. A expressão “álbum” nas decisões 4, 7 e 8 é interpretada como agrupamento contextual de mídias de um evento, não como entidade, página ou taxonomia independente. Assim, a galeria principal continua cronológica e única; o evento pode oferecer sua seleção de fotos, crédito geral, navegação entre registros relacionados e download em lote das fotografias autorizadas. Registros informais podem existir sem evento vinculado, com data e créditos próprios. Não implementar CRUD de álbuns. Esta interpretação técnica está registrada para validação e pode ser ajustada se o solicitante preferir outro agrupamento.

A escolha de conteúdo é interpretada segundo as alternativas da etapa: fotos gerenciadas pelo site (provedor de armazenamento ainda pendente) e vídeos por URL externa, sem upload, transcodificação ou hospedagem de vídeo pelo projeto. PDFs de palestras são arquivos servidos pelo site; links externos também são aceitos.

### Implicações e aceite

- Galeria pública sem login, cronológica por data do registro, filtros por ano/evento/tipo, grade responsiva, paginação ou carregamento incremental, visualização ampliada acessível e navegação contextual.
- Envio por formulário público ou WhatsApp, sem conta, em fila privada de moderação. Fotografias e links externos de vídeo; validação, créditos, autorização de publicação e autorização de download independentes. Nenhum registro publicado automaticamente.
- Downloads individuais e pacote de fotos de um evento somente para registros publicados e autorizados para download. Não prometer impedir tecnicamente a cópia de imagens exibidas. Revogação/despublicação bloqueia novos downloads e invalida derivados/pacotes sob controle do site. Não baixar vídeos de terceiros.
- Materiais de palestra: PDF validado e publicado pelo site e links externos oficiais, com autoria/créditos e associação ao evento quando aplicável.
- Retrospectiva anual interativa com linha do tempo, estatísticas comprováveis e fotos/vídeos públicos; anos anteriores continuam acessíveis. Nunca inventar presença, membros, resultados ou números.
- Compartilhamento por link de evento/registro/retrospectiva e card visual personalizado com marca, conteúdo público e mídia licenciada para esse uso; sem publicação automática nas redes.
- Acervo histórico sem prazo fixo de expiração para conteúdo público legítimo. Direitos de imagem, remoções e retenção de dados privados, submissões rejeitadas e backups são tratados separadamente.

Detalhes de implementação, limites de arquivos, provedor, retenção de dados privados e papéis administrativos permanecem sujeitos às etapas 5 e 6.

## Etapa 4/6: projetos e ecossistema

Aprovada pelo solicitante em 04/12/2026.

| Nº | Tema | Escolha aprovada |
| --- | --- | --- |
| 1 | Projetos divulgados | A: Somente projetos oficiais do Criciúma Devs |
| 2 | Envio de novos projetos | B: Formulário público e WhatsApp, mediante aprovação |
| 3 | Integração GitHub | C: Exibir informações públicas dos repositórios, incluindo issues abertas para contribuição e atividade recente |
| 4 | Reconhecimento | B: Reconhecer contribuições técnicas e não técnicas |
| 5 | Empresas da região | B: Diretório gratuito de empresas regionais, mediante aprovação |
| 6 | Universidades e instituições | B: Divulgar instituições, cursos e iniciativas tecnológicas relevantes |
| 7 | Outras comunidades | B: Diretório de comunidades parceiras com links para participação |
| 8 | Biblioteca de conhecimento | B: Materiais de eventos, artigos, tutoriais e links recomendados |
| 9 | Colaboradores | B: Mantenedores e colaboradores autorizados, com links profissionais opcionais, sem cadastro de membros |
| 10 | Apoio a projetos e networking | B: Exibir necessidades de cada projeto e direcionar interessados ao WhatsApp ou GitHub |

### Implicações e aceite

- Catálogo público restrito a iniciativas oficialmente adotadas pelo Criciúma Devs, incluindo o site e o projeto independente de vagas. Projetos pessoais e de terceiros não são automaticamente publicáveis. Formulário público e WhatsApp são canais para sugerir ideias/projetos que a comunidade possa adotar; somente após avaliação, aceite de adoção e revisão editorial entram no catálogo. Esta é a interpretação operacional que concilia as escolhas 1 e 2; critérios e responsáveis serão definidos pelos mantenedores.
- Cada projeto oficial apresenta objetivo, status, tecnologias, repositórios, necessidades atuais de colaboração, informações públicas do GitHub, issues abertas úteis para contribuir e atividade recente. Cache, fonte e data de atualização, degradação segura em falhas; GitHub é a fonte original de issues, PRs e código. Não criar gestor de tarefas, publicação de issues, autenticação de membros ou replicação de dados privados. Vagas permanece apenas em construção com links para backend/frontend, sem operação de vagas.
- Reconhecer contribuições técnicas (código, revisão, infraestrutura etc.) e não técnicas (eventos, palestras, fotografia, conteúdo, organização etc.), com atribuição/autorização, sem pontos, ranking ou perfil cadastrado por visitante.
- Diretório gratuito de empresas de tecnologia do Sul de SC, com aprovação editorial, critérios transparentes e dados públicos institucionais. Divulgação não implica patrocínio, endosso ou parceria. Universidades, cursos e iniciativas relevantes e comunidades parceiras com links oficiais; não criar marketplace ou catálogo exaustivo de cursos.
- Biblioteca curada de materiais de eventos (PDFs e links), artigos, tutoriais e recomendações, com autoria, fonte, categorias e vínculo de evento quando aplicável. Não criar plataforma de publicação aberta ou contas de autores/membros. Páginas públicas para navegar e descobrir recursos.
- Apresentar mantenedores e colaboradores autorizados, com nome público, contribuições, avatar autorizado e links profissionais opcionais, sem diretório geral de membros ou cadastro público. Solicitações de atualização/remoção por canal oficial.
- Projetos exibem como e onde ajudar, com CTAs claros para issues/repositórios ou WhatsApp. O formulário de propostas serve para novas iniciativas; não criar sistema paralelo de recrutamento de colaboradores.

Os detalhes de aprovação e permissões são especificados na etapa 5; integração, cache e infraestrutura permanecem sujeitos à etapa 6.

## Etapa 5/6: administração e governança

Aprovada pelo solicitante em 04/12/2026. A possibilidade de perfis de participantes e login Google foi discutida, mas explicitamente retirada do escopo atual na mesma data. Prevalecem acesso público sem cadastro de membros e autenticação exclusivamente administrativa pelo GitHub.

| Nº | Tema | Escolha aprovada |
| --- | --- | --- |
| 1 | Painel administrativo | B: Completo, com dashboard, gerenciamento de conteúdo e central de aprovações |
| 2 | Autenticação administrativa | B: Exclusivamente login pelo GitHub. Uma conta pode pedir acesso pelo login. A sessão administrativa exige autorização por ID estável. |
| 3 | Permissões | B: Administrador, organizador e editor, com permissões predefinidas |
| 4 | Aprovação | B: Publicação direta por usuários autorizados; demais conteúdos passam por revisão |
| 5 | Central de solicitações | C: Central unificada com atribuição de responsáveis, prioridades e comentários internos |
| 6 | Configurações | B: Links, contatos, textos, parceiros e configurações funcionais editáveis no painel |
| 7 | Patrocinadores e apoiadores | B: Exibir apoiadores institucionais e patrocinadores, sem publicidade invasiva |
| 8 | Código de conduta | C: Código de conduta público, com formulário privado para denúncias e acompanhamento administrativo |
| 9 | Retenção | C: Prazos configuráveis por categoria de dados, com política de retenção e exclusão |
| 10 | Histórico | C: Histórico completo com versionamento e restauração de conteúdos |
| 11 | Indicadores | B: Acessos, páginas populares, cliques no WhatsApp, eventos, projetos e solicitações |
| 12 | Notificações | B: Notificações no painel e por e-mail para novas solicitações |

### Escopo de identidade confirmado

Não implementar conta/perfil de participante, diretório de membros, painel de usuário, login Google, cadastro público, vinculação de contas ou integração de identidade com vagas. A página editorial de mantenedores e colaboradores autorizados da etapa 4 permanece: reconhecimento editorial não equivale a cadastro de membro. A eventual ideia de perfis e vinculação com vagas é item futuro não aprovado para execução; requer nova decisão explícita, revisão de privacidade e contrato entre projetos independentes. A página /vagas continua apenas “Em construção”, com links para os repositórios originais.

### Implicações e aceite

- GitHub OAuth somente na administração. A lista de pedidos pendentes é visível apenas a administradores. Uma sessão requer autorização ativa pelo identificador estável do GitHub. Revogação de sessões e autorização sempre no servidor.
- Dashboard/CMS de todos os conteúdos aprovados nas etapas 1 a 4; publicação direta somente quando o papel permitir; submissões públicas sempre moderadas. Central unificada de solicitações e aprovações, com categorias, responsável, prioridade, status, comentários internos, histórico e vínculo a conteúdo originado. Denúncias e privacidade têm visibilidade restrita, inclusive nas contagens, notificações, buscas e exportações.
- Configurações funcionais e editoriais pelo painel; segredos, bootstrap, infraestrutura e identidade visual fora do CMS. Apoiadores e patrocinadores identificados, sem cobrança por inclusão no diretório, anúncios invasivos ou gestão comercial de contratos.
- Código de conduta público para comunidade, projetos e eventos; formulário de denúncia privado sem cadastro, acompanhamento administrativo, proteção do denunciante e tratamento de conflitos de interesse. Revisão do texto e indicação de responsáveis antes de lançamento.
- Retenção configurável por categoria, rotina de exclusão/anonimização, exceções justificadas e registro de execução. Preservar acervo público legítimo, sem estender retenção indefinida a contatos, denúncias, quarentena, analytics ou backups. Versionamento e restauração como nova revisão, sem republicar dados removidos ou mídias com autorização revogada.
- Indicadores de acessos, páginas, cliques para WhatsApp, eventos, projetos e solicitações. Cliques não medem ingresso no grupo, presença ou candidatura. Notificações no painel e e-mail para novas solicitações, com informação mínima, link protegido, destinatários autorizados e tratamento de falha. Sem automação de WhatsApp.

A matriz de papéis, estados, sugestões de prazos operacionais e detalhes de arquitetura dos documentos de produto, governança e arquitetura são propostas de implementação, não decisões adicionais implicitamente aprovadas. Infraestrutura, e-mail e cadência de tarefas serão detalhados na etapa 6. Nenhum código novo foi entregue.

### Refinamento de 06/12/2026

Uma conta do GitHub pode se identificar para pedir acesso em `/admin/login`. Uma pessoa administradora revisa o pedido em **Acessos** e escolhe um dos três papéis fixos. A pessoa aprovada entra novamente com a mesma conta.

## Etapa 6/6: infraestrutura e implementação

Aprovada pelo solicitante em 04/12/2026.

| Nº | Tema | Escolha aprovada |
| --- | --- | --- |
| 1 | Stack | A: Preservar Go, templ, HTMX e SQLite |
| 2 | Armazenamento | C: Configurável, com suporte local e S3/R2 |
| 3 | Hospedagem | B: Docker com gerenciamento pelo Coolify |
| 4 | Analytics | A: Preservar e aprimorar o sistema próprio existente |
| 5 | E-mail | A: SMTP configurável no painel, com credenciais protegidas |
| 6 | GitHub público | A: Atualização diária |
| 7 | Backups | C: Backup diário automatizado, cópia externa e testes periódicos de restauração |
| 8 | SEO/GEO | B: SEO técnico, dados estruturados, posicionamento regional e otimização para mecanismos de respostas por IA |
| 9 | Upload | C: Limites configuráveis pelo administrador, com padrões seguros e proteção de recursos |
| 10 | Licença | A: Preservar MIT |
| 11 | Qualidade e CI/CD | A: Manter somente as verificações existentes |
| 12 | Implementação | B: Progressivamente por módulos, com testes e validação a cada entrega |
| 13 | Homologação | C: Testes automatizados, validação técnica, UX mobile/desktop, testes manuais de fluxos críticos e homologação com membros antes da publicação |
| 14 | Agentes | B: Orquestrador, agentes especializados por módulo, tarefas pequenas e revisão antes de integrar |

### Implicações e aceite

- Preservar monólito Go, templ, HTMX, SQLite e licença MIT; não substituir stack, banco, licença ou reescrever o projeto.
- Dois backends de armazenamento implementados e testados: local persistente e S3 compatível (inclusive R2). Configurar backend e conexões com segurança, sem presumir credenciais, conta ou contratação. Fotos e PDFs sob controle do site; vídeos apenas externos. Troca de backend não pode abandonar arquivos existentes: migração explícita, verificação, recuperação e rollback.
- Implantação por Docker/Coolify, com volumes persistentes, HTTPS, health check e procedimento de upgrade/rollback. Não contratar serviços nem publicar produção sem aprovação. SQLite exige operação com um escritor/instância conforme arquitetura e recuperação consistente.
- SMTP configurável pelo administrador: host, porta, remetente, TLS, autenticação e teste controlado. Esta decisão é exceção explícita à regra anterior que mantinha SMTP exclusivamente na infraestrutura: senha protegida, cifrada em repouso por chave de bootstrap fora do banco; nunca devolvida em claro, versionada, registrada ou exportada em logs. Segredos OAuth e chave de cifragem continuam fora do CMS. A outbox mantém solicitação quando envio falhar.
- Consultar dados públicos GitHub uma vez por dia, com cache persistente, timestamp, retry limitado em falha e último snapshot válido. Sem webhooks, atualização horária ou ação de escrita.
- Aprimorar analytics existentes, preservando dados válidos e distinguindo pageview/sessão/clique de ingresso real no grupo; minimização, retenção configurável, antispam e dashboard agregado.
- Backups diários consistentes do SQLite, mídias/manifesto, revisões e configurações necessárias, com cópia externa protegida; testar restauração periodicamente em ambiente isolado, inclusive chaves/segredos por procedimento separado e aplicação de exclusões. Destino externo, janela, prazo e periodicidade exata dos testes são parâmetros operacionais a aprovar; não fingir backup/restore executado.
- Limites de upload configuráveis para fotos/PDFs, com valores iniciais e tetos técnicos seguros, limites totais, concorrência, validação, quarentena e processamento de imagens. Nunca aceitar upload de vídeo. Ajuste administrativo não elimina proteção de recursos.
- SEO/GEO: páginas SSR, URL estável, metadata, sitemap, robots, schema.org apropriado e factual, conteúdo claro sobre a comunidade e região, fontes e autoria; não prometer ranking, citação ou inclusão por IA, nem criar páginas regionais fictícias.
- Qualidade: manter make check (fmt, vet, testes Go, build), teste JS existente via node --test assets/js/analytics.test.js, templ generate quando alterar templates, Docker build pertinente e workflow existente. A escolha A substitui propostas anteriores de novos hooks, linters, format-check, ferramentas de CI/CD ou migração de runner. Não criar/remover/habilitar/disparar workflows manualmente nem configurar outro CI como parte desta evolução. Novos testes de funcionalidades são obrigatórios dentro das ferramentas existentes; não significa limitar a cobertura ao código antigo. Avaliar execução/custos do workflow existente com mantenedores antes de abrir PR ou integrar.
- Orquestrar entrega incremental com pequenos lotes, contratos comuns, migrações coordenadas, testes e revisão antes de integração. Homologação técnica e de UX em mobile e desktop, fluxos críticos manuais e piloto com membros antes de publicar. Sem cadastro de membros: homologação é participação voluntária externa, não novo módulo.
- Nenhuma nova decisão reabre perfis de participantes, login Google, integração de identidade/vagas, presença/check-in, chat/fórum ou álbuns independentes.

Consulte [arquitetura](architecture.md), [operação](operations.md), [roadmap](roadmap.md) e [guia de implementação](implementation.md). Valores iniciais de limites, política de retenção, periodicidade de restauração e detalhes de operação são propostas a confirmar, não aprovações implícitas.

## Revisão visual e autorização de implementação (05/12/2026)

- Conceito visual aprovado em conversa: interface mais leve, editorial, divertida, com formas mais quadradas, elementos técnicos discretos e animações leves. A referência visual não será adicionada ao GitHub. Especificação textual: [visual-direction.md](visual-direction.md).
- Revisão da escolha 7 da etapa 1: tema escuro é padrão, tema claro/branco é opcional e selecionável sem cadastro, com preferência persistida. Aplicar aos layouts públicos e administrativos; manter contraste e identidade.
- Iniciar a implementação real na branch feat/community-platform, mantendo a branch documental intacta para o PR #20 e a main intacta. Nenhuma publicação ou abertura de PR de implementação foi autorizada ainda. As demais escolhas continuam válidas.

## Acompanhamento das etapas

| Etapa | Tema | Status |
| --- | --- | --- |
| 1 | Identidade e experiência | Aprovada |
| 2 | Eventos e participação | Aprovada |
| 3 | Galeria e memória | Aprovada |
| 4 | Projetos e ecossistema | Aprovada |
| 5 | Administração e governança | Aprovada |
| 6 | Infraestrutura e implementação | Aprovada |

Planejamento de produto: 6 de 6 etapas aprovadas (68 escolhas registradas). Isso não equivale a aprovação de publicação ou implementação concluída. Parâmetros operacionais e textos de políticas ainda dependem de confirmação dos responsáveis. Não implementar cadastro de membros nem vagas locais. A decisão mais recente prevalece quando especificações históricas divergem.
