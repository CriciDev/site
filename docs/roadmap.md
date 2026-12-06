# Roadmap e aceite

Elaborado em 04/12/2026. Atualizado em 05/12/2026. As etapas abaixo definem as prioridades e a conclusão esperada. Para o andamento da branch e a evidência de homologação, use a [matriz de aceite](acceptance.md). [Decisões de planejamento](decisions.md) · [Produto](product.md) · [Arquitetura](architecture.md) · [Governança](governance.md)

## Marco visual aprovado (05/12/2026)

Conceito aprovado na conversa, sem imagens ou páginas de protótipo no GitHub. Implementação real autorizada na branch feat/community-platform; documentação em revisão e main preservadas. [Direção visual](visual-direction.md), incluindo tema claro opcional com dark padrão. Este marco não comprova implementação nem homologação.

## Etapa 0: alinhar e preservar

- Confirmar com mantenedores a evolução, canais e domínio, responsabilidade editorial, política de privacidade/imagem e ambiente. Preservar stack, marca, MIT e links upstream.
- Reproduzir make check, testes JS e build Docker em checkout limpo; registrar evidência. Revisar divergências do diagnóstico e testar migrações/recuperação mantendo as verificações existentes; não adicionar hooks, linters ou novos CI/CD. Definir infraestrutura Coolify, storage local/S3/R2, SMTP protegido, backup externo e parâmetros operacionais.
- Aceite: base testada; decisões e pendências registradas; nenhuma alteração destrutiva ou workflow novo.

## Etapa 1: site público útil (prioridade máxima)

- Layout compartilhado em pt-BR, identidade atual com dark padrão e tema claro opcional, navegação mobile-first e desktop, CTA WhatsApp visível, alternador de tema persistido e componentes mais quadrados/arejados com microinterações acessíveis, páginas /eventos, /galeria, /projetos, /vagas, /sobre e canais/apoio. Preservar links anteriores quando possível.
- /vagas: texto “Em construção”, links exatos https://github.com/CriciDev/vagas-backend e https://github.com/CriciDev/vagas-frontend, CTA WhatsApp. Sem módulo de vagas, formulário, candidatura, integração ou coleta de currículos.
- Home dinâmica com próximo evento real, projetos reais, novidades editoriais e últimos registros da galeria ou estados vazios honestos; links compartilháveis e SEO por página.
- Aceite: primeira visita dark, alternância claro/escuro persistida e contraste/acessibilidade em ambos; fidelidade à direção visual verificada no navegador; visitante navega sem login e sem JS nos fluxos essenciais; chega ao grupo em um clique a partir da home; ambas as URLs de vagas corretas e utilizáveis; páginas vazias não inventam dados; 404 e mobile verificados. Sem duplicar chat ou cadastro de membros.

## Etapa 2: publicar e manter eventos e galeria

- Migrações, interface e adaptadores de storage local/S3/R2, configuração de upload com tetos seguros, administração restrita, GitHub OAuth com fila de pedidos e aprovação manual, três papéis fixos, CSRF e CRUD editorial de eventos, mídia (sem álbuns), projetos, parceiros e configurações.
- Lista e calendário mensal, filtros por categorias gerenciáveis, eventos próprios e parceiros, detalhe completo com programação/palestrantes, cancelamento e histórico de realizados, .ics e compartilhamento; inscrição e pagamento exclusivamente externos/WhatsApp conforme aplicável; nenhum RSVP ou check-in. Duplicação de evento como novo rascunho. Galeria cronológica única com vínculo opcional a evento, créditos por evento/mídia, alt, fotos e links externos de vídeo; PDFs e links de palestras, histórico pós-evento.
- Implementar formulário público simples de sugestão de evento e alternativa WhatsApp; chamada permanente “Sua palestra pode ser o nosso próximo evento.”, formulário dedicado de ideias sem evento prévio e fluxo administrativo privado que pode originar novo rascunho. Feedback, validação, antiabuso e privacidade.
- Formulário público de envio de registros e fluxo editorial para WhatsApp; quarentena, validação, moderação, grade responsiva, ampliação, navegação contextual, autorização de download individual e lote por evento; PDFs validados, compartilhamento e cards com conteúdo autorizado. Sem CRUD de álbuns ou hospedagem de vídeo.
- CMS completo, fila de aprovações, central unificada com atribuição, prioridade, comentários, histórico, visibilidade restrita por categoria e vínculo de proposta a rascunho; notificações no painel/e-mail via outbox e SMTP configurável com credencial protegida; código de conduta público e formulário privado de denúncia. Configurações funcionais, retenção por categoria, versões e restauração segura. Dashboard de acessos, páginas, cliques WhatsApp, eventos, projetos e solicitações autorizadas.
- Aceite: GitHub não autorizado/usuário revogado não acessa admin; três papéis e limites demonstrados com testes negativos; submissão pública não publica automaticamente; publicação direta somente por permissão; denúncia/solicitação restrita invisível a não autorizados inclusive em filtros/contadores/e-mail; recuperação de falha SMTP sem perder solicitação; restauração como nova revisão sem reintroduzir removidos; política de retenção testada; criar rascunho, visualizar, publicar, editar, despublicar e excluir conforme papel; conteúdo rascunho nunca público; ordenar registros por data, filtrar por evento/ano/tipo; bloquear submissões privadas, downloads sem autorização e derivados revogados; permitir navegação e download em lote das fotos autorizadas do evento; vídeos somente links externos; inscrições e pagamentos externos explícitos; calendário mensal e lista consistentes; categorias desativadas preservam histórico; duplicação gera rascunho distinto; submissão pública sem conta não publica dados; organizador consegue converter proposta de palestra em rascunho de novo evento; mídia inválida/privada bloqueada; fluxo de remoção; backup diário consistente e cópia externa, restore isolado demonstrado em ambos os modos de storage conforme aplicável. Nenhuma conta geral, perfil de participante, login Google ou integração de identidade com vagas.

## Etapa 3: fortalecer o ecossistema

- Catálogo exclusivo de projetos oficiais, proposta pública moderada de nova iniciativa/WhatsApp, avaliação de adoção e necessidades de colaboração com CTAs GitHub/WhatsApp. Integração somente leitura com metadados públicos, issues abertas de contribuição e atividade recente, cache persistente, atualização diária e fallback; não replicar tarefas ou dados de vagas.
- Diretório gratuito de empresas regionais aprovadas, instituições/cursos/iniciativas relevantes e comunidades parceiras; biblioteca curada de materiais, PDFs, artigos, tutoriais e links; reconhecimento editorial autorizado de mantenedores e colaboradores técnicos/não técnicos sem contas públicas ou rankings; apoiadores institucionais/patrocinadores transparentes sem publicidade invasiva.
- Retrospectivas anuais interativas (requisito aprovado, linha do tempo, estatísticas verificáveis, mídias e cards compartilháveis).
- Aceite: somente projetos oficialmente adotados são públicos; proposta de projeto fica privada até adoção e revisão; GitHub mostra fonte/data, issues sem PRs e fallback em falha; diretório de empresas é gratuito e moderado; instituições/comunidades verificadas; colaboradores autorizados e materiais com autoria/origem; projeto e material têm origem e CTA corretos; retrospectiva por ano não inclui registros privados/removidos nem métricas fictícias; parceiros reais autorizados; conteúdo atualizado por responsáveis; páginas pesquisáveis e acessíveis; nenhum dado pessoal sem necessidade.

## Etapa 4: operação e homologação antes da publicação

- Revisar e aprimorar analytics existente (minimização, sessão/navegação multipágina, cliques e retenção); dashboard agregado. SEO técnico/GEO, sitemap/robots, metadata/OG e dados estruturados factuais por página, contexto regional e conteúdo compreensível por pessoas e mecanismos de resposta.
- Implantar apenas ambiente de homologação Docker/Coolify autorizado, volumes, HTTPS, health, secrets, job GitHub diário, backup diário com cópia externa protegida, restauração isolada periódica e rollback. Testar storage local e S3/R2 com ambiente de teste/credenciais autorizadas, SMTP configurável, OAuth GitHub autorizado e falhas externas; não usar dados privados reais em testes.
- Orquestrador distribui tarefas pequenas a especialistas, integra após revisão de contrato, migração, segurança, testes e documentação. Validar por módulo com ferramentas existentes; sem ampliar infraestrutura de CI/CD. Ver [implementation.md](implementation.md).
- Aceite técnico: testes Go/JS existentes e novos casos executados, templ gerado quando necessário, build, fluxos críticos manuais, UX mobile/desktop, acessibilidade e recuperação; registrar evidência e limitações. Homologação com membros voluntários da comunidade e mantenedores antes de publicação; não alegar feedback não coletado. Publicar somente após autorização e resolução de bloqueadores, com rollback preparado.
- Se faltarem credenciais, instância Coolify, destino externo ou participantes do piloto, deixar a etapa dependente explicitamente pendente; não simular homologação real.

## Etapa 5: aprimorar conforme demanda

- Avaliar calendário assinado e newsletter, somente com necessidade demonstrada. Inscrição, confirmação de presença, check-in e pagamento próprios estão fora do escopo aprovado. Projeto de vagas segue seu roadmap independente. Perfis de participantes, painel de membros, Google e vinculação com vagas ficam explicitamente fora do escopo atual; somente reavaliar com nova aprovação. Não desenvolver antecipadamente.
- Aceite: feedback de membros e organizadores, necessidade comprovada, custo/privacidade aceitos e escopo registrado. Chat, fórum, rede social, scraping de WhatsApp e replicação de vagas permanecem fora de escopo.

## Definição de pronto

Funcionalidade com requisito, implementação, teste e evidência; acessibilidade e UX mobile/desktop verificadas; navegação sem JS para leitura/participação; fluxos de erro/vazio/sucesso e permissão; privacidade, migrations/backups quando pertinentes; README/AGENTS/spec atualizados. Gates existentes: make check, node --test assets/js/analytics.test.js, templ generate quando pertinente e docker compose build. Novos testes de funcionalidades são obrigatórios nesses mecanismos; não introduzir hooks, linters, format-check, workflows ou ferramentas de CI/CD adicionais. Se uma validação não puder rodar, informar exatamente por quê. Não marcar etapa concluída só por escrever documentação. Orquestrar entregas pequenas, revisão e execução local; preservar o workflow existente, não dispará-lo manualmente, e alinhar PR/push na main com mantenedores (gatilhos automáticos existentes). Homologação comunitária antes da publicação é obrigatória, não uma etapa opcional.

## Indicadores propostos

Cliques de saída para WhatsApp, visualizações de eventos e registros da galeria, cliques para projetos e repositórios de vagas, quantidade de eventos publicados/realizados, frequência de atualização do site, feedback qualitativo dos organizadores. Cliques não equivalem a novos membros ou candidaturas. Sem meta numérica fictícia; estabelecer baseline após publicação e política de privacidade aprovada. Sucesso: site reduz dúvidas repetidas no grupo, facilita encontros e dá visibilidade ao trabalho da comunidade.
