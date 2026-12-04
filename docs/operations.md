# Operação, implantação e recuperação

Elaborado em 04/12/2026. Especificação de operação aprovada em conceito na etapa 6; comandos novos, serviços e procedimentos abaixo são entregáveis a implementar e validar, não funcionalidades já instaladas. Leia [decisões](decisions.md), [arquitetura](architecture.md) e [roadmap](roadmap.md).

## Docker/Coolify

- Preservar Dockerfile/Compose e Go SSR. Implantar o serviço em Coolify com domínio e HTTPS confirmados pelos mantenedores; homologação isolada de produção. Health check /health, logs sem dados pessoais, desligamento gracioso, migração versionada e rollback. Verificar TLS e origem pública de callbacks OAuth atrás do proxy.
- Persistir SQLite, mídia local e diretório de trabalho necessário em volumes separados ou estrutura equivalente, nunca filesystem efêmero; UID/permissões adequados. Uma instância ativa para SQLite; não escalar réplicas compartilhando arquivo sem ADR e testes.
- Variáveis atuais reais: ADDR e DB_PATH. Preservar compatibilidade. Nomes de novas configurações devem ser definidos e documentados na implementação; não inventar comando pronto. Bootstrap/segredos: URL pública, IDs GitHub autorizados iniciais, credenciais OAuth, backend/storage, credenciais S3 quando aplicável, chave mestre de cifragem SMTP, destino e credenciais de backup externo. Usar secrets do ambiente/Coolify, nunca Git ou logs.
- Não implantar produção, adquirir plano, configurar conta externa ou alterar o upstream sem autorização. Acesso a Coolify e credenciais reais ainda não foram fornecidos/validados nesta revisão.

## Armazenamento de fotos e PDFs

Suportar dois adaptadores reais: volume local persistente e S3 compatível/R2. Selecionar configuração operacional de backend; credenciais protegidas fora do painel. Usar interface comum, IDs opacos e metadados no SQLite, inventário por backend/chave, quarentena privada, validação/reprocessamento, hashes e autorização na entrega. Vídeos são exclusivamente externos. Não misturar mídia privada e pública por permissões de bucket. Servir arquivos com Content-Type/Content-Disposition corretos, sem conteúdo ativo executável.

Para mudança de backend: colocar alteração em manutenção ou coordenar escritas, inventariar objetos e referências, copiar/verificar tamanho e hash, testar leitura e remoção com dados sintéticos, comutar após validação, manter origem durante janela de rollback protegida, descartar somente após autorização e retenção. Não considerar trocar uma variável suficiente para migrar arquivos. A configuração efetiva de bucket/endpoint ou volume é pendente de ambiente.

## SMTP administrável

Administrador configura host, porta, remetente, TLS e autenticação. Senha/credencial é campo somente escrita, cifrada autenticadamente em repouso com chave externa ao SQLite; mascarar interface, nunca devolver valor em claro, nem incluir segredo em versões/auditoria/logs/exportação. Separar rotação de chave de alteração de credencial; prever recuperação segura da chave sem armazená-la junto com o backup. Validar TLS (sem downgrade inseguro) e destinos SMTP permitidos; bloquear acesso indevido a endereços internos/metadata e limitar conexões/testes. Relay interno explicitamente autorizado pode ser permitido por configuração segura de infraestrutura. Teste com destino autorizado e conteúdo não sensível. Notificações mínimas com link protegido; nova solicitação permanece no banco mesmo se SMTP indisponível. Outbox persistente, retry limitado e estado de falha visível, com rechecagem de destinatários autorizados. Não enviar e-mails de teste para usuários reais sem autorização.

## Upload e recursos

Administrador ajusta limites de fotos/PDFs dentro de tetos técnicos que não podem ser desativados pelo CMS. Sugestões iniciais para homologação: 10 MB por foto, 20 MB por PDF, até 10 fotos e 50 MB no total por submissão (limites independentes e cumulativos); limites de pixels, memória, concorrência, timeout, rate limit e tamanho de pacote ZIP devem ser definidos conforme capacidade da instância. Estes números não são aprovação definitiva. Rejeitar vídeo enviado, arquivo incompatível, extensões enganadoras, decompression bombs e metadados privados; quarentena até aprovação. Testar limites exatos e um byte acima, arquivos corrompidos, concorrência, falha de storage e exclusão.

## Tarefas operacionais

- GitHub público: atualização diária com cache persistente, último sucesso, erro não sensível, rate limit e retry/backoff limitado. Nenhum webhook ou escrita; não atualizar a cada visita. Se falhar, manter último snapshot e indicar data.
- Outbox: processamento periódico/contínuo controlado, idempotência, retry e dead-letter/estado de falha; sem duplicar envio desnecessariamente.
- Retenção: executar política por categoria aprovada, considerar exceções e exclusões de derivados; log mínimo da execução.
- Backup: diário, automatizado, consistente e com cópia externa protegida. Usar mecanismo de backup online SQLite suportado ou parada coordenada; não copiar somente arquivo principal aberto com WAL ativo. Criar manifesto de versão do app/schema, data, hashes, referências/objetos e configurações não secretas; coordenar snapshot de mídia e banco para evitar referências órfãs. Externo em domínio de falha separado, cifrado, acesso mínimo, verificação de integridade e retenção configurável conforme política. Segredos/chaves de recuperação sob procedimento separado; não armazenar chave de decifração no mesmo pacote. Registrar sucesso somente após validar cópia externa, registrar falha e alertar responsáveis.
- Evitar duplicidade de jobs após restart, impedir execuções concorrentes perigosas e não bloquear servidor durante trabalho longo. Parâmetros de execução e evidência visíveis apenas a responsáveis autorizados.

## Restauração e rollback

Teste periódico obrigatório em ambiente isolado; sugestão operacional inicial trimestral e após mudanças relevantes em storage/migrações/backup, sujeita a aprovação. Definir RPO/RTO, retenção, agenda, responsáveis e destino externo antes de produção.

1. Selecionar backup e manifesto válidos, verificar hash, versão e disponibilidade das chaves por processo separado.
2. Restaurar SQLite e objetos em destino isolado; aplicar migrações compatíveis, verificar integridade e referências de mídia, autorização, versão e configurações. Não enviar e-mails, OAuth real ou jobs externos durante restauração de teste.
3. Reaplicar exclusões/revogação posteriores com mecanismo protegido; garantir que dados removidos e denúncias privadas não voltem a aparecer. Validar saúde, acesso, eventos, galeria/download, conteúdo e permissões.
4. Registrar evidência, duração, falhas e ação corretiva; nunca afirmar restore testado sem execução. Para incidente real, aprovar janela de manutenção, preservar cópia do estado atual quando seguro, restaurar versão compatível e validar antes de abrir tráfego. Rollback de aplicação não implica downgrade destrutivo de schema; planejar compatibilidade ou restauração aprovada.

## Checklist de publicação

Domínio, convite WhatsApp e contatos confirmados; OAuth restrito testado com IDs reais autorizados (incluindo recusa/revogação); SMTP real validado; local e S3/R2 homologados; backup e cópia externa e restore demonstrados; política de privacidade/retenção, conduta, direitos de imagem e responsáveis confirmados; páginas e fluxos críticos mobile/desktop verificados; SEO/GEO factual; homologação com membros voluntários concluída e feedback tratado; aprovação de publicação e rollback. Ausência de qualquer evidência deve ser registrada como pendência, não escondida. Manter somente ferramentas de verificação existentes.
