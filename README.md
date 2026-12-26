<img src="assets/icon.svg" width="64" height="64" alt="">

# SaveSync BR

[Baixar SaveSync BR 0.2 para Windows x64](https://github.com/nextestudios/SaveSyncBR/releases/download/v0.2.0/SaveSyncBR.exe) · [Notas da versão e SHA-256](https://github.com/nextestudios/SaveSyncBR/releases/tag/v0.2.0)

Aplicativo local para Windows x64 baseado em [SaveSyncPSPC](https://github.com/DIYTechnologist/SaveSyncPSPC/tree/a8795ea9c4b92f635a7ae9acbc426662c92555f2). A versão 0.2 mostra usuários e saves do console mesmo sem cadastro no PC. Usa o cliente Garlic, o navegador de pastas e a escrita atômica da base. Mantém os comandos originais separados.

## Consultar o PS5

Em **Conectar PS5**, informe o endereço HTTP do Garlic e clique em **Buscar saves**. O painel lista os saves internos de PS5 agrupados pelo ID do título. Clique no jogo para abrir os slots. Filtre por usuário ou procure pelo nome, ID ou slot. Em **Origem**, consulte também PS4, backups e USB. **Atualizar** lê as listas novamente, sem montar slots. A variável de ambiente opcional `SAVESYNC_GARLIC` permite abrir a interface já consultando o endereço escolhido.

Quando o Garlic não envia o nome, o app consulta localmente o índice [PlayStation-Titles de andshrew](https://github.com/andshrew/PlayStation-Titles) sob [licença MIT](internal/central/web/titles-license.txt). Para reconstruir o índice público, execute `python scripts/titles.py`. Os nomes inferidos servem apenas para consulta. A transferência continua exigindo confirmação do título pelo Garlic.

## Primeiro uso

1. Abra **SaveSyncBR.exe** e mantenha a janela do terminal aberta. O navegador abre em [127.0.0.1 na porta 8766](http://127.0.0.1:8766/). Feche o terminal para encerrar.
2. Escolha um dos seis perfis ou **Adicionar jogo**. Se houver várias pastas, confira a conta e os horários. Para cadastrar uma segunda edição, use **Adicionar jogo** e escolha outra pasta ou origem. O executável é opcional e nunca é iniciado pelo app.
3. Escolha a pasta que contém os saves, com o jogo fechado e a sincronização da loja concluída. Em Crimson Desert, escolha a pasta da conta com as subpastas de slots. A loja é apenas uma identificação. Para Game Pass e outras lojas, formatos próprios podem exigir conversão adicional.
4. Clique em **Criar backup**. Confira os arquivos do ZIP antes de modificar um save. A biblioteca e os ZIPs ficam em `%APPDATA%\SaveSyncBR`. Remover um cadastro mantém os backups no disco, na pasta `backups\<id>`. Cada pasta aceita até 4096 arquivos e 512 MiB, sem links internos.

## Escopo dos perfis

| Perfil | Arquivos reconhecidos para troca experimental |
| --- | --- |
| Crimson Desert | Par `save.save` e `lobby.save` por slot. O destino deve conter os mesmos nomes ou suas versões sem extensão. |
| Phantom Blade Zero | `PBZSaveGame.sav` para o mesmo nome com ou sem extensão. |
| CONTROL Resonant | Grupos com prefixo `slot-N_` e partes correspondentes no console sem o prefixo. Grupos incompletos bloqueiam a cópia. |
| PRAGMATA, The Blood of Dawnwalker, 007 First Light e outros jogos | Cadastro, inspeção e backup local. |

## Conferir uma transferência

O envio experimental copia o conteúdo sem convertê-lo internamente. A compatibilidade de versões, DLCs, conta e formato precisa ser verificada no jogo. A listagem de usuários e saves foi verificada em um PS5 físico com firmware 14.42. Os testes de transferência usaram arquivos fictícios e um Garlic simulado. A sincronização automática ainda não está disponível.

1. Preserve cópias independentes dos dois lados. No PS5, crie um slot de teste e faça um backup completo pelo Garlic. Feche o jogo nas duas plataformas. Não faça operações simultâneas no Garlic.
2. Em **Conectar PS5**, informe o endereço HTTP do Garlic Save Manager na rede local. Escolha o slot do PC, o jogo, o usuário e o slot do PS5. Um ID PPSA opcional no cadastro restringe os destinos.
3. **Comparar e enviar** abre a prévia. Nomes parecidos não garantem que o jogo vai aceitar os dados. Se houver divergência, feche a prévia. **Confirmar envio** verifica novamente os dados, cria ZIPs da origem e dos arquivos que serão substituídos e só então grava os arquivos diferentes no console. A prévia expira em três minutos.
4. Se a escrita ou a releitura falhar, o programa tenta repor os arquivos afetados. Uma interrupção pode deixar o slot incompleto. Em caso de dúvida, use o backup completo do Garlic antes de jogar. Os ZIPs do app contêm arquivos de jogo, não uma imagem completa do console.
5. **PS5 → ZIP do PC** exporta os arquivos correspondentes com os caminhos do PC. Extraia primeiro em pasta separada e confira o resultado. O aplicativo nunca instala arquivos sobre o progresso do PC.

## Compilação e licença

Use Go 1.26.5 ou superior na raiz do projeto.

```powershell
go test ./...
go vet ./...
go build -trimpath -ldflags "-s -w" -o bin/SaveSyncBR.exe ./cmd/central
```

As opções `-abrir=false`, `-porta=8766` e `-dados=<pasta>` controlam a inicialização. O serviço escuta apenas no loopback. A interface é incorporada ao executável. O código novo está em `cmd/central` e `internal/central`.

Base de DIYTechnologist sob [AGPL-3.0](LICENSE). Consulte o [README original](README.upstream.md) para os comandos originais e as notas do autor. A lista de perfis da interface brasileira é independente da lista do mecanismo original.
