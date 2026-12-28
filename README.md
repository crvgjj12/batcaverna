# Batcaverna

Aplicativo local para Windows que busca HQs no catálogo do batcave.biz, baixa edições em PDF, CBZ, CBR, EPUB, CBT ou pasta de imagens e, opcionalmente, gera uma cópia traduzida para português-BR com um CLI de agente de IA (Claude Code, Codex CLI, agy/Google AI Pro ou outro CLI compatível).

Tudo roda na sua máquina, em `http://127.0.0.1:8787`. Não há servidor central, cadastro nem telemetria.

## Baixar o `.exe`

1. Abra a aba **Releases** deste repositório e baixe `batcaverna.exe`.
2. Dê dois cliques. O app sobe em `http://127.0.0.1:8787` e abre o navegador padrão.
3. Para encerrar, feche a janela do terminal (ou `Ctrl+C`).

Requisitos:

- Windows 10/11 com **Google Chrome** instalado (o app usa um Chrome real com perfil temporário para passar pelo desafio anti-bot do batcave.biz).
- Para traduzir com IA: um dos CLIs de agente (`claude`, `codex` ou `agy`) **ou** uma chave de API; Python 3 com pip e `git` no PATH (a skill `hq-traducao-ptbr` é baixada sozinha na primeira tradução).
- Para saída CBR: WinRAR instalado (opcional).

As HQs ficam em `C:\Users\<você>\Downloads\Hqs` por padrão. Para mudar, defina `BATCAVE_PASTA_HQS`. Outras variáveis: `BATCAVE_PORT` (padrão `8787`) e `BATCAVE_NAO_ABRIR=1` (não abre o navegador ao iniciar).

## Login nas contas de IA

O Batcaverna **não pede senha nem copia tokens** e não tem um formulário de login próprio. Ele usa os CLIs oficiais — os mesmos que guardam e renovam o seu login de assinatura:

| Plano | CLI | Como entrar na aba **IA** |
| --- | --- | --- |
| Claude Pro/Max | Claude Code (`claude`) | Clique em **Entrar com Claude** — abre a janela oficial `claude auth login` (OAuth no navegador). |
| ChatGPT Plus/Pro | Codex CLI (`codex`) | Clique em **Entrar com OpenAI** — abre `codex login` (OAuth no navegador). |
| Google AI Pro | `agy` | Clique em **Entrar com Google** — abre `agy login` (OAuth no navegador). |
| Qualquer um | — | Alternativa: cole uma **chave de API** no campo do provedor (cobrança por uso, não usa o plano). |

O app mostra o status de cada provedor (**conectado** / **sem login**) e verifica sozinho a cada 3 segundos enquanto a janela de login está aberta. O login já existente no seu computador (`~/.claude`, `~/.codex`, `agy`) é detectado automaticamente. Tokens ficam somente com o CLI oficial; o Batcaverna nunca os exibe nem os envia para outro lugar.

Isso é o mesmo padrão usado por t3code, OpenCode, OpenBot e DeepSeek Harness: os harnesses não têm OAuth próprio para assinaturas — eles disparam o login oficial do CLI (ou leem o arquivo de credenciais local, como `~/.claude/.credentials.json` e `~/.codex/auth.json`), renovam o token e usam a assinatura; chaves de API ficam como alternativa. Em alguns casos eles chamam a API diretamente com o token da assinatura, o que pode contrariar os termos de uso da Anthropic/OpenAI/Google. Aqui a tradução continua rodando pelos CLIs oficiais, então vale o contrato da sua conta com cada fornecedor.

Para chaves de API, a configuração fica em `%APPDATA%\batcave\ia.json` (somente neste computador). Para CLIs personalizados, informe comando e argumentos com os marcadores `{prompt}`, `{trabalho}`, `{skill}`, `{hqs}` e `{modelo}`.

### API compatível (estilo DeepSeek Harness)

O botão **Adicionar API compatível** (ou o campo **Tipo** dos provedores existentes) cria um provedor HTTP com Provider ID, nome de exibição, protocolo (**OpenAI Chat Completions**, **OpenAI Responses**, **Anthropic Messages** ou **Gemini API**), Base URL, chave e lista de modelos (com **Buscar modelos disponíveis** e **Adicionar modelo**). A chave fica só no `ia.json` local e nunca volta para o navegador.

Nesse tipo, a tradução não usa CLI de agente: o Batcaverna extrai as páginas com a skill `hq-traducao-ptbr`, envia cada página original + grade de coordenadas ao modelo de visão, monta o `hq.json` e renderiza o PDF `[PT-BR]` com `render_hq.py`. A qualidade das coordenadas depende do modelo escolhido (use um modelo com visão).

### Testar resposta e ajuda de configuração

Cada provedor da aba **IA** tem o botão **Testar resposta**, que pergunta `Qual é o nome do Vilão em Vingadores: Ultimato?` e considera correto quando a resposta cita `Thanos`. O teste usa os campos atuais do cartão (inclusive edições ainda não salvas) e, se o campo de chave estiver vazio, usa a chave já salva. Ele não salva configuração nem traduz páginas: em CLIs roda em uma pasta temporária, e em APIs envia apenas texto (o modelo escolhido precisa responder; para traduzir ele também precisa aceitar imagens). O limite é de 90 segundos por teste.

Cada cartão também traz **Como configurar**, com o passo a passo específico do tipo (login/CLI do agy, Claude Code, Codex CLI, CLI personalizado com placeholders ou API compatível com protocolo/Base URL/modelos).

## Preciso do cookie logado do batcave.biz?

**Não.** O app não lê o cookie nem o perfil do seu navegador pessoal e não pede login no batcave.biz. Cada sessão abre um Chrome real com perfil temporário (`%TEMP%\batcave_chrome_*`), resolve o desafio anti-bot do próprio site e apaga o perfil ao encerrar. Por isso não é preciso colar cookie, senha ou token do site nas configurações.

Se o batcave.biz mudar o mecanismo anti-bot ou passar a exigir conta para ler, isso precisará ser ajustado no código (abra uma issue).

## O que dá para fazer

- **Buscar**: digite o título original em inglês (o app traduz nomes conhecidos como Homem-Aranha → Spider-Man).
- **Série**: escolha as edições, formato (PDF, CBZ, CBR, EPUB fixo, CBT ou pasta PNG/JPG) e qualidade (Alta, Média ou Leve).
- **Folhear**: prévia das páginas direto no app antes de baixar.
- **Traduzir para PT-BR**: opção para PDF, executada pela skill `hq-traducao-ptbr` no CLI escolhido; gera `… [PT-BR].pdf` ao lado do original.
- **Pilha**: fila de downloads com progresso, tamanho estimado e espaço livre em disco.
- **Biblioteca**: lista o que já está na pasta, com leitor para PDF, CBT, CBZ e pasta de imagens.
- **Acompanhando**: edições de séries que você marcou para acompanhar.

Links do batcave.biz são validados (`https://batcave.biz` / `https://img.batcave.biz`) e o servidor escuta apenas em `127.0.0.1`.

## Rodar do código-fonte

Pré-requisitos: Go (versão do `go.mod`), Node.js 22+ e Chrome.

```powershell
cd web
npm ci
npm run build
cd ..
go test ./...
go build -ldflags "-s -w -X main.versao=v0.1.0" -o batcaverna.exe .
.\batcaverna.exe
```

O frontend React/Vite é embutido no `.exe` via `go:embed` (`web/dist`); por isso o build do frontend precisa vir antes do `go build`. Para desenvolver a interface com recarga:

```powershell
# terminal 1
$env:BATCAVE_NAO_ABRIR="1"; go run .
# terminal 2
cd web
npm run dev   # http://localhost:5173, proxy /api para 8787
```

## Criar o repositório público no GitHub

O workflow `.github/workflows/ci.yml` roda `go vet`, `go test` e gera `batcaverna.exe` a cada push; em tags `v*` ele anexa o `.exe` a uma Release.

```powershell
git init -b main
git add .
git commit -m "Batcaverna: app local de HQs com download e traducao PT-BR"
# crie o repositório público e envie (requer GitHub CLI autenticado):
gh repo create batcaverna --public --source=. --remote=origin --push
# para publicar uma versão com .exe:
git tag v0.1.0
git push origin v0.1.0
```

Não estão versionados: `*.exe`, `web/node_modules/`, `work/`, `skills/` e arquivos de configuração locais. Antes de tornar público, confira que você não deixou chaves em `%APPDATA%\batcave\ia.json` (o arquivo fica fora do repositório) nem caminhos pessoais em arquivos novos.

## Aviso

Projeto pessoal, sem vínculo com batcave.biz, Marvel, DC ou os fornecedores de IA citados. Use apenas conteúdo que você tenha direito de acessar e respeite os termos de uso de cada serviço.
