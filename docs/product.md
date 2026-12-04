# Produto: Criciúma Devs, extensão digital da comunidade

Elaborado em 04/12/2026. Status: diretrizes de produto confirmadas e funcionalidades complementares propostas, não implementadas. As etapas 1 e 2 de 6 estão aprovadas; consulte [registro de decisões](decisions.md). Consulte [diagnóstico](audit-2026-12-04.md) e [marca](../marca.md).

## Direção confirmada

O WhatsApp é a casa da comunidade: conversa, networking cotidiano, divulgação, interação, ajuda e troca de ideias acontecem lá. O site é sua porta de entrada pública, agenda, acervo e vitrine. Deve funcionar sem cadastro para o visitante. Não concorrer com o grupo, duplicar discussões, criar rede social, chat, fórum, mensagens privadas, copiar membros ou importar conversas. A comunidade é aberta a quem estuda, trabalha ou se interessa por tecnologia em todo o Sul de Santa Catarina, tendo Criciúma como referência. Inclui todos os profissionais, estudantes e interessados em tecnologia, não só desenvolvedores.

Vagas são responsabilidade de projeto independente. A página /vagas apenas mostra que está em construção e convida a contribuir com CriciDev/vagas-backend e CriciDev/vagas-frontend. Não cadastrar, importar, listar, moderar, aplicar, receber currículos, consultar APIs nem replicar dados de vagas neste projeto. Quando o serviço separado for lançado, trocar a página por um link/encaminhamento aprovado, sem integração presumida.

Preservar o posicionamento “Código, gente e Criciúma.”, a marca escura com amarelo e azul, cultura open source, tom informal e acolhedor. Pessoas e encontros reais em vez de marketing corporativo. Visitante não precisa de GitHub para participar do WhatsApp ou consultar informações.

## Identidade e experiência aprovadas (etapa 1)

Preservar a identidade atual e aprimorar o design: tema exclusivamente escuro, interface em português brasileiro, moderna, interativa e com personalidade dev; animações sutis e acessíveis. Site totalmente público, sem cadastro de membros, inclusive opcional. Páginas independentes com menu principal consistente e home dinâmica com próximos eventos, fotos, projetos e novidades editoriais. Mobile-first com adaptação a computadores. A autenticação administrativa permanece separada do acesso público. A decisão é detalhada em [decisions.md](decisions.md).

## Jornadas

| Pessoa | Jornada e resultado |
| --- | --- |
| Visitante/iniciante | Home → entender o propósito → entrar no WhatsApp pelo link oficial |
| Membro | Evento → verificar data/local → inscrição externa ou grupo → adicionar ao calendário |
| Participante de evento | Galeria → álbum → fotos/materiais → compartilhar link ou pedir remoção |
| Colaborador | Projetos → saber o que está em construção → GitHub ou WhatsApp |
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
| /galeria | Álbuns de encontros, fotos e vídeos |
| /galeria/{slug} | Álbum com capa, data, créditos, mídias, materiais e remoção |
| /projetos | Projetos comunitários, objetivos, status, tecnologia, link e como contribuir |
| /vagas | Página em construção; links de contribuição do projeto independente |
| /sobre | Propósito, história, como participar, mantenedores e contribuidores |
| /apoie | Espaços, palestrantes, parceiros, apoio e contato |
| /contato | Canais oficiais e sugestões |
| /conduta e /privacidade | Políticas publicadas após revisão |
| /admin | Administração protegida; sem conta para público geral |
| /conhecimento | Fase posterior: materiais, apresentações, recursos e links |
| /ecossistema | Fase posterior: espaços, empresas, instituições e comunidades parceiras |

## Escopo funcional inicial

### Home

Hero curto, novidades editoriais reais e atualizáveis, CTA primário para WhatsApp (não formulário de cadastro), secundário para eventos. Mostrar próximo evento com data e local; últimos álbuns; projetos em destaque; como ajudar; seção de parceiros somente quando reais e aprovados. Se não houver evento, mostrar “Nenhum encontro marcado ainda. Tem ideia de tema? Compartilhe no grupo.” Se não houver fotos, usar o estado vazio da marca “A galeria ainda está compilando”, sem fotos fictícias. Nenhum contador de membros sem fonte e autorização. Não usar WhatsApp como condição para ler páginas públicas.

### Eventos (etapa 2 aprovada)

**Escopo editorial:** eventos oficiais do Criciúma Devs e de comunidades parceiras identificadas. Categorias personalizáveis pelos organizadores, inicialmente meetup, palestra, workshop, hackathon, grupo de estudo e encontro informal. Formatos presencial, online e híbrido são independentes das categorias.

**Agenda:** lista cronológica e calendário mensal navegável; filtros por categoria e próximos/realizados. Datas no fuso America/Sao_Paulo, estados vazios e avisos claros de alterações/cancelamento. Preservar todos os eventos realizados, mesmo sem álbum, com URLs estáveis e vínculo com materiais, respeitando remoções justificadas.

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

Fluxo proposto: recebida → em avaliação → alinhamento com proponente → aprovada para planejamento ou encerrada. Organizadores podem criar evento em rascunho vinculado à proposta, combinar propostas ou associar a um evento existente. Publicação exige revisão e confirmação das informações, inclusive autorização de nome/imagem do palestrante. Proposta e contatos nunca são públicos. Não há candidatura obrigatória a evento existente. Gestão de permissões e operação administrativa serão detalhadas na etapa 5.

**Administração:** rascunho → publicado → realizado/cancelado; duplicar evento como novo rascunho com nova identidade e confirmação de data, local e programação; não copiar resultados, registros de presença ou galeria como se pertencessem à nova edição. Sem geração automática de recorrências. Categorias desativadas permanecem no histórico. Registrar alterações de estado e manter acesso público apenas a eventos publicados ou históricos.

### Galeria e memória

Álbuns por evento, data, descrição, capa, imagens com texto alternativo, legenda e crédito, vídeos preferencialmente links externos autorizados, materiais/apresentações e relação com evento. Grid responsivo, visualização ampliada com teclado, carregamento sob demanda, links compartilháveis e navegação por álbuns. Mantenedores publicam conteúdo revisado; membros sugerem mídias no WhatsApp ou canal privado definido pelos organizadores. Remoção e direitos de imagem conforme política. Não importar fotos do grupo automaticamente. Não publicar capturas de conversas, números de telefone ou listas de participantes.

### Projetos

Catálogo editorial de iniciativas reais, incluindo este site e o projeto de vagas: título, resumo, objetivo, tecnologias, status (ideia, em construção, ativo, arquivado), links oficiais, necessidades de contribuição e chamada para GitHub/WhatsApp. Projeto pode ser sugerido no grupo. Contribuidores do código e organizadores reconhecidos com autorização, sem ranking ou gamificação artificial. GitHub continua sendo a origem de issues e PRs. Não hospedar código, gerenciar tarefas ou replicar discussões.

### Vagas: texto obrigatório

URL proposta: /vagas. Título: **Vagas | Em construção**.

> Estamos construindo uma plataforma de vagas para conectar talentos e oportunidades na comunidade. Quer ajudar a tirar o projeto do papel? Contribua com os repositórios no GitHub.

- [Contribuir no backend](https://github.com/CriciDev/vagas-backend)
- [Contribuir no frontend](https://github.com/CriciDev/vagas-frontend)
- CTA secundário: Entrar no WhatsApp (link oficial configurado).

Exibir links em destaque, sem formulário, busca, lista vazia de vagas, cadastro de empresas, currículos ou botão de candidatura. Não prometer prazo de lançamento. Manter a página acessível e compartilhável. O projeto de vagas não faz parte da arquitetura deste site.

### Apoio, sobre e contato

História e propósito; instruções de entrada no grupo; código de conduta; mantenedores e colaboradores autorizados; espaços para encontros; palestrantes e voluntários; empresas/instituições que apoiam; canais oficiais centralizados. Logotipos reais com autorização, sem vender posição ou confundir parceria com endosso. Links de WhatsApp e e-mail devem ser confirmados antes de publicar. Formulário de sugestão opcional, com limite de abuso e confirmação explícita.

### Administração

Proposta de painel leve para responsáveis designados: eventos, álbuns e fotos, projetos, parceiros, canais oficiais, conteúdo de páginas e solicitações de remoção. Rascunho, preview, publicação/despublicação, ordenação, registro básico de alterações, gestão de permissões; conta apenas administrativa. Não exigir painel enorme: priorizar rotina de cadastrar evento, publicar álbum e editar um link. Indicadores agregados de acesso/CTA/eventos publicados apenas se úteis, respeitando privacidade.

## Complementos sugeridos, sujeitos a priorização

- Acervo de conhecimento: slides, gravações de palestras, links úteis e guias de entrada na área; origem e autor claros.
- Ecossistema regional: espaços de inovação, universidades, comunidades e empresas que aceitem aparecer; sem diretório invasivo de pessoas.
- Retrospectiva anual: eventos realizados, projetos e fotos verdadeiros; contar apenas o que estiver comprovado.
- Chamadas para propor palestras e eventos: usar os formulários aprovados na etapa 2 e, para sugestões de evento, também WhatsApp; não obrigar GitHub. A captação de ideias de palestra é requisito da etapa 2, não melhoria opcional.
- Mostruário voluntário de membros/contribuidores, somente se houver demanda e consentimento, sem cadastro de membros; qualquer mostruário será editorial, voluntário e sem contas.
- Calendário .ics por evento e feed de agenda assinado se houver demanda; link para compartilhar evento e projeto no WhatsApp.
- Newsletter/digest apenas se a comunidade pedir e houver opt-in; não duplicar notificações do grupo.

## Critérios de experiência

Uma visita deve responder rapidamente: o que é, como entro, quando é o próximo encontro, o que a comunidade constrói. Navegação mobile-first, HTML renderizado no servidor, links públicos estáveis, páginas leves, animação discreta e reduzível. Respeitar manual de marca; fotos autênticas; CTA primário amarelo, contraste e foco. Estados claros de carregamento, vazio, erro e sucesso. Meta WCAG 2.2 AA a validar, não certificação. Usar linguagem simples: “Entrar no WhatsApp”, “Ver próximos eventos”, “Ver fotos”, “Contribuir no GitHub”.
