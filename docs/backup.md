# Backup e restauração

Atualizado em 05/12/2026.

## Configuração

| Variável | Finalidade |
| --- | --- |
| `BACKUP_LOCAL_DIR` | Diretório exclusivo para cópias locais e arquivos transitórios. O aplicativo cria o diretório se necessário. |
| `BACKUP_EXTERNAL_DIR` | Diretório já existente em um volume independente que sobreviva à perda do servidor. Precisa permitir criação, sincronização de arquivos e diretórios, link físico, substituição atômica e bloqueio exclusivo do SQLite. |
| `BACKUP_KEY` | Chave aleatória de 32 bytes em Base64, exclusiva do ambiente e guardada separadamente. É necessária para abrir as cópias e a autoridade externa. |
| `BACKUP_HOUR` | Hora do ciclo em `America/Sao_Paulo`, de `0` a `23`. O padrão é `3`. |
| `BACKUP_RETENTION_DAYS` | Prazo para os arquivos `.crdb` do aplicativo, entre `0` e `3650` dias. O padrão `0` mantém as cópias até os mantenedores aprovarem a política. A autoridade viva não expira com as cópias. |

Reserve os diretórios para este serviço. No Coolify, monte o externo em domínio de falha independente de SQLite, mídia e backup local. Use uma subpasta que só exista com o volume externo montado. O aplicativo rejeita diretórios contidos uns nos outros e verifica a identidade da montagem durante a operação. A independência física, a persistência do `fsync` e a aplicação das travas pela infraestrutura precisam ser homologadas no destino escolhido.

## Autoridade externa

Com backup configurado, a inicialização vincula o SQLite à autoridade `cricidev-recovery.crds` do volume externo. Ela guarda somente o necessário para reconciliar uma cópia antiga, incluindo identificadores de acesso e de solicitações, revisões públicas vigentes, revogações de mídia, remoções e prazos já aplicados. A projeção cifrada exclui sessões, endereços, conteúdo, contatos e relatos.

Uma transação que altera esse estado só pode confirmar após gravar e sincronizar `cricidev-recovery.pending` externamente. O worker consolida a projeção após a confirmação do SQLite e remove o marcador somente após a nova gravação durável. O worker também roda quando `SITE_JOBS_DISABLED=1`. Em parada normal, o aplicativo tenta concluir a sincronização antes de soltar a trava. Se o volume falhar antes da confirmação, o SQLite recusa a transação. Se a sincronização ficar pendente, a operação aparece no painel e a restauração é bloqueada.

Use a montagem viva que recebeu as últimas alterações. A cifra autentica os arquivos e a geração permite rejeitar uma autoridade anterior ao backup. A reversão de **todo o volume externo**, incluindo autoridade e marcador, exige proteção do provedor e controles operacionais de acesso. Uma cópia antiga autêntica do volume não comprova que contém as alterações posteriores.

O processo ativo mantém bloqueio exclusivo no volume externo. Quando a autoridade contém uma intenção pendente e o servidor original sobreviveu, reinicie com o mesmo banco e a mesma montagem. O aplicativo só consolida a pendência se a geração confirmada no SQLite corresponder à intenção. Se o banco ou a autoridade se perderem, ou as gerações divergirem, preserve a evidência, mantenha o destino sem tráfego e encaminhe a reconstrução dos registros de exclusões e permissões aos mantenedores. A configuração de backup não deve ser retirada de um SQLite já vinculado, nem o banco ativo substituído por uma cópia ou editado por ferramentas que não usem o guardião de commits.

## Cópias automáticas e manuais

O ciclo diário roda na instância ativa. O painel só contabiliza como verificada a cópia externa relida com mesmo tamanho e SHA-256. Se a transferência externa falhar, a cópia local cifrada permanece disponível e a rotina tenta novamente a partir de 30 minutos, até quatro tentativas no mesmo ciclo. Uma falha de retenção de arquivos aparece como alerta separado da verificação da cópia.

O pacote contém snapshot consistente do SQLite, objetos de mídia ainda participantes do inventário, versão do aplicativo e do schema e hashes. Guarde a chave do backup, a chave de SMTP e as credenciais de armazenamento em segredos separados dos dados. O snapshot SQLite transitório fica em pasta privada `.snapshot-*` e é removido ao término. A próxima cópia limpa arquivos de trabalho de backup com mais de quatro horas. Após interrupção de uma restauração, confirme a ausência de processo em execução e inspecione o diretório exclusivo antes de remover resíduos `.restore-*` ou objetos incompletos.

Para a cópia manual, pare a aplicação com encerramento normal. Execute o binário com os mesmos volumes e chaves a partir da raiz do projeto ou pela imagem Docker.

```sh
go run ./cmd/site backup
```

O nome mostrado corresponde ao arquivo cifrado no diretório externo. Preserve a captura feita pelo aplicativo quando o banco usar WAL.

## Restauração isolada

1. Garanta que o processo original parou e preserve a montagem externa autoritativa atual. Use uma cópia `.crdb` e obtenha `BACKUP_KEY` por canal protegido. Um volume sem projeção, com marca pendente, com autenticação inválida ou de outra instalação bloqueia a restauração antes de gravar mídia no destino.
2. Prepare um banco novo em diretório separado dos dados ativos e da autoridade. Reserve um destino vazio para mídia. Em armazenamento local, use `RESTORE_MEDIA_DIR`, com padrão na subpasta `media` ao lado do banco. Em S3/R2, configure `RESTORE_MEDIA_S3_BUCKET`, `RESTORE_MEDIA_S3_PREFIX` e, se necessário, `RESTORE_MEDIA_S3_ENDPOINT`. Monte as credenciais isoladas em `MEDIA_S3_*`.
3. Execute com o diretório externo original e a chave já injetada no processo.

```sh
BACKUP_EXTERNAL_DIR=/externo/autoridade-atual \
RESTORE_MEDIA_DIR=/recuperacao/midia \
go run ./cmd/site restore /externo/autoridade-atual/cricidev-COPIA.crdb /recuperacao/site.sqlite
```

4. O comando verifica a cópia, migra o SQLite isolado e reaplica remoções, revogações, retenção e permissões autoritativas. Publicações que já não correspondem à revisão pública confirmada voltam sem publicação. O comando exige login novo e descarta e-mails administrativos, sessões, notificações, a fila antiga de e-mail e pedidos de acesso pendentes. A recuperação de uma cópia anterior à autoridade exige que ela conste como verificada na autoridade atual e descarta o analytics bruto anterior ao histórico de retenção.
5. Suba uma instância isolada para inspecionar. Configure `DB_PATH`, `MEDIA_DIR` ou `MEDIA_S3_*` com os destinos recuperados e use `SITE_JOBS_DISABLED=1`. Deixe as variáveis de backup vazias durante a primeira inspeção. Restrinja o acesso, mantenha credenciais reais fora do ensaio e confirme `/health`, integridade do SQLite, papéis, atribuições restritas, histórico público, URL previamente removida e download autorizado.
6. Se os mantenedores aprovarem a retomada, coordene a troca controlada de ambiente. A restauração cria uma instalação com identidade de recuperação nova. Prepare um volume externo novo e uma chave independente, valide a primeira cópia e registre a retirada operacional da autoridade anterior. Uma autoridade retirada não deve ser usada para autorizar que conteúdo ou permissões antigos voltem a público.

Registre a data, versão, tempos de cópia e restauração, resultado, referência aos testes e ações corretivas. Defina a frequência dos ensaios com os mantenedores. A sugestão inicial é trimestral e após alteração relevante de schema, retenção ou armazenamento. [Operação e implantação](operations.md)
