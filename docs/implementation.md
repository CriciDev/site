# Guia de implementação e orquestração

Elaborado em 04/12/2026. Atualizado em 05/12/2026. Planejamento aprovado em seis etapas (68 escolhas). O estado da implementação e seus testes estão na [matriz de aceite](acceptance.md).

## Fontes canônicas

Leia AGENTS.md, README.md, marca.md, docs/decisions.md, docs/product.md, docs/architecture.md, docs/governance.md, docs/roadmap.md, docs/operations.md e docs/visual-direction.md. O diagnóstico de 04/12 é referência da revisão inicial, não substitui inspeção do HEAD atual. Escolhas aprovadas em decisions.md prevalecem; sugestões de tabelas, permissões detalhadas, limites e parâmetros não explicitamente aprovados podem ser refinadas com justificativa, sem expandir escopo. Preserve MIT, autoria, histórico e stack Go/templ/HTMX/SQLite. Site complementa WhatsApp. Nenhum perfil/conta de participante, login Google, chat, fórum, álbum independente, RSVP/check-in, pagamentos próprios, gestão/identidade de vagas ou upload de vídeo.

## Branch e aprovação visual

O solicitante aprovou o conceito visual em 05/12/2026. Implementar exclusivamente em `feat/community-platform`, no fork `gabrielpgava/criciumadevs-site`, com `origin` verificado, árvore de trabalho segura e documentação presente. Não alterar ou integrar `main`, `docs/community-platform-2026-12-04` (PR upstream #20), nem criar branches remotas adicionais. Manter commits pequenos nessa branch; não abrir PR até autorização. Orquestrador coordena agentes por escopos disjuntos, sem publicar branches auxiliares. A imagem permanece na conversa; usar especificação textual [visual-direction.md](visual-direction.md). Dark padrão e white mode opcional persistido; formas quadradas, tipografia, listas, mídia autêntica e animações leves. Não criar protótipo separado. Aprovação visual não equivale a homologação.

## Execução por lotes

Orquestrador confirma branch feat/community-platform e remote correto antes de qualquer alteração; inspeciona diferenças com main, instruções e arquivos existentes. Não pressupor que a branch documental esteja na main; trabalhar a partir de revisão que inclua as seis etapas após alinhamento com mantenedores. Baseline: executar comandos reais e registrar resultados, corrigir problemas que bloqueiem a entrega sem reescrever a base. Criar tarefas pequenas com requisitos, limites, dependências, critérios de aceite e responsável. Especialistas trabalham em escopos isolados; o orquestrador controla contratos, esquema/migrações, layout, autorização, dados e integração para evitar conflitos. Não criar pastas/módulos vazios. Não declarar agente executado se não houver recurso de subagente.

| Lote | Responsável lógico | Entrega e dependências |
| --- | --- | --- |
| 0 | Orquestrador/fundação | Inventário do HEAD, baseline, plano de contratos/migrações, tarefas; sem alterar workflow |
| 1 | Fundação e UX | Layout SSR, marca e direção visual aprovada, temas dark padrão/light opcional persistido, navegação mobile-first, home, páginas públicas e estados vazios reais, /vagas em construção; SEO/URLs básicos |
| 2 | Dados, segurança e administração | Migrações sem perda de analytics, OAuth GitHub autorizado, papéis, CMS base, revisão/versionamento, central e configurações; antes de qualquer publicação dinâmica |
| 3 | Eventos | Lista/calendário mensal, eventos próprios/parceiros, categorias, detalhes, duplicação, .ics, sugestões e captação de palestras, vínculo a rascunho |
| 4 | Mídias e memória | Adaptadores local/S3/R2, uploads moderados, galeria cronológica, PDF, downloads autorizados, cards, retrospectivas |
| 5 | Projetos e ecossistema | Projetos oficiais, propostas, GitHub público cache diário, diretórios, colaboradores autorizados, materiais e apoiadores |
| 6 | Governança e analytics | Conduta/denúncias restritas, privacidade e retenção, outbox/SMTP protegido, dashboard e analytics próprio aprimorado, versão/restauração e integração dos fluxos |
| 7 | Operação e QA | Docker/Coolify, jobs, backups diários/cópia externa/restauração, SEO/GEO final, testes integrados e homologação técnica, mobile/desktop e com comunidade |

Segurança, versionamento, autorização, dados privados, retenção, testes e documentação são transversais desde o primeiro fluxo correspondente; os lotes não autorizam deixar endpoints inseguros ou dados reais sem política até o lote 6. Refinar sequência se dependências reais exigirem; registrar mudança. Usar repositórios simulados e ambientes de teste para serviços externos, depois homologação real autorizada. Não publicar produção antecipadamente.

## Revisão de cada lote

- Verificar requisitos e critérios de aceite, código idiomático, SQL parametrizado, migração, compatibilidade, autorização e privacidade, estados vazios/erro, UX e acessibilidade.
- Rodar verificações existentes: make check (fmt, vet, testes Go, build), node --test assets/js/analytics.test.js, templ generate quando alterar .templ, docker compose build quando pertinente. Acrescentar testes aos mecanismos existentes para comportamentos novos (Go unitário/HTTP/SQLite, JS node:test, casos negativos), sem instalar hooks, linters, format-check, novos workflows ou CI/CD. Preservar workflow atual; não disparar manualmente. PR/push na main pode acionar CI existente, combinar integração.
- Conferir diff, resolver falhas reproduzíveis, atualizar documentação e datas, registrar comandos/resultado e pendências. Revisar antes de integrar; nunca declarar testes executados sem evidência. Validar fluxos no browser/dispositivos, incluindo sem JS para leitura pública, sem exigir nova ferramenta de quality gate.
- Não usar dados/segredos reais em fixtures. Não depender de ambiente externo para testes comuns. Bloqueadores de homologação real (OAuth, SMTP, R2, Coolify, backup externo, piloto comunitário) ficam explicitamente pendentes. Sem implantação ou alteração de infraestrutura externa sem autorização.

## Prompt para Codex (orquestrador)

> Execute deepwork neste repositório Criciúma Devs, como orquestrador de uma evolução incremental do código existente, exclusivamente no fork gabrielpgava/criciumadevs-site, branch feat/community-platform. Confirme remote, branch, estado da árvore e documentação; não sobrescreva alterações locais, não altere main nem a branch documental, não abra PR ou publique produção. Antes de escrever código, leia integralmente AGENTS.md, README.md, marca.md e docs/decisions.md, docs/product.md, docs/architecture.md, docs/governance.md, docs/roadmap.md, docs/operations.md, docs/visual-direction.md e docs/implementation.md; inspecione a revisão atual e confirme que as seis etapas aprovadas estão presentes. A documentação é especificação, não prova de implementação.
>
> Preserve Go, templ, HTMX, SQLite, Docker e MIT. O WhatsApp continua sendo a base; o site é público, mobile-first, pt-BR, dark padrão e tema claro/branco selecionável e persistido, com a marca existente. O conceito visual aprovado orienta a implementação real: composição editorial mais quadrada, animações leves e acessíveis, sem excesso de cards nem mockups/imagens geradas versionadas. /vagas é somente “Em construção” e links https://github.com/CriciDev/vagas-backend e https://github.com/CriciDev/vagas-frontend. Não implemente perfis, cadastro de membros, login Google, integração de identidade/vagas, chat, fórum, inscrições/pagamentos/check-in próprios, álbuns independentes ou upload de vídeo.
>
> Inspecione o código e rode baseline; elabore plano de tarefas pequenas conforme os lotes do guia, contratos compartilhados e dependências. Distribua tarefas entre especialistas quando o ambiente oferecer subagentes; caso contrário execute sequencialmente com a mesma divisão. Coordene migrações, interfaces, permissões, layout e integração. Implemente cada lote funcional completo, incluindo estados vazios/erro, segurança, validação, documentação e testes, revise antes de integrar, e avance somente depois de resolver falhas bloqueadoras. Não reescreva a aplicação nem troque a stack. Não invente conteúdo real.
>
> Preserve as verificações existentes: make check, node --test assets/js/analytics.test.js, templ generate quando pertinente e docker compose build. Acrescente testes dos novos comportamentos nas ferramentas existentes, mas não adicione hooks, linters, format-check, ferramentas de CI/CD, workflows ou runners. Não acione manualmente nem modifique o workflow existente. Coordene integração com os mantenedores.
>
> Entregue os requisitos aprovados, incluindo agenda e propostas de palestra que originam eventos, galeria cronológica moderada e retrospectivas, projetos oficiais e GitHub diário, diretórios/conhecimento, CMS GitHub-only com papéis e solicitações privadas, versionamento/retention, SMTP configurável protegido, analytics próprio, storage local/S3/R2 e operação Docker/Coolify com backup diário externo e restauração testada. Trate propostas de parâmetros como propostas, registre decisões técnicas justificadas e não simule credenciais ou resultados.
>
> Não implante produção. Prepare ambiente de homologação quando autorizado, execute validações técnicas, mobile/desktop, acessibilidade, fluxos críticos e testes de falhas, e deixe checklist de homologação com membros e mantenedores. Se faltarem credenciais/infraestrutura ou pessoas, continue os módulos que não dependem delas e registre o bloqueio real e os passos manuais. Ao final de cada lote, informe diff, testes realmente executados, resultados, pendências, próxima tarefa e referência documental atualizada. Não marque a evolução concluída até satisfazer critérios de aceite e homologação.

A decisão de implementar progressivamente não autoriza publicar cada módulo incompleto em produção. Publicação final exige homologação comunitária e autorização.
