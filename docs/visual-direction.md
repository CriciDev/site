# Direção visual aprovada

Aprovada em 05/12/2026, na conversa de revisão do conceito. Este documento traduz o mockup aprovado em requisitos textuais. A imagem de referência permanece fora do repositório, conforme solicitado. Não criar nem versionar páginas de protótipo, mockups ou fotos geradas por IA. Implementar os componentes reais em Go/templ/HTMX.

## Linguagem visual

Identidade original do Criciúma Devs: preservar os arquivos oficiais de marca, amarelo e azul/ciano como acentos, tipografia do manual e personalidade regional/dev. O símbolo simplificado do mockup é ilustrativo, não substitui a marca original. Estética editorial, moderna, técnica e divertida, sem aparência de dashboard corporativo ou template de IA. Contraste, alinhamento, respiro e hierarquia acima de decoração. Formas mais retangulares, cantos discretos (sugestão de 2 a 6 px em botões, caixas e mídias), bordas finas pontuais; evitar excesso de cards, pílulas, vidro, sombras pesadas, neon e degradês. Manter superfícies simples, com links e separadores.

## Home e navegação

Cabeçalho enxuto com marca, navegação Eventos/Galeria/Projetos/Vagas/Sobre, alternador de tema acessível e CTA amarelo do WhatsApp. Ecossistema, conhecimento, colaboradores e demais páginas continuam encontráveis por navegação complementar e rodapé. No celular, menu compacto, CTA de entrada destacado no hero e conteúdo em uma coluna, sem overflow.

Hero editorial: frase “Código, gente e Criciúma.”, breve convite, CTA WhatsApp e link secundário para conhecer a comunidade. Em desktop, texto à esquerda e fotografia autêntica à direita; em mobile, texto e CTA precedem a mídia. Fotografia em moldura quase quadrada, detalhes de linhas e etiquetas de terminal discretos. Se houver mais de uma imagem real aprovada, carrossel leve com navegação, indicação de posição, teclado, toque e controles; sem exigir imagens fictícias. Se não houver foto disponível, usar composição tipográfica/terminal leve ou estado vazio coerente, nunca inventar um encontro nem publicar fotografia gerada.

Faixa compacta inspirada em terminal (“build: em comunidade_”, meetups, projetos, troca de experiências) como detalhe de personalidade, sem capturar foco ou impedir leitura. Agenda em lista com data, título, descrição curta, categorias e link; separar registros por linhas, não por caixas pesadas. Calendário mensal fica na página de eventos. Chamada “Sua palestra pode ser o nosso próximo evento.” com destaque amarelo e CTA “Quero compartilhar minha ideia”. Atalhos compactos para projetos, galeria e conhecimento e bloco de novidades reais, com estados vazios. Preservar todas as seções/requisitos da especificação, não limitar o produto ao recorte do mockup.

## Movimento e microinterações

Animações em CSS e JS pequeno somente onde necessário: cursor de terminal, sublinhados e traços decorativos, hover/focus, entrada sutil de seções, transição de menu, mudança de tema, navegação de imagens e feedback de controles. Preferir transform e opacity, sem dependência de biblioteca de animação, canvas/WebGL, parallax pesado ou vídeo de fundo. Faixa com movimento opcional, pausa acessível se contínua; preferir carrossel manual por padrão. Respeitar prefers-reduced-motion, navegação por teclado, foco, pausa e conteúdo legível sem JS. Não atrasar LCP/INP nem causar CLS; testar em mobile com rede/dispositivo limitados. Mais personalidade não significa mais peso.

## Tema claro e escuro

Decisão atualizada em 05/12/2026: dark como padrão na primeira visita, inclusive quando o sistema estiver no modo claro. White/light mode selecionável pelo visitante, sem login. Um alternador claro/escuro acessível no cabeçalho e no painel administrativo; persistir preferência local no mesmo navegador e aplicá-la entre páginas sem flash de tema. Usar mecanismo mínimo compatível com SSR (por exemplo cookie de preferência ou inicialização pequena antes da pintura); garantir fallback dark quando não houver preferência válida. Não incluir terceiro modo automático por padrão. Usar CSS custom properties/tokens para superfícies, texto, bordas, links, estados, foco e acentos; preservar a identidade e o contraste em ambos os temas. No claro, fundo branco/quase branco, texto azul-escuro, amarelo para ações com texto escuro e azul acessível para links. Não simplesmente inverter cores. Adequar logos, ícones, formulários, calendário, galeria, navegação, erros e painel admin. Definir meta color-scheme e theme-color coerentes. Testar primeira visita, alternância, recarga, navegação, mobile, teclado, contraste e preferência persistida, com ausência/bloqueio de armazenamento tratado sem quebrar o site.

## Administração

Refinamento de 06/12/2026. Cabeçalho, conteúdo e rodapé do painel seguem a mesma largura central. O dashboard dá prioridade à fila de trabalho e agrupa atividade pública, métricas e operação. As linhas clicáveis levam a cada fila. Filtros, formulários e listas de acesso seguem a mesma grade, com estados identificados por texto e cor. Em telas estreitas, as seções se empilham e preservam a ordem de leitura. As microinterações respeitam a preferência de movimento reduzido.

## Aceite de implementação

A aprovação do mockup autoriza iniciar os módulos reais na branch feat/community-platform. Não é aprovação de produção nem de páginas não implementadas. Validar a fidelidade à composição aprovada por meio de execução real no navegador, em ambos os temas e tamanhos; registrar evidências e divergências. Usar mídia autorizada e conteúdo real, sem datasets demonstrativos em produção. As imagens de aprovação não entram no GitHub.
