# Contribua com o Criciúma Devs

Elaborado em 04/12/2026. Guia proposto para colaboração; respeite as regras do projeto oficial [CriciDev/site](https://github.com/CriciDev/site).

O WhatsApp é a base da comunidade; use o convite publicado na home oficial para conversar, sugerir encontros e conhecer pessoas. O site é construído em público para apoiar essa convivência. Você pode contribuir com código, design, conteúdo, revisão, fotografia autorizada, palestras, espaços ou ideias. Não é necessário ter GitHub para fazer parte do grupo.

## Código

Leia README, AGENTS, marca.md e docs/product.md. Discuta mudanças maiores no grupo/issue do repositório oficial. Faça branch pequena com escopo, use os comandos reais do README e preserve Go/templ/HTMX, CSS camelCase e MIT. Se editar .templ, rode templ generate; execute make check e node --test assets/js/analytics.test.js; verifique Docker quando aplicável. Registre o que foi testado e limitações. PR com propósito, mudança, screenshots quando visual, testes e pendências; não inclua segredos, banco local ou dados de participantes. A etapa 6 aprovou manter apenas verificações existentes. Inclua testes Go/JS para novos comportamentos, sem adicionar hooks, linters ou novo CI/CD. Preserve o workflow existente e alinhe integração com mantenedores; PRs e push na main têm gatilhos automáticos. Contribuição ao upstream segue revisão da comunidade; este fork não substitui o oficial.

## Eventos, mídia e conteúdo

Sugira no WhatsApp ou canal oficial. Envie fotos e URLs externas de vídeos pelo formulário público de galeria (quando implementado) ou pelo WhatsApp, com data/contexto, autoria e permissão de publicação; indique separadamente se autoriza download e uso em cards. A galeria é cronológica, sem álbuns independentes. PDFs de palestras e links externos podem ser enviados para revisão; não publique conversas, telefones, fotos sem direito de uso ou informação privada. Para retirada de conteúdo, contate os mantenedores pelo canal oficial. Consulte docs/governance.md.

## Proponha um projeto oficial

Compartilhe uma ideia pelo WhatsApp ou, quando disponível, pelo formulário público de propostas. Explique qual problema coletivo podemos resolver e como a comunidade pode colaborar. Não é um catálogo de portfólios: projetos só são divulgados após adoção oficial e aprovação editorial. Acompanhe os repositórios, issues abertas e necessidades de cada iniciativa no catálogo; contribua diretamente no GitHub ou pelo grupo. Não envie dados pessoais, segredos ou material sem autorização. Contribuições técnicas e não técnicas podem ser reconhecidas editorialmente com autorização.

## Ecossistema e conhecimento

Empresas de tecnologia da região podem ser listadas gratuitamente após revisão, sem que isso implique parceria ou patrocínio. Sugira instituições, cursos, iniciativas, comunidades parceiras, artigos, tutoriais e materiais com fontes oficiais e autoria. Mantenedores avaliam e publicam. A comunidade não exige cadastro.

## Administração e conduta

Acesso administrativo é exclusivo via GitHub, mediante autorização prévia pelos mantenedores. Organizador e editor têm permissões fixas; publicações e solicitações seguem revisão conforme papel. Não há login de participantes, perfis públicos autogerenciados ou integração de contas com vagas. Após disponibilização do código de conduta, use o canal privado indicado no site para denúncias; não exponha relatos, dados pessoais ou solicitações privadas em issues ou no grupo.

## Projeto de vagas

O site não implementa vagas. Contribua diretamente nos projetos separados:
- [Backend de vagas](https://github.com/CriciDev/vagas-backend)
- [Frontend de vagas](https://github.com/CriciDev/vagas-frontend)

Obrigado por construir com a comunidade.
