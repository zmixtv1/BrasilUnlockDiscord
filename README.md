# BrasilUnlockDiscord

Abre o Discord por trás de uma VPN estrangeira e desconecta a VPN em seguida.

Você clica em `BrasilUnlockDiscord.exe` e ele faz tudo sozinho: escolhe um servidor VPN
que esteja no ar, conecta, confirma que seu IP público mudou de país, abre o
Discord, espera ele carregar e derruba a VPN. Não instala nada, não pede login
e não guarda nenhuma credencial.

```
  BrasilUnlockDiscord
  ──────────────────────────────────────────
  [✓] Verificando Windows
  [✓] Procurando o Discord      Discord 1.0.9253
  [✓] Consultando seu IP        189.45.xxx.xxx (BR)
  [✓] Buscando servidores       98 no ar, 5 candidatos
  [✓] Conectando à VPN          Japan - public-vpn-251
  [✓] Confirmando IP estrangeiro 219.100.xxx.xxx (JP)
  [✓] Abrindo o Discord
  [✓] Aguardando o Discord iniciar
  [✓] Desconectando a VPN
```

## Como funciona

A VPN vem do [VPN Gate](https://www.vpngate.net/), um projeto acadêmico da
Universidade de Tsukuba que publica uma lista aberta de servidores mantidos por
voluntários. A conexão usa o **cliente SSTP que já vem no Windows** — o mesmo
que fica em Configurações → Rede e Internet → VPN.

Por isso não há cadastro nem instalação: o usuário e a senha do VPN Gate são as
constantes públicas `vpn`/`vpn`, iguais para todo mundo e documentadas pelo
projeto. Não existe conta de ninguém envolvida.

A cada execução o programa baixa a lista atualizada, descarta servidores lentos,
instáveis ou lotados, e ordena o resto pela nota de saúde que o próprio VPN Gate
calcula. Como o projeto é japonês e concentra a maioria dos relays lá, o Japão
costuma vencer — mas isso emerge da qualidade medida, não de uma regra fixa.

Antes da nota de saúde vem um critério descoberto na prática: os relays do
núcleo do projeto (`public-vpn-N`) apresentam certificado válido para o domínio
`opengw.net`, enquanto boa parte dos relays de voluntários (`vpnNNNNNNNNN`)
apresenta certificado com outro nome e o cliente SSTP do Windows recusa a
conexão de imediato. Por isso os relays do núcleo têm prioridade mesmo com nota
menor — é a diferença entre conectar em 5 segundos e falhar em todos.

O servidor que funcionou fica guardado por 7 dias e é tentado primeiro na
próxima vez, o que deixa as execuções seguintes mais rápidas.

## Requisitos

- Windows 10 ou 11, 64 bits
- Discord instalado
- Conexão com a internet

Nada além disso. O executável é único e não precisa de Go, Python, Node.js,
Java nem .NET Runtime.

## Uso

Basta executar. Se quiser forçar um país específico:

```
BrasilUnlockDiscord.exe --pais US     # tenta apenas servidores dos Estados Unidos
BrasilUnlockDiscord.exe --pais JP     # tenta apenas servidores do Japão
BrasilUnlockDiscord.exe --diagnostico # testa só a VPN, sem abrir nem fechar o Discord
BrasilUnlockDiscord.exe --manter-vpn  # segura a VPN ligada até você apertar Enter
BrasilUnlockDiscord.exe --espera 40   # espera 40s pelo login do Discord (padrão 20)
BrasilUnlockDiscord.exe --verbose     # mostra o log no terminal
BrasilUnlockDiscord.exe --versao      # mostra a versão
```

O `--diagnostico` checa se a VPN está funcionando sem mexer no seu Discord: ele
conecta, mostra o país obtido e desconecta.

O `--manter-vpn` serve para descobrir **como** um bloqueio é aplicado. Se algo
funciona com a VPN ligada e para de funcionar assim que ela cai, o bloqueio é
avaliado a cada requisição. Se continua funcionando, foi decidido na abertura da
sessão — que é a premissa deste projeto. Se não funciona nem com a VPN ligada,
não depende do IP e nenhuma VPN vai resolver.

O `--espera` existe porque a janela do Discord aparece antes de ele terminar o
login. O padrão de 20 segundos cobre a maioria dos casos; se a sua conexão for
lenta, aumente.

Sem `--pais`, o programa usa o melhor servidor disponível no momento, seja qual
for o país. O Brasil (e o país do seu IP atual, se você estiver fora) é sempre
excluído — conectar no próprio país não mudaria nada.

## O que ele faz com o seu sistema

Durante a execução, cria uma agenda de conexões própria em
`%LOCALAPPDATA%\BrasilUnlockDiscord\vpn.pbk` e a passa ao `rasdial` pela opção
`/PHONEBOOK`. **A agenda de VPNs do Windows (`rasphone.pbk`) não é lida nem
modificada** — as VPNs que você já tiver configuradas ficam intocadas, e o
programa não depende do formato nem da codificação de um arquivo que não foi ele
que criou.

O arquivo é apagado ao terminar, inclusive após Ctrl+C, e sobras de uma execução
interrompida são limpas na execução seguinte.

Se o Discord já estiver aberto, ele é **fechado e reaberto**. Sem isso, executar
o Discord apenas traz a janela existente para a frente, e essa janela mantém as
conexões feitas com o IP antigo — o programa inteiro não teria efeito.

Logs ficam em `%LOCALAPPDATA%\BrasilUnlockDiscord\logs\` e são apagados após 14 dias.

## Limitações que você deve conhecer

**O comportamento pode mudar sem aviso.** A premissa do projeto — o Discord,
iniciado sob IP estrangeiro, continuar se comportando assim depois que a VPN cai
— foi **verificada na prática** e funcionou. Mas ela depende de o Discord decidir
isso na abertura da sessão, e nada impede que ele passe a reavaliar o IP a cada
requisição numa versão futura. Se um dia parar de funcionar, rode com
`--manter-vpn` para confirmar: se funcionar com a VPN ligada e falhar sem ela, foi
exatamente essa mudança.

**Os servidores são voluntários.** Podem estar lentos, lotados ou fora do ar. O
programa tenta até 5 servidores antes de desistir. Se nenhum funcionar, ele abre
o Discord com o seu IP normal e avisa — assim você nunca fica sem Discord.

Um servidor bom conecta em cerca de 5 segundos. Um servidor morto leva ~21
segundos para o Windows desistir, e o programa **espera esse tempo de propósito**:
interromper uma discagem SSTP no meio deixa a porta do adaptador presa e quebra
todas as conexões VPN da máquina até o serviço RasMan ser reiniciado. Se por
algum motivo o adaptador travar mesmo assim, o programa detecta, para de tentar
e avisa que é preciso reiniciar o computador.

**Os operadores podem manter logs.** A lista do VPN Gate informa a política de
retenção declarada por cada operador, e o programa prefere as melhores no
desempate, mas esse valor é autodeclarado e não há como verificá-lo. Não use
isto para nada que exija privacidade real.

**O SmartScreen vai reclamar.** O executável não é assinado com certificado de
code signing (custa algumas centenas de dólares por ano). Na primeira execução
em cada máquina, o Windows mostra "O Windows protegeu o computador"; clique em
**Mais informações → Executar assim mesmo**.

**Antivírus pode deixar a abertura lenta.** Alguns antivírus (Norton, por
exemplo) seguram executáveis sem reputação para análise antes de deixá-los
rodar. Medimos até 60 segundos de espera *antes* da primeira linha aparecer na
tela — o programa não travou, é o antivírus analisando. Adicionar uma exclusão
para o `BrasilUnlockDiscord.exe` resolve.

## Compilando

```
set CGO_ENABLED=0
go build -ldflags="-s -w" -o BrasilUnlockDiscord.exe ./cmd/brasil-unlock-discord
```

O projeto não tem dependências externas — apenas a biblioteca padrão do Go.

```
go test ./...
go vet ./...
```

## Estrutura

```
cmd/brasil-unlock-discord/  entrypoint
internal/app/               máquina de estados e erros
internal/vpn/               lista do VPN Gate, ranking, phonebook e discagem
internal/discord/           detecção, inicialização e acompanhamento do Discord
internal/network/           IP público e geolocalização
internal/winutil/           processos, janelas e console do Windows
internal/ui/                checklist do console
internal/logging/           log em arquivo
```

## Códigos de saída

| Código | Significado |
|---|---|
| 0 | Tudo certo |
| 2 | Não é Windows |
| 3 | Não é 64 bits |
| 4 | Discord não encontrado |
| 5 | Falha ao obter a lista de servidores |
| 6 | Nenhum servidor utilizável |
| 7 | Não foi possível fechar o Discord aberto |
| 8 | Falha ao iniciar o Discord |
| 9 | A VPN não desconectou |
