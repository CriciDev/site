# Produto: Criciúma Devs, extensão digital da comunidade

Elaborado em 04/12/2026. Atualizado em 05/12/2026. Status: diretrizes de produto confirmadas e funcionalidades complementares propostas, não implementadas. As seis etapas de planejamento estão aprovadas; consulte [registro de decisões](decisions.md). Consulte [diagnóstico](audit-2026-12-04.md) e [marca](../marca.md).

## Direção confirmada

O WhatsApp é a casa da comunidade: conversa, networking cotidiano, divulgação, interação, ajuda e troca de ideias acontecem lá. O site é sua porta de entrada pública, agenda, acervo e vitrine. Deve funcionar sem cadastro para o visitante. Não concorrer com o grupo, duplicar discussões, criar rede social, chat, fórum, mensagens privadas, copiar membros ou importar conversas. A comunidade é aberta a quem estuda, trabalha ou se interessa por tecnologia em todo o Sul de Santa Catarina, tendo Criciúma como referência. Inclui todos os profissionais, estudantes e interessados em tecnologia, não só desenvolvedores.

Vagas são responsabilidade de projeto independente. A página /vagas apenas mostra que está em construção e convida a contribuir com CriciDev/vagas-backend e CriciDev/vagas-frontend. Não cadastrar, importar, listar, moderar, aplicar, receber currículos, consultar APIs nem replicar dados de vagas neste projeto. Quando o serviço separado for lançado, trocar a página por um link/encaminhamento aprovado, sem integração presumida.

Preservar o posicionamento “Código, gente e Criciúma.”, a marca escura com amarelo e azul, cultura open source, tom informal e acolhedor. Pessoas e encontros reais em vez de marketing corporativo. Visitante não precisa de GitHub para participar do WhatsApp ou consultar informações.

## Identidade e experiência aprovadas (etapa 1)

Preservar a identidade atual e aprimorar o design: tema escuro por padrão e claro/branco opcional persistido, interface em português brasileiro, moderna, interativa e com personalidade dev; animações sutis e acessíveis. Site totalmente público, sem cadastro de membros, inclusive opcional. Páginas independentes com menu principal consistente e home dinâmica com próximos eventos, fotos, projetos e novidades editoriais. Mobile-first com adaptação a computadores. A autenticação administrativa permanece separada do acesso público e é exclusiva pelo GitHub autorizado. Perfis de participantes, contas públicas, login Google e integração de identidade com vagas foram explicitamente excluídos do escopo atual na etapa 5. A decisão é detalhada em [decisions.md](decisions.md).

## Direção visual aprovada

Aplicar [visual-direction.md](visual-direction.md): composição editorial leve, mais quadrada, fotos autênticas quando disponíveis, agenda em lista, elementos de terminal discretos, microinterações acessíveis, dark padrão e white mode opcional sem conta. Usar a marca original; não adicionar mockups ao repositório. A aprovação visual autoriza implementar os módulos reais, não publicar.

## Jornadas

| Pessoa | Jornada e resultado |
| --- | --- |
| Visitante/iniciante | Home → entender o propósito → entrar no WhatsApp pelo link oficial |
| Membro | Evento → verificar data/local → inscrição externa ou grupo → adicionar ao calendário |
| Participante de evento | Galeria cronológica → ampliar registro ou filtrar por evento → fotos/materiais → compartilhar, baixar quando autorizado ou pedir remoção |
| Colaborador | Projetos oficiais → identificar necessidades e issues → GitHub ou WhatsApp |
| Proponente de projeto | Formulário ou WhatsApp → avaliação privada de adoção → eventual projeto oficial |
| Visitante do ecossistema | Diretório regional → descobrir empresa/instituição/comunidade → acessar canal oficial |
| Pessoa aprendendo | Conhecimento → encontrar material, artigo ou tutorial → ler/baixar PDF autorizado ou acessar fonte |
| Pessoa procurando emprego | Vagas → mensagem honesta “Em construção” → repositórios para contribuição |
| Palestrante/apoiador | Evento/apoio → propor tema, espaço, parceria ou palestra por canal oficial |
| Organizador | Admin → preparar, revisar, publicar e atualizar conteúdo sem alterar código |

## Mapa de páginas proposto

Menu principal enxuto: Eventos, Galeria, Projetos, Vagas, Sobre; CTA amarelo “Entrar no WhatsApp”. Em telas pequenas usar menu acessível, com CTA facilmente encontrado. Links de apoio, contato, materiais e conduta também no rodapé. Preservar âncoras antigas durante transição quando possível.

| Rota | Finalidade |
| --- | --- |
| / | Home viva: próxima atividade, CTA WhatsApp, últimos encontros, projetos e apoio |
| /eventos | Lista e calendário mensal, filtros por categoria, próximos eventos e histórico completo |
| /eventos/{slug} | Programação, palestrantes, localização, inscrição externa, compartilhamento, .ics, galeria, materiais e retrospectiva |
| /eventos/sugerir | Formulário de sugestão de evento e opção WhatsApp |
| /eventos/palestrar | Chamada permanente e formulário de ideias de palestra que possam originar eventos |
| /galeria | Linha do tempo única de fotos e vídeos externos; filtros por ano, evento e tipo |
| /galeria/midia/{id} | Registro público compartilhável, legenda, créditos, visualização e download quando autorizado |
| /galeria/enviar | Formulário público de fotos e links de vídeos, com moderação |
| /retrospectiva/{ano} | Linha do tempo anual interativa, estatísticas comprovadas e mídias |
| /projetos | Catálogo exclusivo de projetos oficiais, tecnologias, status, issues e atividade pública |
| /projetos/{slug} | Detalhe, repositórios, necessidades e CTAs WhatsApp/GitHub |
| /projetos/sugerir | Proposta pública de nova iniciativa para avaliação privada de adoção |
| /vagas | Página em construção; links de contribuição do projeto independente |
| /sobre | Propósito, história, como participar, mantenedores e contribuidores |
| /apoie | Espaços, palestrantes, parceiros, apoio e contato |
| /contato | Canais oficiais e sugestões |
| /conduta e /privacidade | Código de conduta e política de privacidade/retenção públicos, após revisão |
| /conduta/denunciar | Formulário privado de denúncia, sem conta pública |
| /privacidade/solicitar | Canal privado de exercício de direitos e remoção (rota proposta) |
| /admin | Dashboard e CMS, exclusivamente GitHub OAuth autorizado |
| /admin/solicitacoes | Central unificada com atribuição, prioridades, comentários e visibilidade por permissão |
| /admin/aprovacoes | Revisão editorial e publicação conforme autorização |
| /conhecimento | Biblioteca curada: materiais de eventos, artigos, tutoriais, PDFs e links |
| /ecossistema | Diretório regional gratuito e curado: empresas, instituições, cursos, iniciativas e comunidades parceiras |
| /colaboradores | Mantenedores e colaboradores autorizados, contribuições e links opcionais |

## Escopo funcional inicial

### Home

Hero editorial conforme direção visual, fotografia/carrossel somente com registros autênticos e alternativa tipográfica quando não houver fotos; faixa de terminal leve, agenda em lista, novidades reais e atualizáveis, CTA primário para WhatsApp (não formulário de cadastro), secundário para eventos. Mostrar próximo evento com data e local; últimos registros da galeria; projetos em destaque; como ajudar; seção de parceiros somente quando reais e aprovados. Se não houver evento, mostrar “Nenhum encontro marcado ainda. Tem ideia de tema? Compartilhe no grupo.” Se não houver fotos, usar o estado vazio da marca “A galeria ainda está compilando”, sem fotos fictícias. Nenhum contador de membros sem fonte e autorização. Não usar WhatsApp como condição para ler páginas públicas.

### Eventos (etapa 2 aprovada)

**Escopo editorial:** eventos oficiais do Criciúma Devs e de comunidades parceiras identificadas. Categorias personalizáveis pelos organizadores, inicialmente meetup, palestra, workshop, hackathon, grupo de estudo e encontro informal. Formatos presencial, online e híbrido são independentes das categorias.

**Agenda:** lista cronológica e calendário mensal navegável; filtros por categoria e próximos/realizados. Datas no fuso America/Sao_Paulo, estados vazios e avisos claros de alterações/cancelamento. Preservar todos os eventos realizados, mesmo sem registros de mídia, com URLs estáveis e vínculo com materiais, respeitando remoções justificadas.

**Detalhe:** título, slug, resumo, descrição, categoria, formato, início/fim, localização ou link online, acessibilidade, organizador, indicação de evento próprio/parceiro, programação, palestrantes autorizados, capa, estado, gratuidade ou condição de evento pago, preço quando informado, link oficial de inscrição (WhatsApp/plataforma externa), compartilhamento e .ics para calendário pessoal. Após realização, galeria vinculada, materiais e retrospectiva quando disponíveis. Não inventar dados.

**Participação:** inscrição via WhatsApp ou plataforma externa; pagamentos exclusivamente externos. Sem inscrição interna, RSVP, confirmação de presença, check-in, lista de espera/presença, emissão de ingressos ou checkout. Sem cadastro de visitante. Compartilhamento iniciado pelo usuário, sem automação de mensagens.

**Sugestões de eventos:** formulário simples público e alternativa pelo WhatsApp. Campos mínimos propostos: nome, um contato, tema e descrição; formato/época opcionais. Encaminhar privadamente aos organizadores; confirmar recebimento sem prometer publicação.

**Palestras como origem de eventos:** manter chamada permanente na home, agenda e página dedicada, sem exigir evento previamente cadastrado. Uma pessoa pode sugerir tema, experiência prática, projeto, demonstração, oficina ou aprendizado; a comunidade pode organizar um encontro a partir da proposta, combinar propostas em uma programação ou aproveitar a ideia em evento existente, após contato e alinhamento. Não exigir experiência anterior nem apresentação pronta.

Texto editorial proposto:

> **Sua palestra pode ser o nosso próximo evento.**
>
> Você aprendeu algo interessante, resolveu um problema complicado ou está construindo um projeto que merece ser compartilhado?
>
> Transforme sua experiência em conhecimento para toda a comunidade.
>
> Não precisa ser especialista, ter experiência com palestras ou chegar com uma apresentação pronta. Tudo começa com uma ideia.
>
> **Quero compartilhar minha ideia**
>
> Envie sua proposta. Vamos avaliar juntos como transformá-la em um encontro.

CTA leva ao formulário dedicado /eventos/palestrar. Benefício coletivo antes do pedido, linguagem ativa e direta, redução de objeções, pertencimento e CTA único; inspiração AIDA sem promessas, urgência fictícia ou pressão. Referências de escrita para interfaces: [GOV.UK: estrutura de conteúdo](https://guidance.publishing.service.gov.uk/writing-to-gov-uk-standards/writing-guidelines/clear-structure/), [GOV.UK: tom](https://guidance.publishing.service.gov.uk/writing-to-gov-uk-standards/tone-of-voice/right-tone/), [ONS: linguagem clara e CTAs](https://service-manual.ons.gov.uk/content/writing-for-users/plain-language).

Campos mínimos propostos: nome, um contato privado (email ou WhatsApp), título/tema provisório e breve descrição do que pretende compartilhar. Experiência, público, formato, duração, disponibilidade e links opcionais; não exigir slides, currículo ou GitHub. CTA final “Enviar minha ideia”. Aviso de privacidade, validação, antispam, confirmação de recebimento. Sugestão de microcopy de sucesso: “Ideia recebida! Vamos analisar sua proposta e entrar em contato se pudermos organizar um encontro juntos.” Não prometer prazo, evento ou aprovação.

Fluxo proposto: recebida → em avaliação → alinhamento com proponente → aprovada para planejamento ou encerrada. Organizadores podem criar evento em rascunho vinculado à proposta, combinar propostas ou associar a um evento existente. Publicação exige revisão e confirmação das informações, inclusive autorização de nome/imagem do palestrante. Proposta e contatos nunca são públicos. Não há candidatura obrigatória a evento existente. Gestão de permissões e operação administrativa seguem a etapa 5 e a matriz proposta em governance.md.

**Administração:** rascunho → publicado → realizado/cancelado; duplicar evento como novo rascunho com nova identidade e confirmação de data, local e programação; não copiar resultados, registros de presença ou galeria como se pertencessem à nova edição. Sem geração automática de recorrências. Categorias desativadas permanecem no histórico. Registrar alterações de estado e manter acesso público apenas a eventos publicados ou históricos.

### Galeria e memória (etapa 3 aprovada)

**Organização:** uma galeria pública cronológica única, sem álbuns independentes. Ordenação pela data do registro (mais recente primeiro), com filtros por ano, evento e tipo; registros informais podem não ter vínculo com evento. O evento mostra os registros associados, como agrupamento contextual. As referências a “álbum” na escolha de download, créditos e navegação significam esse agrupamento de evento, não um novo módulo de álbuns. Não exigir criar álbum para publicar mídia.

**Mídias:** fotografias gerenciadas e publicadas pelo site; armazenamento configurável local persistente ou S3/R2 (etapa 6). Vídeos exclusivamente por links externos autorizados; não hospedar nem transcodificar arquivos de vídeo. Exibir título, miniatura ou alternativa segura, descrição, data, créditos e origem; sem autoplay. Se o vídeo externo deixar de estar disponível, mostrar estado apropriado e permitir revisão administrativa. Não importar conteúdo do WhatsApp automaticamente.

**Envio de registros:** formulário público /galeria/enviar e envio pelo WhatsApp. Campos propostos: nome e um contato privado, foto(s) ou URL externa de vídeo, data/contexto, evento opcional, legenda, crédito e declarações de direitos/autorizações. Sem cadastro de membro. Explicitar que autorização de publicação não equivale a autorização de download ou uso promocional. O envio não garante publicação; registrar recebimento e enviar à fila privada. Organizador pode inserir no mesmo fluxo os registros recebidos pelo WhatsApp, com atribuição. Revisar, corrigir metadata, aprovar/rejeitar, publicar/despublicar, remover e preservar trilha administrativa; nunca publicar nome/contato privado por padrão. Limites de arquivos configuráveis pelo administrador, com padrões e tetos técnicos seguros (etapa 6); retenção por categoria é configurável conforme etapa 5, com valores iniciais ainda sujeitos à revisão.

**Visualização:** grade responsiva, carregamento incremental, dimensões e miniaturas otimizadas, ampliação de foto com teclado, foco, Escape e navegação anterior/próxima no contexto atual (galeria filtrada ou evento). Alternativa sem JS por página individual. Links permanentes de mídia, descrição e alt; créditos gerais do evento e por mídia quando disponíveis. Botão para ver outras fotos do evento, quando vinculadas.

**Download:** disponibilizar foto individual e lote de fotos de evento quando autorizado. O agrupamento pode ser apresentado como “Baixar fotos do evento”, sem criar álbum. Incluir somente fotos publicadas com permissão explícita de download, identificando quando o lote é parcial; preservar créditos e não expor originais brutos/metadados privados. Pacote (por exemplo ZIP) gerado com limites e controle de acesso ao conjunto autorizado; sem vídeos de terceiros. Restringir os mecanismos oferecidos de download, sem alegar impedir toda cópia de imagem pública. Revogação/despublicação deve impedir novos downloads e invalidar links/cache/pacotes sob controle do site.

**Materiais de palestras:** PDFs validados e servidos pelo site, ou links externos (slides, repositórios, artigos, vídeos). Título, autoria, descrição, vínculo opcional a evento/programação, licença/autorização e publicação editorial. Apresentar na página de evento e no acervo de conhecimento, quando implementado. Não exigir outros formatos de arquivo. Retirar material em caso de remoção válida.

**Retrospectivas anuais:** página /retrospectiva/{ano} com linha do tempo interativa de encontros e marcos, mídias públicas, materiais e indicadores verificáveis (eventos realizados, registros publicados, palestras cadastradas, projetos efetivamente divulgados quando houver fonte). Navegar entre anos, filtrar/explorar, manter acessível sem animações obrigatórias. Sem dados fictícios de presença ou adesão; informar metodologia, período e fonte de cada número, tratar anos vazios com honestidade. Retrospectivas não substituem o histórico de eventos e devem respeitar alterações/remoções das fontes.

**Compartilhamento:** link estável por mídia, evento e retrospectiva, botão de compartilhar no WhatsApp ou copiar link, metadados OG e card visual personalizado gerado a partir da marca e dos dados públicos aprovados. Sugestão de formato: card horizontal para prévia de links e opção de baixar card para redes; proporções finais a validar. Incluir título, data/crédito quando aplicável e identidade visual. Usar somente fotos com autorização para uso em cards; alternativa tipográfica quando não houver imagem autorizada. Não gerar card contendo submissões privadas, contatos ou dados de terceiros sem autorização, nem publicar automaticamente em redes sociais.

**Retenção:** preservar o acervo histórico público legítimo sem prazo fixo, respeitando direitos de imagem, solicitações de remoção, direitos autorais e necessidade de privacidade. Não equiparar preservação histórica a retenção indefinida de dados de contato, submissões rejeitadas, mídia privada ou backups. Remoção abrange miniaturas, cards e pacotes gerados sob controle do site; explicar limites de cópias já compartilhadas ou serviços externos.


### Projetos e ecossistema (etapa 4 aprovada)

**Projetos oficiais:** catálogo restrito às iniciativas oficialmente adotadas pelo Criciúma Devs. Incluir o próprio site e o projeto independente de vagas, sem integrar gestão de vagas. Não publicar portfólios, projetos pessoais, comerciais ou de instituições parceiras só porque foram enviados. Para cada iniciativa: título, slug, resumo, objetivos, situação (ideia oficial, em construção, ativo, arquivado), tecnologias, repositórios oficiais, mantenedores autorizados, necessidades de contribuição, formas de colaborar, material e links relevantes. GitHub e WhatsApp são os ambientes de colaboração.

**Propor novos projetos:** formulário público /projetos/sugerir e alternativa pelo WhatsApp. O visitante não precisa criar conta. Campos mínimos propostos: nome, um contato privado, título/tema, problema ou oportunidade, descrição/objetivo coletivo e links opcionais. Avaliar pertinência à comunidade, viabilidade, abertura à colaboração, autoria/direitos, disponibilidade de responsáveis e adoção oficial. Proposta não é publicação; contato e submissão ficam privados. Após aceite e revisão editorial, criar projeto oficial em rascunho e vincular repositórios confirmados, se existirem. Rejeitar, arquivar ou encaminhar ideias fora do escopo sem expor dados pessoais. Critérios finais de adoção serão definidos pelos mantenedores.

Copy editorial sugerida:

> **Sua ideia pode virar um projeto da comunidade.**
>
> Tem um problema que podemos resolver juntos ou uma iniciativa que pode fortalecer o ecossistema dev da região? Compartilhe sua ideia. Vamos avaliar como ela pode se tornar um projeto oficial do Criciúma Devs.
>
> **Propor um projeto**

**GitHub:** para os repositórios públicos oficialmente vinculados, exibir nome, descrição, tecnologias/linguagens, stars e contribuidores conforme fonte, issues abertas úteis para colaboração (por exemplo good first issue, help wanted ou seleção editorial), e atividade recente pública relevante. Excluir issues de PRs da listagem de issues, distinguir tipos de atividade, mostrar link direto e data/fonte da atualização. Se nenhum repositório ou issue disponível, mostrar estado honesto e CTA ao grupo. Dados consultados somente em leitura, com cache persistente e atualização diária, sem exigir login do visitante; preservar dados válidos durante falhas e indicar desatualização. Não expor tokens, repositórios privados ou dados pessoais desnecessários, não replicar discussões, não criar issues nem executar ações em repositórios. O GitHub é a fonte original. Não computar ranking de pessoas com métricas técnicas.

**Como ajudar:** exibir necessidades reais (código, testes, design, conteúdo, documentação, organização etc.) e direcionar cada interessado para o canal oficial WhatsApp ou GitHub, sem candidaturas internas, chat ou matching. Mostrar responsáveis e links somente com autorização. O formulário de proposta não é sistema de contratação, de vagas ou inscrição em tarefas.

### Ecossistema regional (etapa 4 aprovada)

Página /ecossistema com três diretórios/seções curados, filtros simples por categoria e cidade quando úteis:

- **Empresas:** diretório gratuito de empresas de tecnologia do Sul de Santa Catarina, mediante aprovação administrativa. Informações públicas institucionais: nome, cidade, segmento, breve descrição, site e logo autorizado quando disponível. Sem cobrança por inclusão, anúncio de vagas local, cadastro autônomo de empresas, avaliações ou ranking. Critérios regionais/tecnológicos e política de atualização transparentes. Entrada, alteração ou retirada via canal oficial e aprovação. Distinguir empresas listadas de apoiadores e parceiros efetivos.
- **Universidades e instituições:** instituições, cursos, programas, laboratórios e iniciativas relevantes à formação e inovação tecnológica da região; breve descrição, cidade, categoria, link oficial e data da última revisão. Curadoria, não catálogo exaustivo ou plataforma de matrícula. Não prometer reconhecimento, disponibilidade ou vaga em curso sem fonte.
- **Comunidades parceiras:** nome, área de atuação, região, descrição, canais oficiais e links para participar; parceria confirmada e links autorizados pelos responsáveis. Não importar membros, conversas ou listas de contatos. Eventos dessas comunidades podem aparecer na agenda, conforme etapa 2.

Todos os registros precisam ser verificados e aprovados antes de publicação. Espaços de inovação podem ser incluídos como instituições relevantes, conforme curadoria. Não inferir patrocínio nem representar divulgação como endosso. Ordenação clara e não paga; contatos públicos institucionais, sem telefones pessoais.

### Conhecimento (etapa 4 aprovada)

Página /conhecimento com acervo curado de PDFs e links de palestras/eventos, artigos, tutoriais, guias e recomendações. Buscar/filtrar por tema ou tipo, exibir título, resumo, autoria/créditos, fonte, licença/autorização quando necessário, data, vínculo de evento/programação e links. Materiais PDF hospedados pelo site conforme etapa 3; conteúdos externos direcionam à origem. Artigos e tutoriais podem ser apresentados editorialmente ou vinculados à fonte, sem plataforma de autopublicação de membros ou contas de autores. Não copiar textos integrais de terceiros sem direito. Organizadores podem revisar, categorizar, publicar, atualizar, corrigir link quebrado ou retirar materiais. Estados vazios e fontes indisponíveis claros.

### Colaboradores (etapa 4 aprovada)

Apresentar mantenedores e colaboradores técnicos e não técnicos autorizados, por exemplo desenvolvedores, revisores, designers, organizadores, palestrantes, fotógrafos, autores e voluntários. Nome público, breve descrição da contribuição, avatar e links profissionais opcionais com autorização, vínculos com projetos/eventos quando apropriado. Reconhecimento editorial, sem ranking, pontuação, gamificação ou perfil autogerenciado. Não importar automaticamente listas de membros do WhatsApp nem equiparar contribuidores públicos do GitHub a membros autorizados do site. Solicitações de correção e remoção por canal oficial.


### Vagas: texto obrigatório

URL proposta: /vagas. Título: **Vagas | Em construção**.

> Estamos construindo uma plataforma de vagas para conectar talentos e oportunidades na comunidade. Quer ajudar a tirar o projeto do papel? Contribua com os repositórios no GitHub.

- [Contribuir no backend](https://github.com/CriciDev/vagas-backend)
- [Contribuir no frontend](https://github.com/CriciDev/vagas-frontend)
- CTA secundário: Entrar no WhatsApp (link oficial configurado).

Exibir links em destaque, sem formulário, busca, lista vazia de vagas, cadastro de empresas, currículos ou botão de candidatura. Não prometer prazo de lançamento. Manter a página acessível e compartilhável. O projeto de vagas não faz parte da arquitetura deste site.

### Apoio, sobre e contato

História e propósito; instruções de entrada no grupo; código de conduta; mantenedores e colaboradores autorizados; espaços para encontros; palestrantes e voluntários; empresas/instituições que apoiam; canais oficiais centralizados. Apoiadores institucionais e patrocinadores são exibidos de forma transparente, com tipo de apoio, período quando pertinente, logotipos e links autorizados; não confundir listagem gratuita, parceria, patrocínio ou endosso. Sem publicidade invasiva, cobrança pela inclusão no diretório, gestão de cotas ou checkout de patrocínio. Links de WhatsApp e e-mail devem ser confirmados antes de publicar. Formulário de sugestão opcional, com limite de abuso e confirmação explícita.

### Administração e governança (etapa 5 aprovada)

**Painel:** dashboard responsivo em pt-BR, dark padrão e tema claro opcional, gestão de eventos/categorias/programação/palestras, galeria e moderação, projetos/repositórios, empresas, instituições, comunidades parceiras, biblioteca, colaboradores editoriais, retrospectivas, apoiadores, páginas/textos, configurações, usuários administrativos, aprovações, histórico e analytics. A central de solicitações é o ponto de entrada do trabalho cotidiano. Sem editor visual genérico ou cadastro público.

**Acesso:** exclusivamente login GitHub por responsáveis previamente autorizados. Identidade do GitHub validada por ID estável, não somente nome de usuário/e-mail. Administrador, organizador e editor são os três papéis predefinidos; matriz operacional proposta em governance.md. Conta não autorizada não entra no painel nem gera cadastro automaticamente. Autorização por ação no servidor, não por ocultação visual. Somente administradores podem gerenciar papéis e configurações críticas. Revogar acesso e sessões ao desligar responsável; bootstrap seguro documentado. Visitante continua sem login inclusive para sugerir eventos, palestras, projetos, enviar mídia ou denunciar. Não implementar perfil de participante, painel de membros, login Google ou integração de contas com vagas. Reconhecimento editorial de colaboradores não gera conta.

**Aprovações:** editor cria rascunho e envia para revisão quando não possui permissão de publicação; usuários autorizados podem publicar diretamente conteúdo de seu escopo, com trilha de auditoria. Submissões públicas sempre privadas até aprovação explícita. Estados editoriais propostos: rascunho, em revisão, publicado, despublicado/arquivado. Manter revisão publicada anterior durante edição, e preview administrativo protegido. Rejeições/devoluções têm motivo interno. Aprovar proposta não equivale a publicar automaticamente o conteúdo derivado. A administração pode corrigir conteúdo, despublicar e restaurar uma revisão autorizada.

**Central de solicitações:** visão unificada de sugestões de evento, propostas de palestras, propostas de projeto, envios de mídia, pedidos de atualização/remoção e denúncias; outras solicitações de contato quando habilitadas. Filtros por tipo, estado, prioridade, responsável, data e pendências; permissões aplicadas também a busca, detalhes, contadores, notificações e resultados. Estados operacionais propostos: recebida, em triagem, em análise, aguardando retorno, aprovada/encaminhada, encerrada/rejeitada. Atribuição e reatribuição, prioridade, comentários internos com autor/data, histórico de alterações, vínculo a rascunho/conteúdo originado. Não confundir estado da solicitação com estado editorial. Dados de contato e comentários nunca públicos. Denúncias e direitos de privacidade exigem restrição adicional por categoria e responsável autorizado; conflitos de interesse devem ser tratados sem conceder acesso indiscriminado à equipe.

**Código de conduta e denúncias:** página pública aplicável aos projetos, eventos e comunidade. Formulário sem conta, relato privado, contato opcional quando adequado, referência/contexto e aviso de privacidade. Não exigir identidade do GitHub ou WhatsApp. Confirmação de recebimento discreta, sem revelar informação a terceiros; acompanhamento exclusivamente administrativo, sem página pública de casos. Responsáveis designados analisam, protegem denunciante e encaminham conforme política. Não automatizar punições, vigiar o grupo ou divulgar denúncias. Texto definitivo e fluxo de resposta precisam ser validados pelos mantenedores. Não prometer anonimato absoluto ou prazo de resolução não definido.

**Configurações:** editar no painel links públicos e convite WhatsApp, contatos, textos, parceiros/apoio e parâmetros funcionais definidos (por exemplo categorias, política de retenção e limites permitidos). Validação, preview quando pertinente e versão das alterações. Não criar editor arbitrário de código/CSS, alterar a marca por configuração ou exibir credenciais. Segredos OAuth, conexão de banco, credenciais de storage, chave de cifragem e bootstrap ficam em configuração segura de infraestrutura. Exceção aprovada na etapa 6: configuração de SMTP no painel, inclusive substituição de senha em campo de escrita protegida, cifrada em repouso com chave externa ao banco, sem leitura em claro, snapshots ou logs. Administradores podem testar entrega para destino autorizado; validar host, porta, TLS e prevenir abuso/SSRF. Alterações críticas restritas a administrador.

**Histórico e versões:** registrar autor, data, ação, estado e motivo quando pertinente; guardar versões do conteúdo editorial para comparar, pré-visualizar e restaurar. Restaurar gera uma nova revisão, preserva a trilha e respeita as permissões e revisão da publicação; não sobrescrever silenciosamente a versão atual. Evitar restauração de dados pessoais excluídos, mídias removidas, links revogados ou conteúdo cuja autorização expirou. Revisões antigas e backups devem obedecer à política de privacidade; não armazenar tokens, segredos, relatos sensíveis ou contatos privados em versões de páginas. Histórico administrativo sensível fica restrito.

**Retenção:** política por categoria de dado, administrável por pessoa autorizada, com finalidade, prazo/gatilho, exceções justificadas e rotina auditável de descarte/anonimização. Preservar acervo público histórico legítimo; não guardar dados de contato, solicitações encerradas, rejeitadas, denúncias, quarentena e analytics indefinidamente por padrão. Valores iniciais e política pública devem ser aprovados antes da produção. Exclusões propagam-se a derivados, cache, versões e recuperação de backup quando sob controle do sistema.

**Indicadores:** acessos/sessões conforme metodologia, páginas populares, cliques para WhatsApp, quantidade e situação de eventos, projetos e solicitações autorizadas. Filtros simples de período e categoria são propostas de UX; números vêm de dados reais, com origem, período e distinção entre clique e adesão ao grupo. Não criar ranking de pessoas, monitoramento de conversas, exportações de dados privados ou analytics avançado como requisito. Exibir contagem de solicitações sem revelar existência/quantidade de denúncias restritas a pessoas sem autorização.

**Notificações:** nova solicitação gera indicação no painel e e-mail aos responsáveis autorizados por categoria. Mensagem mínima com referência e link para painel protegido; sem texto do relato, nome de denunciante, contato, anexos ou dados sensíveis. Estado de leitura no painel e entrega/falha/retry interno para e-mail, sem duplicatas indevidas. Falha no e-mail não perde a solicitação nem bloqueia o envio público. SMTP configurável no painel com credenciais protegidas, conforme etapa 6 e operations.md. Sem notificações automáticas pelo WhatsApp.


## Complementos sugeridos, sujeitos a priorização

- Biblioteca de conhecimento curada é requisito aprovado na etapa 4; aprofundar conforme demanda sem criar autopublicação ou cadastro de membros.
- Diretórios regionais gratuitos e curados são requisitos aprovados na etapa 4; não ampliar automaticamente para um marketplace.
- Retrospectiva anual interativa é requisito aprovado na etapa 3; ampliar seus indicadores apenas com fontes comprováveis.
- Chamadas para propor palestras e eventos: usar os formulários aprovados na etapa 2 e, para sugestões de evento, também WhatsApp; não obrigar GitHub. A captação de ideias de palestra é requisito da etapa 2, não melhoria opcional.
- Reconhecimento editorial de mantenedores e colaboradores autorizados é requisito da etapa 4; sem perfis de membros ou contas públicas.
- Calendário .ics por evento e feed de agenda assinado se houver demanda; link para compartilhar evento e projeto no WhatsApp.
- Newsletter/digest apenas se a comunidade pedir e houver opt-in; não duplicar notificações do grupo.

## Infraestrutura aprovada (etapa 6)

Go, templ, HTMX e SQLite permanecem; implantação Docker/Coolify; mídias local/S3/R2; analytics próprio; SMTP no painel com senha protegida; atualização GitHub diária; backups automáticos diários, cópia externa e restaurações testadas periodicamente. Administradores configuram limites de upload dentro de tetos técnicos seguros. SEO/GEO com dados reais, markup estruturado, identidade regional e conteúdo claro, sem promessas de ranking ou citação por IA. Detalhes em [arquitetura](architecture.md) e [operação](operations.md). Homologação com membros voluntários não cria módulo de membros. Preservar MIT e ferramentas de verificação atuais; nenhuma ampliação de CI/CD/hook/linter.

## Critérios de experiência

Uma visita deve responder rapidamente: o que é, como entro, quando é o próximo encontro, o que a comunidade constrói. Navegação mobile-first, HTML renderizado no servidor, links públicos estáveis, páginas leves, animação discreta e reduzível. Respeitar manual de marca; fotos autênticas; CTA primário amarelo, contraste e foco. Estados claros de carregamento, vazio, erro e sucesso. Meta WCAG 2.2 AA a validar, não certificação. Usar linguagem simples: “Entrar no WhatsApp”, “Ver próximos eventos”, “Ver fotos”, “Contribuir no GitHub”.
