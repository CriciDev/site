# Backup e restauração

Atualizado em 05/12/2026. O procedimento vale para a versão da plataforma comunitária e precisa de homologação com a infraestrutura escolhida pelos mantenedores.

## Configuração

| Variável | Finalidade |
| --- | --- |
| `BACKUP_LOCAL_DIR` | Diretório persistente reservado para a cópia local. O aplicativo cria o diretório se necessário. |
| `BACKUP_EXTERNAL_DIR` | Diretório já existente em um volume externo, montado em domínio de falha independente. Use um subdiretório presente somente quando o volume estiver montado. O destino precisa permitir criação, hard link e sincronização de arquivos. |
| `BACKUP_KEY` | Chave de 32 bytes codificada em Base64, guardada em segredo separado dos volumes e das cópias. |
| `BACKUP_HOUR` | Hora do ciclo diário em `America/Sao_Paulo`, de `0` a `23`. O padrão é `3`. |
| `BACKUP_RETENTION_DAYS` | Quantos dias manter os arquivos do aplicativo, entre `0` e `3650`. O padrão `0` deixa o descarte automático desativado enquanto a política aguarda aprovação. |
| `BACKUP_ERASURE_DB` | Caminho do SQLite autoritativo mais recente, usado exclusivamente pelo comando de restauração para reaplicar exclusões e permissões. |

No Coolify, monte os destinos como volumes separados e injete a chave como segredo. A rotina roda dentro da instância ativa. Acompanhe o resultado no painel administrativo. A execução confirmada inclui cópia externa e leitura de volta com comparação de tamanho e SHA-256. Quando a cópia externa falha, o painel indica falha e a cópia local cifrada permanece disponível. A rotina tenta novamente depois de 30 minutos, com até quatro tentativas no ciclo diário.

O arquivo cifrado contém um snapshot consistente do SQLite, os objetos referenciados que ainda integram o acervo, o manifesto, identificadores de revisão da aplicação, versão do schema e hashes. Mantenha separadas a chave do backup, a chave do SMTP e as credenciais para abrir a configuração de mídia. O snapshot transitório em disco fica em uma pasta privada `.snapshot-*` e é removido ao término. Após encerramento abrupto, confira a ausência de execução ativa e descarte sob acesso restrito eventuais pastas transitórias, conforme a política de retenção.

## Cópia manual

Use os volumes e segredos do ambiente autorizado e execute o binário a partir da raiz do projeto ou use a imagem de aplicação com os mesmos volumes configurados. Para uma cópia manual, prefira janela de manutenção com as escritas de mídia suspensas.

```sh
go run ./cmd/site backup
```

O nome apresentado identifica o arquivo cifrado no diretório externo. O comando só confirma a cópia após a leitura de volta. Nunca use arquivo principal do SQLite copiado sozinho como fonte de recuperação quando o banco estava em WAL.

## Restauração isolada

1. Separe o backup, as chaves por canal protegido e um SQLite autoritativo íntegro com o estado mais recente disponível de exclusões, direitos e permissões. Preserve esse estado durante a janela de recuperação. Se a fonte estiver indisponível ou incompleta, mantenha a restauração fora de tráfego até os responsáveis reconciliarem as exclusões.
2. Prepare destino vazio, exclusivo da recuperação. Use um banco novo em diretório separado. `RESTORE_MEDIA_DIR` aponta para o volume novo e o padrão é a subpasta `media` ao lado do banco de destino. Para objetos S3/R2, indique um destino isolado por `RESTORE_MEDIA_S3_BUCKET`, `RESTORE_MEDIA_S3_PREFIX` e, se necessário, `RESTORE_MEDIA_S3_ENDPOINT`. Use as credenciais de homologação na configuração `MEDIA_S3_*`. Mantenha OAuth, SMTP e os demais jobs desativados na primeira inspeção do ambiente restaurado.
3. Injete a chave de backup no processo. Execute o comando abaixo com os caminhos do ambiente isolado.

```sh
BACKUP_ERASURE_DB=/autoridade/estado-atual.sqlite \
RESTORE_MEDIA_DIR=/recuperacao/midia \
go run ./cmd/site restore /externo/cricidev-COPIA.crdb /recuperacao/site.sqlite
```

4. Antes de iniciar o serviço isolado, confira a versão de schema reportada e a integridade das referências. O comando aplica exclusões de conteúdo, mídia, solicitações e analytics registradas na fonte autoritativa, mantém as permissões atuais para solicitações restritas, invalida sessões administrativas recuperadas e descarta a fila de envio antiga. Arquivos já existentes não são sobrescritos.
5. Suba a aplicação no destino isolado com `MEDIA_DIR` e `MEDIA_S3_*` apontando para os destinos usados na restauração. Mantenha jobs externos desativados. Valide `/health`, autorização, evento, galeria e downloads permitidos. Verifique que links de registros removidos e acessos revogados continuam bloqueados. Registre data, versão, duração, erro ou sucesso e ação corretiva. Mantenha o destino fora de tráfego público até aceite e aprovação dos responsáveis.

Repita o ensaio na periodicidade definida pelos mantenedores e após alterações significativas no schema ou no armazenamento. A sugestão inicial é trimestral. Use o mesmo comando em uma tarefa do ambiente de homologação com volumes exclusivos ou em um ensaio manual acompanhado. A validação local usa SQLite em WAL, objetos de teste e diretórios temporários. A montagem externa, a recuperação com credenciais de S3/R2, a política de descarte e as metas de recuperação dependem do ambiente real.
