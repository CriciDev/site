# Registro de decisões do Criciúma Devs

Criado em 04/12/2026. Última atualização: 04/12/2026.

Este registro diferencia decisões aprovadas das propostas de implementação. As etapas abaixo são de planejamento, não de entrega de código. A especificação funcional permanece em [product.md](product.md).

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
| 7 | Tema visual | A: Exclusivamente escuro, mantendo a identidade atual |
| 8 | Experiência | B: Moderna, interativa, com animações sutis e personalidade dev |
| 9 | Navegação | B: Páginas independentes com menu principal e home dinâmica |
| 10 | Prioridade | A: Mobile-first, com adaptação para computadores |

### Implicações e aceite

- Preservar marca, paleta, logotipos, tipografia e tom definidos em [marca.md](../marca.md); evoluir componentes sem rebranding ou alternância de tema.
- Home com conteúdo atualizável, próximos eventos, últimos álbuns, projetos e novidades editoriais reais; apresentar estados vazios honestos. CTA WhatsApp como entrada principal.
- Linguagem pt-BR inclusiva de iniciantes, estudantes, profissionais de diferentes áreas de tecnologia e pessoas interessadas; foco regional no Sul de SC e referência em Criciúma.
- Páginas públicas acessíveis sem conta, autenticação ou perfil de membro. Administração protegida é exceção funcional, não cadastro de visitante. Nenhuma rede social própria.
- Menu consistente em rotas independentes; navegação por teclado, foco e contraste; experiência mobile-first e desktop responsiva. Animações leves, respeitando reduced motion e sem prejudicar leitura, interação ou carregamento.
- Validar jornada visitante → WhatsApp, descoberta de evento, álbum, projeto e /vagas, em celular e computador; validar estados sem conteúdo. Não considerar esses critérios implementados apenas por estarem documentados.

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

O detalhamento técnico e editorial em [product.md](product.md) é proposta de implementação, não código entregue. A galeria será detalhada na etapa 3.

## Acompanhamento das etapas

| Etapa | Tema | Status |
| --- | --- | --- |
| 1 | Identidade e experiência | Aprovada |
| 2 | Eventos e participação | Aprovada |
| 3 | Galeria e memória | A decidir |
| 4 | Projetos e ecossistema | A decidir |
| 5 | Administração e governança | A decidir |
| 6 | Infraestrutura e implementação | A decidir |

Opções de etapas posteriores em outros documentos continuam propostas até aprovação expressa. Não implementar cadastro geral de membros nem vagas locais.
