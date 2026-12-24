# Kotequalizzer

Equalizador para headset no Windows, feito para jogar, principalmente Counter-Strike 2. Um único `.exe`: dois cliques e ele abre.

![Tela de equalização do Kotequalizzer](docs/equalizar.png)

## Baixar

**[Baixar o Kotequalizzer para Windows](../../releases/latest/download/Kotequalizzer.zip)**

Extraia o `.zip` e dê dois cliques no `Kotequalizzer.exe`. Não precisa instalar.

## O que ele faz

- **Equalizador paramétrico** com uma tela em cores de espectro: arraste os pontos, mude a largura com a roda do mouse, ajuste fino pelo teclado.
- **Presets prontos**: CS2 Passos, CS2 Equilibrado, CS2 Conforto, Imersão, Música, Voz e chat, Grave forte. Você salva os seus.
- **Foco em passos**: uma camada por cima de qualquer preset que realça os passos e tira o grave de bomba e AWP.
- **Troca automática quando o CS2 abre**, e de volta quando fecha. Serve para qualquer jogo.
- **Um preset por saída de som**: o fone volta para o preset dele quando você o conecta, e o notebook usa o Plano ou o preset que você escolher.
- **Treino de direção**: passos de um lado aleatório para você acertar de onde vieram.
- **Configuração de áudio do CS2**: gera um `.cfg` só de áudio e grava na pasta do jogo.
- Pré-amp automático contra distorção, balanço, largura estéreo, limite de volume, tom de teste e ruído rosa.

| CS2 | Presets | Som (tema escuro) |
|---|---|---|
| ![Aba CS2](docs/cs2.png) | ![Aba Presets](docs/presets.png) | ![Aba Som no tema escuro](docs/som-escuro.png) |

## Primeira vez

1. Abra o `Kotequalizzer.exe`. Se o Windows mostrar **"O Windows protegeu o computador"**, clique em **Mais informações** e depois em **Executar assim mesmo**. O aviso aparece porque o programa não tem assinatura digital paga.
2. Na aba **Conexão**, clique em **Instalar o Equalizer APO**. Ele baixa do site oficial e instala; o Windows pede permissão de administrador.
3. No Configurator do Equalizer APO, marque o seu headset (e os alto-falantes, se quiser um preset para eles), clique em OK e reinicie o PC.
4. Abra o Kotequalizzer de novo e clique em **Fazer backup e ativar**.

O som equalizado continua valendo com o app fechado. Abra o app só para mudar alguma coisa.

## Como funciona

- Quem muda o som é o [Equalizer APO](https://sourceforge.net/projects/equalizerapo/), gratuito. O Windows não deixa um programa comum mexer no som do sistema inteiro; o APO entra no caminho do áudio e o Kotequalizzer grava a configuração dele.
- O `.exe` abre um servidor só neste PC (`127.0.0.1`, porta aleatória) e mostra o app numa janela do Microsoft Edge. Cada abertura gera um código de acesso novo, e o servidor fecha sozinho quando a janela fica fechada por uns minutos.
- Ele só lê e grava em três lugares: a pasta `config` do Equalizer APO, os dados do app em `%APPDATA%\EqualizadorHeadset` e o arquivo `kotequalizzer_audio.cfg` na pasta do CS2.
- Na primeira ativação, o `config.txt` original do APO é guardado como `config.antes-do-app.txt`. O botão **Voltar ao config antigo** restaura.
- Erros ficam em `%TEMP%\kotequalizzer.log`.

## Compilar

Precisa do [Go](https://go.dev/dl/) 1.24 ou mais novo.

```bat
build.bat
```

Ou, de qualquer sistema:

```sh
./build.sh
```

O ícone e o manifesto do Windows já vêm prontos em `rsrc_windows_amd64.syso`. Para gerar de novo a partir de `kotequalizzer.rc`, use o `windres` do MinGW.

| Arquivo | O que é |
|---|---|
| `index.html` | A interface inteira (HTML, CSS e JavaScript num arquivo) |
| `main.go` | Servidor local, instalação do Equalizer APO e acesso aos arquivos |
| `audio.ps1` | Lê a saída de som padrão do Windows e avisa quando ela muda |
| `sys_windows.go` | Partes só do Windows: abrir a janela, esconder consoles |
| `sys_other.go` | Usado só para testar fora do Windows; não entra no `.exe` |

## Aviso

Projeto pessoal, sem ligação com a Razer, a Valve ou o autor do Equalizer APO. Os presets são pontos de partida, não medições de um fone específico.

## Licença

[MIT](LICENSE)
