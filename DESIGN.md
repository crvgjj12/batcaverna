---
name: Batcaverna
colors:
  fundo: "#ECE6D6"
  superficie: "#F6F2E7"
  rebaixo: "#E3DCCB"
  tinta: "#151517"
  tinta-2: "#4E4A42"
  tinta-3: "#6B665B"
  linha: "#CFC8B7"
  linha-forte: "#151517"
  acao: "#B3261E"
  acao-texto: "#FFFDF7"
  marca: "#F2CC3B"
  ok: "#1F6B45"
  alerta: "#8A5A00"
  erro: "#A3211A"
  dark-fundo: "#151517"
  dark-superficie: "#1F1E1C"
  dark-tinta: "#ECE6D6"
---
# Design System: Batcaverna

## 1. Atmosfera
Sebo de gibis: papel de imprensa, tinta preta e uma única cor de ação (vermelho). A interface é uma área de trabalho (catálogo, série, biblioteca), não uma página de apresentação. Sem vidro, sem neon, sem gradientes. Voz direta em português, títulos de tela em caixa-alta com Archivo no eixo de largura estreito e peso máximo.

Travas: só a família Archivo (variável, eixo `wdth`); Anton removido. Vermelho só em ação primária e seleção; amarelo só na aba ativa (sublinhado) e no selo "N NOVAS". Sem emoji como ícone; um único conjunto de ícones SVG traço 2.

Temas: claro (padrão, papel) e escuro automático por `prefers-color-scheme: dark` (tinta e papel invertidos).

## 2. Cores e papéis
| Token | Claro | Escuro | Papel |
|---|---|---|---|
| `--fundo` | `#ECE6D6` | `#151517` | Fundo da página |
| `--superficie` | `#F6F2E7` | `#1F1E1C` | Painéis, pilha, opções |
| `--rebaixo` | `#E3DCCB` | `#2A2825` | Edição já baixada, faixas |
| `--campo` | `#FFFDF7` | `#242220` | Campos e botão secundário |
| `--tinta` | `#151517` | `#ECE6D6` | Texto e bordas fortes |
| `--tinta-2` | `#4E4A42` | `#C4BEAF` | Texto secundário |
| `--tinta-3` | `#6B665B` | `#A9A394` | Legendas (mín. 13px) |
| `--linha` | `#CFC8B7` | `#3A3834` | Divisores |
| `--linha-forte` | `#151517` | `#ECE6D6` | Barra superior e contornos |
| `--acao` | `#B3261E` | `#C4302A` | Única cor de ação (6,4:1 com `--acao-texto`) |
| `--acao-hover` | `#8F1D17` | `#D94236` | Hover/pressionado da ação |
| `--acao-texto` | `#FFFDF7` | `#FFFDF7` | Texto sobre ação |
| `--marca` | `#F2CC3B` | `#F2CC3B` | Selo "novas" e indicador de aba ativa |
| `--ok` | `#1F6B45` | `#6FCF9A` | Status concluído |
| `--alerta` | `#7A5200` | `#F2CC3B` | Aviso de espaço/idioma |
| `--erro` | `#A3211A` | `#FF8A7A` | Erros |

Contraste verificado: tinta sobre fundo 14,6:1; tinta-2 sobre fundo 7,3:1; ação com texto claro 6,4:1; marca com tinta 11,7:1.

## 3. Tipografia
- **Archivo Variable** (`font-stretch` 62%, peso 900): títulos de tela (caixa-alta) e logotipo.
- **Archivo Variable** (`font-stretch` 75%, peso 700/800): cabeçalhos de seção, títulos de card, botões.
- **Archivo Variable** (`font-stretch` 100%, peso 400–600): corpo 16px (mínimo 13px em legendas e metadados).
- Escala: 13, 14, 16, 18, 22, 28, 36 px. Números de progresso e contadores com `font-variant-numeric: tabular-nums`.
- Caixa-alta só no logotipo, no título de tela e em rótulos curtos (kicker/tabela).

## 4. Componentes
- **Botão primário:** vermelho, borda 2px `--tinta`, texto claro, sombra dura 4px, altura mínima 44px (48px na ação principal), pressiona 3px.
- **Botão secundário:** fundo `--campo`, borda 2px `--linha-forte`, texto tinta; hover `--rebaixo`.
- **Link-ação:** sublinhado, alvo 44px, sem cor de ação fora de foco.
- **Campo:** altura 44px, borda 2px, raio 2px, fundo `--campo`, foco 2px `--acao` com offset 2px.
- **Painel/card:** borda 1–2px `--linha`/`--linha-forte`, raio 2px; sem card dentro de card.
- **Selo:** retângulo 2px de raio, 11–12px, caixa-alta; `--marca` apenas para "novas"; `--rebaixo` para `[PT-BR]`/estado.
- **Edição:** quadrado 72×64 (mín. 44px de alvo), número grande; marcada em vermelho, já baixada em `--rebaixo` com texto `--tinta-2`.
- **Pilha:** coluna fixa à direita no catálogo (≥1080px), gaveta acessível pelo botão "Pilha" em qualquer tela e no celular.
- **Gaveta/modal:** fundo escurecido, foco preso, Esc fecha, foco volta ao gatilho.
- **Estado vazio:** título curto + caminho da pasta/ação, sem ilustração decorativa.

## 5. Layout
- Contêiner principal `max-width: 1240px`, margem lateral 16 → 32px; grade do catálogo `minmax(0,1fr) 320px` (≥1080px).
- Base de espaço 4/8px; seções separadas por 32–40px.
- Barra superior escura `56px`, abas com indicador amarelo na ativa; caminho da pasta à direita.
- Série: capa 200px + dados; grade de edições com colunas `repeat(auto-fill, minmax(72px, 1fr))`; barra inferior fixa com resumo e ações.
- Biblioteca: lista de séries à esquerda (1fr) e leitor à direita (360px) em ≥1100px; no celular o leitor vira painel abaixo/modal.
- Movimento: 120–180ms ease-out; tudo desligado em `prefers-reduced-motion`.

## 6. Regras daqui pra frente
### 6.1 Moldura igual em toda tela
Barra superior escura com logo, abas (Buscar, Biblioteca, Acompanhando), Pilha (quando há itens) e caminho `~` da pasta. Título de tela em caixa-alta com subtítulo curto e controles à direita; no celular descem.
### 6.2 Miolo diferente em cada tela
| Tela | Estrutura dominante | Por quê |
|---|---|---|
| Início/Catálogo | Bloco de busca + grade de capas 2:3 + coluna fixa "Sua pilha" | Achar e empilhar sem sair da busca |
| Série | Capa/dados + painel de opções + grade de edições + barra fixa | Escolher edições e ver o custo antes de baixar |
| Biblioteca | Lista de séries por filtro + leitor lateral | Ler o que já está na pasta |
| Acompanhando | Lista de séries seguidas com selo de novas | Voltar direto ao que interessa |
| IA | Formulário de provedores com estado de instalação | Configurar sem perder edições |
### 6.3 Números
Estimativa de tamanho e espaço livre sempre visíveis na pilha; progresso em % e barra; contadores de edições/selecionadas em `tabular-nums`.
### 6.4 Cards
Borda, sem sombra (sombra dura só no botão primário). Um único bloco cheio em `--acao` por tela (botão principal).
### 6.5 Imagem e ícones
Ilustração da caverna em SVG próprio na busca (sem personagens de editoras); capas reais via `/api/capa`; ícones do conjunto interno.
### 6.6 Pouco texto
Rótulos curtos, sem parágrafos explicativos onde caiba um rótulo ou botão.
### 6.7 Acessibilidade e responsivo
AA nos dois temas; leitura ≥ 13px (corpo 16px); sem rolagem horizontal em 360px; alvos ≥ 44px; foco visível 2px; foco preso em gaveta/modal; `aria-live` para busca, fila e leitor; `prefers-reduced-motion`.
### 6.8 Estrutura dominante de cada tela
Ver tabela 6.2.

## 7. Rotina de verificação visual
1. `node <pasta-da-skill-cara-propria>/scripts/varredura.mjs .` sem ERRO.
2. Subir o app (`batcaverna.exe`), abrir no navegador (teste em `BATCAVE_PORT=8788` com pasta temporária).
3. Abrir as telas mexidas em 360, 390 e 1440px, claro e escuro.
4. Rodar `scripts/medir-no-navegador.js` no console.
5. Comparar com as regras da Parte 6 e com a lista anti-IA (`referencias/10-anti-ia.md`).
6. Corrigir e repetir até não sobrar falha. Prints não vão para o repositório.
