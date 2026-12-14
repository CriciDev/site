# Operação, implantação e recuperação

Elaborado em 04/12/2026. Atualizado na branch de implementação em 05/12/2026. O roteiro prepara a homologação isolada. Consulte [decisões](decisions.md), [arquitetura](architecture.md) e [evidências de aceite](acceptance.md).

## Configuração da aplicação

| Variáveis | Uso |
| --- | --- |
| `ADDR`, `DB_PATH` | Bind do servidor e arquivo SQLite. No Compose, `:8080` e `/data/cricidev.db`. |
| `PUBLIC_URL`, `SITE_NOINDEX`, `SITE_JOBS_DISABLED` | Origem HTTPS pública ou HTTP em loopback. Use `SITE_NOINDEX=1` em homologação. Use `SITE_JOBS_DISABLED=1` em testes sem integrações e no primeiro boot após restauração. A sincronização da autoridade externa, quando configurada, continua ativa. |
| `APP_VERSION` | Identificação opcional da imagem no manifesto de backup. |
| `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET`, `GITHUB_BOOTSTRAP_IDS` | Credenciais da OAuth App e lista CSV de IDs numéricos iniciais. Callback em `${PUBLIC_URL}/admin/oauth/callback`. Cada sessão consulta a autorização local. |
| `MEDIA_BACKEND`, `MEDIA_DIR` | `local` por padrão, `s3` para S3 ou R2. O volume de mídia local padrão fica ao lado do SQLite. No Compose, `/data/media`. |
| `MEDIA_S3_ENDPOINT`, `MEDIA_S3_REGION`, `MEDIA_S3_BUCKET`, `MEDIA_S3_PREFIX` | Origem da API de objetos e namespace privado. Para R2, informe o endpoint da conta e região `auto`. |
| `MEDIA_S3_ACCESS_KEY`, `MEDIA_S3_SECRET_KEY`, `MEDIA_S3_SESSION_TOKEN` | Credenciais de infraestrutura para objetos privados. A última é opcional. |
| `SMTP_MASTER_KEY`, `SMTP_ALLOWED_HOSTS`, `SMTP_PRIVATE_RELAY_HOSTS`, `SMTP_TEST_RECIPIENTS` | Chave de 32 bytes em Base64 e listas CSV exatas. A primeira é necessária para gravar e usar senha SMTP. Limite relay e destinos de teste aos previamente autorizados. |
| `BACKUP_LOCAL_DIR`, `BACKUP_EXTERNAL_DIR`, `BACKUP_KEY`, `BACKUP_HOUR`, `BACKUP_RETENTION_DAYS` | Destinos de cópia, chave externa e janela. Use volume externo separado e confira o estado da cópia no painel. [Backup e restauração](backup.md) |

### GitHub OAuth

A aplicação de homologação registrada tem callback `http://127.0.0.1:18390/admin/oauth/callback`. O proprietário gera um `Client secret` em **Developer settings → OAuth Apps**, guarda o valor em um arquivo de ambiente local protegido e injeta `GITHUB_CLIENT_ID` e `GITHUB_CLIENT_SECRET` no laboratório. Use a origem literal `http://127.0.0.1:18390` ao abrir e configurar o callback. O [roteiro do laboratório](homologacao.md) descreve o ambiente e o teste de integração. [Configuração de OAuth App no GitHub](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/creating-an-oauth-app)

Para produção, registre uma OAuth App independente, com a homepage no domínio aprovado e callback `${PUBLIC_URL}/admin/oauth/callback` em HTTPS. Deixe Device Flow e correspondência por wildcard desabilitados. Cadastre IDs numéricos aprovados em `GITHUB_BOOTSTRAP_IDS` antes do primeiro boot. O proxy deve omitir de logs a query do callback OAuth e o corpo dos formulários. [Regras de callback OAuth](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/authorizing-oauth-apps#redirect-urls)

Para solicitar acesso, a pessoa entra pelo GitHub em `/admin/login`. No dashboard, abra **Pedidos de acesso pendentes**, confira o usuário e o ID, escolha o papel e clique em **Aprovar acesso**. A pessoa entra novamente com a mesma conta após a aprovação. Use **Acessos** para editar papéis, revogar sessões, designar responsáveis por casos restritos e configurar e-mails de notificação. Configure o prazo de descarte em **Retenção → Pedidos de acesso administrativo**. Uma recuperação descarta a fila pendente da cópia, e essas pessoas podem enviar um novo pedido.

## Docker/Coolify

- Preservar Dockerfile/Compose e Go SSR. Implantar o serviço em Coolify com domínio e HTTPS confirmados pelos mantenedores; homologação isolada de produção. Health check /health, logs sem dados pessoais, desligamento gracioso, migração versionada e rollback. Verificar TLS e origem pública de callbacks OAuth atrás do proxy.
- Persistir SQLite, mídia local e diretório de trabalho necessário em volumes separados ou estrutura equivalente, nunca filesystem efêmero; UID/permissões adequados. Uma instância ativa para SQLite; não escalar réplicas compartilhando arquivo sem ADR e testes.
- Configure `PUBLIC_URL` no proxy HTTPS e aponte o health check para `/health`. O container também executa `/app/site health`. `DB_PATH` e `MEDIA_DIR` continuam no volume persistente após upgrade. Injete os segredos pelo ambiente ou pelo Coolify.
- No Coolify, monte a origem persistente e os dois destinos de backup em caminhos distintos no container. Valide as permissões e a sincronização de arquivos no volume externo. Reserve espaço temporário privado para os formulários multipart e dê à instância pelo menos a janela de desligamento do Compose.
- Não implantar produção, adquirir plano, configurar conta externa ou alterar o upstream sem autorização. Acesso a Coolify e credenciais reais ainda não foram fornecidos/validados nesta revisão.

## Armazenamento de fotos e PDFs

Suportar dois adaptadores reais: volume local persistente e S3 compatível/R2. Selecionar configuração operacional de backend; credenciais protegidas fora do painel. Usar interface comum, IDs opacos e metadados no SQLite, inventário por backend/chave, quarentena privada, validação/reprocessamento, hashes e autorização na entrega. Vídeos são exclusivamente externos. Não misturar mídia privada e pública por permissões de bucket. Servir arquivos com Content-Type/Content-Disposition corretos, sem conteúdo ativo executável.

Para mudar de backend, pare a aplicação que escreve no volume e mantenha o acesso aos dois destinos privados. Execute `go run ./cmd/site media-migrate s3` ou `go run ./cmd/site media-migrate local` com o mesmo `DB_PATH` e a configuração dos dois destinos. O comando confere tamanho e hash após cópia e atualiza as referências em transação. Configure `MEDIA_BACKEND` no próximo boot e confira leitura e remoção com dados autorizados. Preserve a origem durante a janela de rollback. Para voltar, use `media-migrate` com o backend anterior e ajuste novamente `MEDIA_BACKEND` antes de iniciar.

O backend S3 usa o SDK oficial da AWS para Go. O processamento de fotos usa `golang.org/x/image` para decodificar WebP e gerar derivados. O bucket de homologação, as credenciais e a retenção final das cópias ainda dependem do ambiente escolhido.

Em caso de revogação, as rotas de entrega deixam de autorizar o objeto e a limpeza física tenta novamente os destinos registrados. O operador verifica `Painel → Operação` e corrige o volume ou as credenciais se necessário. Para confirmar exclusão física em bucket versionado ou replicado, configure o descarte também nas versões e réplicas do provedor. Confira esse comportamento no provedor real antes de aprovar a política de remoção.

## SMTP administrável

O administrador configura a entrega em `/admin/smtp`. A senha é gravada com AES-GCM mediante chave injetada externamente. Para girar a chave, configure a nova chave e grave novamente a senha. Preserve a chave anterior separadamente durante a janela de recuperação das cópias cifradas com ela. Consulte `/admin/smtp/entregas` para falhas, tentativas e entregas incertas. Em caso incerto, confira o relay antes de reenviar.

Administrador configura host, porta, remetente, TLS e autenticação. Senha/credencial é campo somente escrita, cifrada autenticadamente em repouso com chave externa ao SQLite; mascarar interface, nunca devolver valor em claro, nem incluir segredo em versões/auditoria/logs/exportação. Separar rotação de chave de alteração de credencial; prever recuperação segura da chave sem armazená-la junto com o backup. Validar TLS (sem downgrade inseguro) e destinos SMTP permitidos; bloquear acesso indevido a endereços internos/metadata e limitar conexões/testes. Relay interno explicitamente autorizado pode ser permitido por configuração segura de infraestrutura. Teste com destino autorizado e conteúdo não sensível. Notificações mínimas com link protegido; nova solicitação permanece no banco mesmo se SMTP indisponível. Outbox persistente, retry limitado e estado de falha visível, com rechecagem de destinatários autorizados. Não enviar e-mails de teste para usuários reais sem autorização.

## Upload e recursos

Administrador ajusta limites de fotos/PDFs dentro de tetos técnicos que não podem ser desativados pelo CMS. Sugestões iniciais para homologação: 10 MB por foto, 20 MB por PDF, até 10 fotos e 50 MB no total por submissão (limites independentes e cumulativos); limites de pixels, memória, concorrência, timeout, rate limit e tamanho de pacote ZIP devem ser definidos conforme capacidade da instância. Estes números não são aprovação definitiva. Rejeitar vídeo enviado, arquivo incompatível, extensões enganadoras, decompression bombs e metadados privados; quarentena até aprovação. Testar limites exatos e um byte acima, arquivos corrompidos, concorrência, falha de storage e exclusão.

## Tarefas operacionais

- GitHub público: atualização diária com cache persistente, último sucesso, erro não sensível, rate limit e retry/backoff limitado. Nenhum webhook ou escrita; não atualizar a cada visita. Se falhar, manter último snapshot e indicar data.
- Outbox: processamento periódico/contínuo controlado, idempotência, retry e dead-letter/estado de falha; sem duplicar envio desnecessariamente.
- Retenção: defina prazos em `/admin/retencao` e publique a política de privacidade no CMS para ativar o descarte periódico por categoria. A tarefa usa os prazos cadastrados, respeita suspensões e registra contagens de exclusão. O SQLite usa `secure_delete` para gravações novas. A recuperação reaplica exclusões a partir da fonte autoritativa.
- Backup: diário, automatizado, consistente e com cópia externa protegida. Usar mecanismo de backup online SQLite suportado ou parada coordenada; não copiar somente arquivo principal aberto com WAL ativo. Criar manifesto de versão do app/schema, data, hashes, referências/objetos e configurações não secretas; coordenar snapshot de mídia e banco para evitar referências órfãs. Externo em domínio de falha separado, cifrado, acesso mínimo, verificação de integridade e retenção configurável conforme política. Segredos/chaves de recuperação sob procedimento separado; não armazenar chave de decifração no mesmo pacote. Registrar sucesso somente após validar cópia externa, registrar falha e alertar responsáveis.
- Evitar duplicidade de jobs após restart, impedir execuções concorrentes perigosas e não bloquear servidor durante trabalho longo. Parâmetros de execução e evidência visíveis apenas a responsáveis autorizados.

### Alertas no painel

O administrador encontra os sinais em `/admin#operacao` e pelo link na central de solicitações. Cada serviço tem um sinal persistente. Uma verificação bem-sucedida encerra o alerta; o painel não envia e-mails de operação. A fila de e-mail continua exibindo entregas e falhas somente para quem tem acesso à solicitação correspondente.

| Sinal | Disparo e ação do operador |
| --- | --- |
| Backup | Falha na última execução, autoridade indisponível ou execução interrompida por mais de quatro horas. Confira o volume e a etapa registrada antes de refazer o backup. |
| Backup atrasado | Após 27 horas sem uma cópia externa verificada. Confira agendamento, disponibilidade do volume e resultado da próxima cópia. |
| Armazenamento | O ciclo de 30 minutos faz uma gravação privada descartável, verifica leitura e limpeza e tenta excluir os arquivos revogados pendentes. Confira montagem, credenciais e política do bucket. |
| SMTP | Duas sondagens seguidas de configuração, TLS e autenticação falharam. A rotina de 30 minutos não envia mensagem. Use o teste controlado do painel para verificar entrega. |
| GitHub público | Falhas após três tentativas ou mais de 36 horas com cache ativo desatualizado. O catálogo usa a última resposta disponível e mostra a data. |
| Retenção | O ciclo diário falhou. Confira as políticas e a execução antes de dar o descarte por concluído. |
| Integridade | Falha do `quick_check` ou da verificação referencial diária. Isole e preserve o estado e siga a recuperação. |

Os eventos operacionais guardam o estado do serviço. Os detalhes dos casos continuam na central restrita. A janela de 27 horas admite até três horas de tolerância em relação ao ciclo diário.

## Restauração e rollback

Use o [procedimento de backup e restauração](backup.md) para a cópia manual, a tarefa diária e o ensaio em um destino isolado.

Teste periódico obrigatório em ambiente isolado; sugestão operacional inicial trimestral e após mudanças relevantes em storage/migrações/backup, sujeita a aprovação. Definir RPO/RTO, retenção, agenda, responsáveis e destino externo antes de produção.

1. Selecionar backup e manifesto válidos, verificar hash, versão e disponibilidade das chaves por processo separado.
2. Restaurar SQLite e objetos em destino isolado; aplicar migrações compatíveis, verificar integridade e referências de mídia, autorização, versão e configurações. Não enviar e-mails, OAuth real ou jobs externos durante restauração de teste.
3. Reaplicar exclusões/revogação posteriores com mecanismo protegido; garantir que dados removidos e denúncias privadas não voltem a aparecer. Validar saúde, acesso, eventos, galeria/download, conteúdo e permissões.
4. Registrar evidência, duração, falhas e ação corretiva; nunca afirmar restore testado sem execução. Para incidente real, aprovar janela de manutenção, preservar cópia do estado atual quando seguro, restaurar versão compatível e validar antes de abrir tráfego. Rollback de aplicação não implica downgrade destrutivo de schema; planejar compatibilidade ou restauração aprovada.

## Checklist de publicação

- [ ] Confirmar domínio HTTPS, proxy, convite WhatsApp, e-mail e canais oficiais.
- [ ] Registrar a OAuth App de produção e testar pedido pendente, aprovação, os três papéis, revogação e logout.
- [ ] Validar relay SMTP, storage privado escolhido e tratamento de versões e réplicas no provedor.
- [ ] Validar persistência e recuperação no Coolify. Confirmar janela, retenção, chaves e montagem externa em domínio de falha independente, com ensaio de perda da origem e retorno.
- [ ] Aprovar textos de privacidade e conduta, prazos e exceções, responsáveis pelos casos, lista de apoiadores e direitos de imagem.
- [ ] Revisar metadados no domínio real e repetir jornadas críticas com membros voluntários, dispositivos físicos e leitor de tela. Registrar e resolver as falhas encontradas.
- [ ] Obter aprovação dos mantenedores para integração, publicação e procedimento de rollback.
