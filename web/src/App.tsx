import { useEffect, useMemo, useRef, useState } from "react";
import type { FormEvent, ReactNode, RefObject } from "react";

type Card = { titulo: string; link: string; leitor: string; capa: string; descricao: string; meta: string };
type BuscaResp = { cards: Card[]; consulta: string; aviso: string };
type Capitulo = { id: number; titulo: string };
type Serie = { titulo: string; poster: string; capitulos: Capitulo[] };
type Passo = { nome: string; estado: string; detalhe?: string };
type JobView = {
  id: string;
  titulo: string;
  status: string;
  etapa: string;
  erro: string;
  detalhe: string;
  atividade: string;
  progresso: number;
  passos: Passo[];
  log: string[];
  arquivos: string[];
  inicio: string;
  duracaoSeg: number;
};
type CapituloPedido = { id: number; titulo: string; paginas?: string; leitor?: string; serie?: string };
type Formato = "pdf" | "cbz" | "cbr" | "epub" | "cbt" | "pasta";
type Qualidade = "alta" | "media" | "baixa";
type PedidoJob = {
  leitor?: string;
  titulo: string;
  capitulos: CapituloPedido[];
  traduzir: boolean;
  provedor?: string;
  formato: Formato;
  qualidade: Qualidade;
};
type Aba = "buscar" | "biblioteca" | "acompanhando" | "ia";
type ItemCarrinho = { id: number; titulo: string; paginas: string };
type GrupoCarrinho = {
  leitor: string;
  serieTitulo: string;
  capitulos: ItemCarrinho[];
  formato: Formato;
  qualidade: Qualidade;
  traduzir: boolean;
  provedor: string;
};
type Acompanhada = { leitor: string; titulo: string; capa: string; total: number; vistas: number };
type ItemBiblioteca = {
  arquivo: string;
  nome: string;
  serie: string;
  formato: string;
  tamanhoMB: number;
  ptbr: boolean;
  modificado: number;
};
type BibliotecaResp = { itens: ItemBiblioteca[]; pasta: string };
type EstadoResp = {
  pasta: string;
  pastaExibicao: string;
  livreBytes: number;
  totalBytes: number;
  itensBiblioteca: number;
};
type LeitorMeta = { formato: string; paginas: number };
type Progresso = Record<string, { pagina: number; total?: number }>;
type CategoriaBiblioteca = "todas" | "ptbr" | "original" | "nao-lidas";
type Avanco = { texto: string; acao?: { rotulo: string; fn: () => void } };

const FORMATOS: { valor: Formato; curto: string; nome: string; dica: string }[] = [
  { valor: "pdf", curto: "PDF", nome: "PDF — um arquivo por edição", dica: "Páginas em sequência, aberto em qualquer leitor." },
  { valor: "cbz", curto: "CBZ", nome: "CBZ — ZIP de imagens", dica: "Abre em leitores de quadrinhos." },
  { valor: "cbr", curto: "CBR", nome: "CBR — RAR de imagens", dica: "Precisa do WinRAR instalado." },
  { valor: "epub", curto: "EPUB", nome: "EPUB — layout fixo", dica: "Cada página vira uma imagem fixa." },
  { valor: "cbt", curto: "CBT", nome: "CBT — TAR de imagens", dica: "Abre em leitores de quadrinhos." },
  { valor: "pasta", curto: "Pasta", nome: "Pasta — imagens soltas", dica: "Um diretório com as páginas em PNG/JPG." },
];
const FORMATOS_PRINCIPAIS: Formato[] = ["pdf", "cbz"];
const QUALIDADES: { valor: Qualidade; curto: string; nome: string; dica: string; gb: number }[] = [
  { valor: "alta", curto: "Alta", nome: "Alta (~1 GB)", dica: "Páginas 1988×3056 em PNG sem perdas.", gb: 1 },
  { valor: "media", curto: "Média", nome: "Média (~500 MB)", dica: "Páginas 1400×2152 em JPG.", gb: 0.5 },
  { valor: "baixa", curto: "Leve", nome: "Leve (~100 MB)", dica: "Páginas 1000×1538 em JPG.", gb: 0.1 },
];
const lerFormato = (v: unknown): Formato => (FORMATOS.some((f) => f.valor === v) ? (v as Formato) : "pdf");
const lerQualidade = (v: unknown): Qualidade => (QUALIDADES.some((q) => q.valor === v) ? (v as Qualidade) : "alta");
type LoginInfo = { conectado: boolean; texto: string };
type ProvedorIA = {
  id: string;
  nome: string;
  tipo: string;
  modelo?: string;
  comando?: string;
  argumentos?: string;
  chaveEnv?: string;
  chave?: string;
  chaveDefinida?: boolean;
  disponivel?: boolean;
  removerChave?: boolean;
  login?: LoginInfo;
  protocolo?: string;
  baseUrl?: string;
  modelos?: string[];
  chaveLocal?: string;
};
type IAView = { padrao: string; provedores: ProvedorIA[] };
type ResultadoTesteIA = { respondeu: boolean; correto: boolean; resposta?: string; erro?: string; duracaoMs: number };
type TesteIA = { carregando?: boolean; resultado?: ResultadoTesteIA; erro?: string };
const PERGUNTA_TESTE_IA = "Qual é o nome do Vilão em Vingadores: Ultimato?";
const STATUS_TXT: Record<string, string> = {
  baixando: "Baixando",
  rodando: "Baixando",
  traduzindo: "Traduzindo",
  concluido: "Salvo",
  concluido_com_falhas: "Salvo com falhas",
  erro: "Não deu",
};
const TIPO_TXT: Record<string, string> = {
  agy: "Google AI Pro (agy)",
  claude: "Claude Code (login Pro/Max)",
  codex: "OpenAI Codex CLI",
  personalizado: "CLI personalizado",
  api: "API compatível (HTTP)",
};
// Mesmos protocolos e nomes da "Custom model API" do DeepSeek Harness.
const PROTOCOLOS_API = [
  { valor: "openai-completions", nome: "OpenAI Chat Completions", exemplo: "https://gateway.example/v1" },
  { valor: "openai-responses", nome: "OpenAI Responses", exemplo: "https://gateway.example/v1" },
  { valor: "anthropic-messages", nome: "Anthropic Messages", exemplo: "https://gateway.example" },
  { valor: "google-generative-ai", nome: "Gemini API", exemplo: "https://gateway.example/v1beta" },
];
const idAPIValido = (s: string) => /^[a-z][a-z0-9-]*$/.test(s);
const EXEMPLOS = ["Operation: S.I.N. (2015)", "Iron Man #21 (2007)", "Captain America: Man Out of Time #2"];
const GB_QUALIDADE: Record<Qualidade, number> = { alta: 1, media: 0.5, baixa: 0.1 };
const LS = {
  get<T>(chave: string, padrao: T): T {
    try {
      const v = localStorage.getItem(chave);
      return v ? (JSON.parse(v) as T) : padrao;
    } catch {
      return padrao;
    }
  },
  set(chave: string, valor: unknown) {
    try {
      localStorage.setItem(chave, JSON.stringify(valor));
    } catch {
      /* armazenamento indisponível */
    }
  },
};
async function getJSON<T>(url: string, init?: RequestInit): Promise<T> {
  const r = await fetch(url, init);
  let d: any = null;
  try {
    d = await r.json();
  } catch {
    /* resposta sem JSON */
  }
  if (!r.ok) throw new Error(d?.erro || `Falha na requisição (${r.status})`);
  return d as T;
}
const capaSrc = (u: string) => `/api/capa?url=${encodeURIComponent(u)}`;
const previaSrc = (leitor: string, capitulo: number, pagina: number) =>
  `/api/preview?leitor=${encodeURIComponent(leitor)}&capitulo=${capitulo}&pagina=${pagina}`;
const bibliotecaPaginaSrc = (arquivo: string, pagina: number) =>
  `/api/biblioteca/pagina?arquivo=${encodeURIComponent(arquivo)}&pagina=${pagina}`;
const bibliotecaArquivoSrc = (arquivo: string) => `/api/biblioteca/arquivo?arquivo=${encodeURIComponent(arquivo)}`;
function rotuloArquivo(caminho: string): string {
  const base = caminho.replace(/[\\/]+$/, "").split(/[\\/]/).pop() || "";
  const i = base.lastIndexOf(".");
  return i > 0 ? base.slice(i + 1).toUpperCase() : "PASTA";
}
function nomeDoArquivo(caminho: string): string {
  const base = caminho.replace(/[\\/]+$/, "").split(/[\\/]/).pop() || "";
  return base.replace(/\.[^.]+$/, "") || base;
}
const ehAtivo = (status: string) => status === "baixando" || status === "traduzindo" || status === "rodando";
const ehColetanea = (titulo: string) => /\b(TPB|Full|Part|Complete|Collection)\b/i.test(titulo);
const normalizar = (s: string) =>
  s
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .trim();
function formatarBytes(b: number): string {
  if (!Number.isFinite(b) || b <= 0) return "—";
  const gb = b / 1024 ** 3;
  if (gb >= 1) return `${gb.toLocaleString("pt-BR", { maximumFractionDigits: 1 })} GB`;
  const mb = b / 1024 ** 2;
  return `${Math.max(1, Math.round(mb)).toLocaleString("pt-BR")} MB`;
}
function formatarMB(mb: number): string {
  if (!Number.isFinite(mb) || mb <= 0) return "—";
  if (mb >= 1024) return formatarGB(mb / 1024);
  return `${mb.toLocaleString("pt-BR", { maximumFractionDigits: 1 })} MB`;
}
function formatarGB(gb: number): string {
  if (gb >= 0.1) return `${gb.toLocaleString("pt-BR", { maximumFractionDigits: 1 })} GB`;
  return `${Math.round(gb * 1000).toLocaleString("pt-BR")} MB`;
}
type FaixaUI = { ok: true; rotulos: string[] } | { ok: false; erro: string };
// Espelha interpretarFaixas do servidor e antecipa sobreposição e limite de páginas.
function interpretarFaixasUI(expr: string, totalPaginas?: number): FaixaUI {
  const limpo = expr.replace(/[–—]/g, "-").trim();
  if (!limpo) return { ok: true, rotulos: [] };
  const campos = limpo.split(/[,;\s|]+/).filter(Boolean);
  const rotulos: string[] = [];
  const intervalos: { a: number; b: number }[] = [];
  for (const c of campos) {
    const m = /^(\d+)(?:-(\d+))?$/.exec(c);
    if (!m) return { ok: false, erro: `Faixa inválida: "${c}". Use 3-24, 25-47 ou 7.` };
    const a = Number(m[1]);
    const b = m[2] === undefined ? a : Number(m[2]);
    if (a < 1 || b < a) return { ok: false, erro: `Faixa inválida: "${c}".` };
    if (totalPaginas && b > totalPaginas) return { ok: false, erro: `A página ${b} passa do total do capítulo (${totalPaginas}).` };
    intervalos.push({ a, b });
    rotulos.push(a === b ? `p. ${a}` : `p. ${a}-${b}`);
  }
  if (rotulos.length > 60) return { ok: false, erro: "No máximo 60 faixas por edição." };
  const ordenados = [...intervalos].sort((x, y) => x.a - y.a);
  for (let i = 1; i < ordenados.length; i++) {
    if (ordenados[i].a <= ordenados[i - 1].b) return { ok: false, erro: "As faixas se sobrepõem. Corrija os intervalos repetidos." };
  }
  return { ok: true, rotulos };
}
function rotuloPaginas(paginas: string): string {
  const f = interpretarFaixasUI(paginas);
  if (!f.ok) return "faixas inválidas";
  return f.rotulos.length === 0 ? "todas as páginas" : f.rotulos.join(", ");
}
// Espelha nomeArquivo do servidor: é o nome real da subpasta criada em Hqs.
function nomePasta(serie: string): string {
  const nome = serie
    .replace(/\s*:\s*/g, " - ")
    .replace(/[<>:"/\\|?*\x00-\x1f]/g, "")
    .replace(/\s+/g, " ")
    .replace(/^[ .]+|[ .]+$/g, "");
  return nome || "HQ";
}
function contarArquivos(itens: { paginas?: string }[]): number {
  let n = 0;
  for (const c of itens) {
    const pg = (c.paginas || "").trim();
    const f = pg ? interpretarFaixasUI(pg) : null;
    n += f && f.ok ? Math.max(1, f.rotulos.length) : 1;
  }
  return n;
}
function estimarGB(grupos: { capitulos: ItemCarrinho[] | { paginas?: string }[]; qualidade: Qualidade }[]): number {
  return grupos.reduce((soma, g) => soma + contarArquivos(g.capitulos) * GB_QUALIDADE[g.qualidade], 0);
}
function formatoDuracao(seg: number): string {
  if (seg < 60) return `${seg}s`;
  const m = Math.floor(seg / 60);
  return `${m}m ${seg % 60}s`;
}
function numeroEdicao(c: Capitulo, indice: number): string {
  const t = c.titulo || "";
  const m = /#\s*(\d+)/.exec(t) || /(?:^|\s)(\d+)\s*$/.exec(t);
  return m ? m[1] : String(indice + 1);
}
function rotuloEdicao(c: Capitulo, indice: number): string {
  return `#${numeroEdicao(c, indice)}`;
}
function carregarCarrinhoInicial(): GrupoCarrinho[] {
  const v = LS.get<unknown>("batcave.carrinho", []);
  if (!Array.isArray(v)) return [];
  return v
    .filter((g): g is GrupoCarrinho => !!g && typeof (g as GrupoCarrinho).leitor === "string" && Array.isArray((g as GrupoCarrinho).capitulos))
    .map((g) => ({
      leitor: g.leitor,
      serieTitulo: typeof g.serieTitulo === "string" ? g.serieTitulo : "",
      formato: lerFormato(g.formato),
      qualidade: lerQualidade(g.qualidade),
      traduzir: !!g.traduzir,
      provedor: typeof g.provedor === "string" ? g.provedor : "",
      capitulos: g.capitulos
        .filter((c) => c && typeof c.id === "number")
        .map((c) => ({ id: c.id, titulo: String(c.titulo || ""), paginas: typeof c.paginas === "string" ? c.paginas : "" })),
    }))
    .filter((g) => g.capitulos.length > 0);
}
function carregarIdsTrabalhos(): string[] {
  const v = LS.get<unknown>("batcave.trabalhos", []);
  return Array.isArray(v) ? v.filter((x): x is string => typeof x === "string").slice(0, 15) : [];
}
function carregarAcompanhados(): Acompanhada[] {
  const v = LS.get<unknown>("batcave.acompanhados", []);
  if (!Array.isArray(v)) return [];
  return v
    .filter((a): a is Acompanhada => !!a && typeof (a as Acompanhada).leitor === "string" && typeof (a as Acompanhada).titulo === "string")
    .map((a) => ({
      leitor: a.leitor,
      titulo: a.titulo,
      capa: typeof a.capa === "string" ? a.capa : "",
      total: Number(a.total) || 0,
      vistas: Number(a.vistas) || 0,
    }));
}
const novasDe = (a: Acompanhada) => Math.max(0, a.total - a.vistas);
function lerTexto(s: string | null): string {
  return (s || "").slice(0, 200);
}
function lerUrl(): { aba: Aba; q: string; leitor: string; arquivo: string; pagina: number } {
  const sp = new URLSearchParams(window.location.search);
  const a = sp.get("aba");
  const aba: Aba = a === "biblioteca" || a === "acompanhando" || a === "ia" ? a : "buscar";
  const p = Number(sp.get("p") || 1);
  return {
    aba,
    q: lerTexto(sp.get("q")),
    leitor: sp.get("serie") || "",
    arquivo: sp.get("ler") || "",
    pagina: Number.isFinite(p) && p >= 1 ? Math.floor(p) : 1,
  };
}
function montarUrl(e: { aba: Aba; q?: string; leitor?: string | null; arquivo?: string | null; pagina?: number }): string {
  const sp = new URLSearchParams();
  if (e.aba !== "buscar") sp.set("aba", e.aba);
  if (e.q && e.q.trim()) sp.set("q", e.q.trim());
  if (e.leitor) sp.set("serie", e.leitor);
  if (e.arquivo) sp.set("ler", e.arquivo);
  if (e.arquivo && e.pagina && e.pagina > 1) sp.set("p", String(e.pagina));
  const s = sp.toString();
  return s ? `/?${s}` : "/";
}
type NomeIcone = "busca" | "x" | "seta" | "voltar" | "check" | "chevron" | "mais" | "alerta" | "lixeira" | "livro" | "pasta";
function Icone({ nome, tam = 18 }: { nome: NomeIcone; tam?: number }) {
  const comum = {
    width: tam,
    height: tam,
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    strokeWidth: 2,
    strokeLinecap: "round" as const,
    strokeLinejoin: "round" as const,
    "aria-hidden": true,
    focusable: false as const,
  };
  switch (nome) {
    case "busca":
      return (
        <svg {...comum}>
          <circle cx="11" cy="11" r="7" />
          <path d="M16.5 16.5 21 21" />
        </svg>
      );
    case "x":
      return (
        <svg {...comum}>
          <path d="M6 6l12 12M18 6 6 18" />
        </svg>
      );
    case "seta":
      return (
        <svg {...comum}>
          <path d="M5 12h14M13 6l6 6-6 6" />
        </svg>
      );
    case "voltar":
      return (
        <svg {...comum}>
          <path d="M19 12H5M11 6l-6 6 6 6" />
        </svg>
      );
    case "check":
      return (
        <svg {...comum}>
          <path d="M4 12l5 5L20 6" />
        </svg>
      );
    case "chevron":
      return (
        <svg {...comum}>
          <path d="M6 9l6 6 6-6" />
        </svg>
      );
    case "mais":
      return (
        <svg {...comum}>
          <path d="M12 5v14M5 12h14" />
        </svg>
      );
    case "alerta":
      return (
        <svg {...comum}>
          <circle cx="12" cy="12" r="9" />
          <path d="M12 7.5v5.5M12 16.5h.01" />
        </svg>
      );
    case "lixeira":
      return (
        <svg {...comum}>
          <path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6" />
        </svg>
      );
    case "livro":
      return (
        <svg {...comum}>
          <path d="M4 5.5A2.5 2.5 0 0 1 6.5 3H20v15H6.5A2.5 2.5 0 0 0 4 20.5z" />
          <path d="M4 20.5V5.5M8 7h8M8 11h6" />
        </svg>
      );
    case "pasta":
      return (
        <svg {...comum}>
          <path d="M3 6.5A1.5 1.5 0 0 1 4.5 5H9l2 2.5h8.5A1.5 1.5 0 0 1 21 9v9.5a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18.5z" />
        </svg>
      );
  }
}
function Modal({
  idTitulo,
  aoFechar,
  classe,
  children,
}: {
  idTitulo: string;
  aoFechar: () => void;
  classe?: string;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const fecharRef = useRef(aoFechar);
  fecharRef.current = aoFechar;
  useEffect(() => {
    const anterior = document.activeElement as HTMLElement | null;
    const overflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    const el = ref.current;
    const focaveis = () =>
      Array.from(
        el?.querySelectorAll<HTMLElement>(
          'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
        ) ?? [],
      ).filter((x) => x.getClientRects().length > 0);
    const primeiro = el?.querySelector<HTMLElement>("[data-autofocus]") ?? focaveis()[0] ?? el;
    primeiro?.focus();
    const aoTeclar = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        fecharRef.current();
        return;
      }
      if (e.key !== "Tab") return;
      const lista = focaveis();
      if (lista.length === 0) {
        e.preventDefault();
        el?.focus();
        return;
      }
      const primeiroItem = lista[0];
      const ultimoItem = lista[lista.length - 1];
      const ativo = document.activeElement;
      if (e.shiftKey && (ativo === primeiroItem || !el?.contains(ativo))) {
        e.preventDefault();
        ultimoItem.focus();
      } else if (!e.shiftKey && ativo === ultimoItem) {
        e.preventDefault();
        primeiroItem.focus();
      }
    };
    window.addEventListener("keydown", aoTeclar);
    return () => {
      document.body.style.overflow = overflow;
      window.removeEventListener("keydown", aoTeclar);
      anterior?.focus?.();
    };
  }, []);
  return (
    <div
      className="fundo-modal"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) aoFechar();
      }}
    >
      <div ref={ref} className={classe ? `modal ${classe}` : "modal"} role="dialog" aria-modal="true" aria-labelledby={idTitulo} tabIndex={-1}>
        {children}
      </div>
    </div>
  );
}
function ModalPrevia({
  leitor,
  edicao,
  tituloSerie,
  aoFechar,
}: {
  leitor: string;
  edicao: Capitulo;
  tituloSerie: string;
  aoFechar: () => void;
}) {
  const [meta, setMeta] = useState<{ titulo: string; totalPaginas: number } | null>(null);
  const [pagina, setPagina] = useState(1);
  const [erro, setErro] = useState("");
  const [carregando, setCarregando] = useState(true);
  const [imgCarregando, setImgCarregando] = useState(true);
  const [erroImg, setErroImg] = useState(false);
  useEffect(() => {
    let vivo = true;
    setMeta(null);
    setPagina(1);
    setErro("");
    setCarregando(true);
    getJSON<{ titulo: string; totalPaginas: number }>(`/api/preview/meta?leitor=${encodeURIComponent(leitor)}&capitulo=${edicao.id}`)
      .then((m) => {
        if (!vivo) return;
        setMeta(m);
        setCarregando(false);
      })
      .catch((err) => {
        if (!vivo) return;
        setErro((err as Error).message);
        setCarregando(false);
      });
    return () => {
      vivo = false;
    };
  }, [leitor, edicao.id]);
  const total = meta?.totalPaginas ?? 0;
  const mudarPagina = (n: number) => {
    if (n < 1 || n > total || n === pagina) return;
    setPagina(n);
  };
  useEffect(() => {
    setImgCarregando(true);
    setErroImg(false);
  }, [pagina]);
  useEffect(() => {
    const aoTeclar = (e: KeyboardEvent) => {
      if (e.key === "ArrowLeft") setPagina((p) => Math.max(1, p - 1));
      if (e.key === "ArrowRight" && total > 0) setPagina((p) => Math.min(total, p + 1));
    };
    window.addEventListener("keydown", aoTeclar);
    return () => window.removeEventListener("keydown", aoTeclar);
  }, [total]);
  const semPaginas = !carregando && !erro && !!meta && total === 0;
  return (
    <Modal idTitulo="titulo-previa" aoFechar={aoFechar} classe="modal--previa">
      <header className="modal__topo">
        <div>
          <p className="kicker">{tituloSerie}</p>
          <h2 id="titulo-previa">{meta?.titulo || edicao.titulo || `Edição #${edicao.id}`}</h2>
        </div>
        <button type="button" className="icone-btn" onClick={aoFechar} aria-label="Fechar prévia" data-autofocus>
          <Icone nome="x" />
        </button>
      </header>
      <div className="previa-palco">
        {carregando && (
          <p className="estado-linha" role="status">
            <span className="spinner" aria-hidden="true" /> Carregando prévia...
          </p>
        )}
        {!carregando && erro && (
          <p className="estado-linha estado-linha--erro" role="alert">
            {erro}
          </p>
        )}
        {semPaginas && <p className="estado-linha estado-linha--erro">Esta edição não tem páginas para mostrar.</p>}
        {!carregando && !erro && !semPaginas && (
          <>
            {imgCarregando && (
              <span className="previa-spinner" aria-hidden="true">
                <span className="spinner" />
              </span>
            )}
            {erroImg ? (
              <p className="estado-linha estado-linha--erro">Não deu para carregar esta página.</p>
            ) : (
              <img
                key={pagina}
                className="previa-imagem"
                width={800}
                height={1200}
                src={previaSrc(leitor, edicao.id, pagina)}
                alt={`Página ${pagina} de ${total}`}
                onLoad={() => setImgCarregando(false)}
                onError={() => {
                  setImgCarregando(false);
                  setErroImg(true);
                }}
              />
            )}
          </>
        )}
      </div>
      {!carregando && !erro && !semPaginas && (
        <footer className="previa-rodape">
          <button type="button" className="btn btn--sec" onClick={() => mudarPagina(pagina - 1)} disabled={pagina <= 1}>
            <Icone nome="voltar" tam={16} />
            Anterior
          </button>
          <span className="previa-contador" aria-live="polite">
            Página {pagina} de {total}
          </span>
          <button type="button" className="btn btn--sec" onClick={() => mudarPagina(pagina + 1)} disabled={pagina >= total}>
            Próxima
            <Icone nome="seta" tam={16} />
          </button>
        </footer>
      )}
    </Modal>
  );
}
const MARCA_ESTADO: Record<string, string> = {
  pendente: "pendente",
  ativo: "em andamento",
  feito: "concluído",
  erro: "com erro",
  pulado: "pulado",
};
function CartaoTrabalho({ job, aoRemover }: { job: JobView; aoRemover: (id: string) => void }) {
  const ativo = ehAtivo(job.status);
  const traduzindo = job.etapa === "traduzindo";
  const [passosAbertos, setPassosAbertos] = useState<boolean | null>(null);
  const [logAberto, setLogAberto] = useState(false);
  const logRef = useRef<HTMLPreElement>(null);
  const verPassos = passosAbertos ?? false;
  const feitos = job.passos.filter((p) => p.estado === "feito").length;
  const erros = job.passos.filter((p) => p.estado === "erro").length;
  useEffect(() => {
    if (logAberto && logRef.current) logRef.current.scrollTop = logRef.current.scrollHeight;
  }, [logAberto, job.log.length]);
  const classeBarra = ativo ? (traduzindo ? "barra barra--ia" : "barra") : job.status === "erro" ? "barra barra--erro" : "barra barra--ok";
  return (
    <article className={`trabalho trabalho--${job.status}`}>
      <div className="trabalho__cabeca">
        <h3 title={job.titulo}>{job.titulo || "Trabalho"}</h3>
        <span className="trabalho__status">{STATUS_TXT[job.status] || job.status}</span>
        {!ativo && (
          <button type="button" className="icone-btn icone-btn--mini" onClick={() => aoRemover(job.id)} aria-label={`Remover trabalho ${job.titulo || ""} do painel`} title="Remover do painel">
            <Icone nome="x" tam={14} />
          </button>
        )}
      </div>
      <div className="trabalho__barra-linha">
        <div
          className={classeBarra}
          role="progressbar"
          aria-label={`Progresso de ${job.titulo || "trabalho"}`}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={ativo ? job.progresso : job.status === "erro" ? 0 : 100}
        >
          <div className="barra__fill" style={{ width: `${ativo ? Math.min(100, Math.max(0, job.progresso)) : job.status === "erro" ? 0 : 100}%` }} />
        </div>
        <span className="trabalho__pct">{ativo ? `${job.progresso}%` : job.status === "erro" ? "—" : "100%"}</span>
      </div>
      <p className="trabalho__detalhe">
        {ativo ? (
          <>
            {traduzindo ? "Traduzindo com IA" : "Baixando e montando"}
            {job.detalhe ? ` · ${job.detalhe}` : ""}
            {job.progresso > 0 ? "" : " · na fila"}
          </>
        ) : job.status === "erro" ? (
          "Nenhum arquivo foi gerado"
        ) : (
          `Concluído em ${formatoDuracao(job.duracaoSeg)} · ${job.arquivos.length} ${job.arquivos.length === 1 ? "arquivo" : "arquivos"}`
        )}
      </p>
      {ativo && job.atividade && (
        <p className="trabalho__atividade" aria-live="polite">
          <span className="ponto-ia" aria-hidden="true" />
          <span>
            <strong>IA</strong> {job.atividade}
          </span>
        </p>
      )}
      {job.erro && <p className="trabalho__erro">{job.erro}</p>}
      {(job.passos.length > 0 || job.log.length > 0 || job.arquivos.length > 0) && (
        <div className="trabalho__acoes">
          {job.passos.length > 0 && (
            <button type="button" className="btn-link" onClick={() => setPassosAbertos(!verPassos)} aria-expanded={verPassos}>
              <Icone nome="chevron" tam={14} /> Etapas {feitos}/{job.passos.length}
              {erros > 0 ? ` · ${erros} com erro` : ""}
            </button>
          )}
          {job.log.length > 0 && (
            <button type="button" className="btn-link" onClick={() => setLogAberto(!logAberto)} aria-expanded={logAberto}>
              {logAberto ? "Ocultar registro" : "Ver registro"}
            </button>
          )}
        </div>
      )}
      {verPassos && job.passos.length > 0 && (
        <ol className="passos">
          {job.passos.map((p, i) => (
            <li key={`${p.nome}-${i}`} className={`passo passo--${p.estado}`}>
              <span className="passo__marca" aria-hidden="true">
                {p.estado === "feito" ? <Icone nome="check" tam={12} /> : p.estado === "erro" ? "!" : p.estado === "pulado" ? "–" : p.estado === "ativo" ? <span className="spinner spinner--pequeno" /> : null}
              </span>
              <span className="passo__texto">
                <span className="passo__nome">{p.nome}</span>
                {p.estado !== "ativo" && p.estado !== "pendente" && <span className="passo__detalhe">{p.detalhe || MARCA_ESTADO[p.estado]}</span>}
                <span className="sr-only">{MARCA_ESTADO[p.estado] || p.estado}</span>
              </span>
            </li>
          ))}
        </ol>
      )}
      {logAberto && (
        <pre className="trabalho__log" ref={logRef} role="log" aria-label={`Registro de ${job.titulo || "trabalho"}`}>
          {job.log.join("\n")}
        </pre>
      )}
      {job.arquivos.length > 0 && (
        <ul className="trabalho__arquivos" aria-label="Arquivos gerados">
          {job.arquivos.map((a) => (
            <li key={a}>
              <span className="trabalho__arquivo-rotulo">{rotuloArquivo(a)}</span>
              <code>{a}</code>
            </li>
          ))}
        </ul>
      )}
    </article>
  );
}
function resumoGrupo(g: GrupoCarrinho): string {
  const nums = g.capitulos.map((c, i) => rotuloEdicao(c as Capitulo, i).replace("#", "#"));
  const faixas = nums.length <= 3 ? nums.join("–") : `${nums[0]}–${nums[nums.length - 1]}`;
  return faixas;
}
function PainelPilha({
  id = "titulo-pilha",
  carrinho,
  trabalhos,
  estado,
  iniciando,
  erro,
  aoBaixar,
  aoRemoverGrupo,
  aoAbrirGrupo,
  aoRemoverTrabalho,
}: {
  id?: string;
  carrinho: GrupoCarrinho[];
  trabalhos: JobView[];
  estado: EstadoResp | null;
  iniciando: boolean;
  erro: string;
  aoBaixar: () => void;
  aoRemoverGrupo: (leitor: string) => void;
  aoAbrirGrupo: (leitor: string) => void;
  aoRemoverTrabalho: (id: string) => void;
}) {
  const totalEdicoes = carrinho.reduce((n, g) => n + g.capitulos.length, 0);
  const estimativa = estimarGB(carrinho);
  const livreBytes = estado?.livreBytes ?? 0;
  const espacoApertado = estimativa > 0 && estado !== null && estimativa * 1024 ** 3 > livreBytes;
  const ativos = trabalhos.filter((j) => ehAtivo(j.status)).length;
  const temFaixaInvalida = carrinho.some((g) => g.capitulos.some((c) => (c.paginas || "").trim() !== "" && !interpretarFaixasUI(c.paginas).ok));
  return (
    <section className="pilha" aria-labelledby={id}>
      <div className="pilha__topo">
        <h2 id={id} className="pilha__titulo">
          Sua pilha
        </h2>
        <span className="pilha__contagem">
          {totalEdicoes} {totalEdicoes === 1 ? "edição" : "edições"}
        </span>
      </div>
      {carrinho.length === 0 ? (
        <p className="pilha__vazia">Nada na pilha ainda. Abra uma série, marque as edições e toque em “Pôr na pilha”.</p>
      ) : (
        <ul className="pilha__grupos">
          {carrinho.map((g) => (
            <li key={g.leitor} className="pilha__grupo">
              <div className="pilha__grupo-texto">
                <button type="button" className="pilha__grupo-titulo" onClick={() => aoAbrirGrupo(g.leitor)} title="Abrir série e editar opções">
                  {g.serieTitulo || "HQ"} · {resumoGrupo(g)}
                </button>
                <p className="pilha__grupo-meta">
                  {g.capitulos.length} {g.capitulos.length === 1 ? "edição" : "edições"} · {g.formato.toUpperCase()} ·{" "}
                  {QUALIDADES.find((q) => q.valor === g.qualidade)?.curto || g.qualidade}
                  {g.formato === "pdf" && g.traduzir ? " · traduzir" : ""}
                </p>
              </div>
              <button
                type="button"
                className="icone-btn icone-btn--mini"
                onClick={() => aoRemoverGrupo(g.leitor)}
                aria-label={`Remover ${g.serieTitulo || "série"} da pilha`}
                title="Remover da pilha"
              >
                <Icone nome="x" tam={15} />
              </button>
            </li>
          ))}
        </ul>
      )}
      {totalEdicoes > 0 && (
        <>
          <dl className="pilha__resumo">
            <div>
              <dt>Tamanho total</dt>
              <dd>~{formatarGB(estimativa)}</dd>
            </div>
            <div>
              <dt>Espaço livre</dt>
              <dd>{estado ? `${formatarBytes(livreBytes)} disponíveis` : "calculando..."}</dd>
            </div>
          </dl>
          {espacoApertado && (
            <p className="pilha__alerta" role="status">
              <Icone nome="alerta" tam={15} /> A estimativa passa do espaço livre na pasta.
            </p>
          )}
          {temFaixaInvalida && (
            <p className="pilha__alerta" role="alert">
              <Icone nome="alerta" tam={15} /> Há faixas de páginas inválidas na pilha. Abra a série para corrigir.
            </p>
          )}
          {erro && (
            <p className="pilha__erro" role="alert">
              {erro}
            </p>
          )}
          <button type="button" className="btn btn--acao btn--largo" onClick={aoBaixar} disabled={iniciando || temFaixaInvalida}>
            {iniciando ? "Começando..." : `Baixar ${totalEdicoes} ${totalEdicoes === 1 ? "edição" : "edições"}`}
          </button>
        </>
      )}
      {erro && totalEdicoes === 0 && (
        <p className="pilha__erro" role="alert">
          {erro}
        </p>
      )}
      {trabalhos.length > 0 && (
        <div className="fila">
          <div className="fila__topo">
            <h3 className="cond fila__titulo">Fila de downloads</h3>
            <span className="fila__contagem">{ativos > 0 ? `${ativos} ${ativos === 1 ? "ativo" : "ativos"}` : `${trabalhos.length} ${trabalhos.length === 1 ? "item" : "itens"}`}</span>
          </div>
          <div className="fila__lista" aria-live="polite">
            {trabalhos.map((j) => (
              <CartaoTrabalho key={j.id} job={j} aoRemover={aoRemoverTrabalho} />
            ))}
          </div>
        </div>
      )}
    </section>
  );
}
function assinaturaIA(padrao: string, provedores: ProvedorIA[]): string {
  return JSON.stringify({
    padrao,
    provedores: provedores.map((p) => ({
      id: p.id,
      nome: p.nome,
      tipo: p.tipo,
      modelo: p.modelo || "",
      comando: p.comando || "",
      argumentos: p.argumentos || "",
      chaveEnv: p.chaveEnv || "",
      chave: p.chave || "",
      removerChave: !!p.removerChave,
      protocolo: p.protocolo || "",
      baseUrl: p.baseUrl || "",
      modelos: p.modelos || [],
    })),
  });
}
const chaveDoProvedor = (p: ProvedorIA) => p.chaveLocal || p.id;
const comChaveLocal = (p: ProvedorIA, i: number): ProvedorIA => ({ ...p, chaveLocal: `${p.id || "p"}#${i}` });
function AjudaProvedor({ tipo }: { tipo: string }) {
  if (tipo === "api") {
    return (
      <>
        <ol>
          <li>
            <strong>Provider ID:</strong> identificador curto em minúsculas, começando por letra (ex.: <code>acme-gateway</code>). Ele não pode repetir outro provedor.
          </li>
          <li>
            <strong>Protocolo:</strong> escolha o formato que o gateway fala — <code>OpenAI Chat Completions</code>, <code>OpenAI Responses</code>,{" "}
            <code>Anthropic Messages</code> ou <code>Gemini API</code>. O Batcaverna completa o caminho final da chamada a partir da Base URL (
            <code>/chat/completions</code>, <code>/responses</code>, <code>/v1/messages</code> ou{" "}
            <code>/models/&lt;modelo&gt;:generateContent</code>).
          </li>
          <li>
            <strong>Base URL:</strong> endereço HTTP(S) do gateway sem o caminho final. Em OpenAI costuma terminar em <code>/v1</code> (ex.:{" "}
            <code>https://api.openai.com/v1</code>); em Anthropic pode ser só o domínio; em Gemini use a base do Google ou do proxy (ex.:{" "}
            <code>https://generativelanguage.googleapis.com/v1beta</code>).
          </li>
          <li>
            <strong>Chave de API:</strong> opcional em gateways locais/sem autenticação e obrigatória no Gemini API. A chave fica salva apenas neste
            computador e não volta para a tela; digite outra para trocar ou use “Remover chave”.
          </li>
          <li>
            <strong>Modelos:</strong> clique em “Buscar modelos disponíveis” para listar o que a API oferece, marque os que quer usar ou adicione o id
            manualmente. A bolinha escolhe o modelo padrão da tradução.
          </li>
          <li>
            Use um modelo que aceite <strong>imagens</strong>: na tradução o Batcaverna envia cada página e espera de volta o texto traduzido e as
            coordenadas dos balões. O botão “Testar resposta” usa a mesma URL, chave e modelo, mas envia apenas texto.
          </li>
        </ol>
        <p>
          Erro 401/403 normalmente é chave ou protocolo errado. Se a busca de modelos funcionar mas a tradução reclamar, troque para um modelo com visão
          e confira se a Base URL não tem o caminho final duplicado.
        </p>
      </>
    );
  }
  if (tipo === "agy") {
    return (
      <>
        <ol>
          <li>
            <strong>Instale o CLI agy</strong> e deixe-o no PATH ou em <code>%LOCALAPPDATA%\agy\bin\agy.exe</code>. O status “instalado” aparece quando
            o Batcaverna encontra o executável.
          </li>
          <li>
            <strong>Login:</strong> com o agy instalado, clique em “Entrar com Google” e conclua o login da sua assinatura Google AI Pro na janela que
            abrir. O token fica guardado pelo próprio agy; “Verificar login” atualiza o status.
          </li>
          <li>
            <strong>Alternativa por chave:</strong> preencha “Chave de API” e “Variável da chave” com <code>GEMINI_API_KEY</code> (ou{" "}
            <code>GOOGLE_API_KEY</code>) para o Batcaverna injetar a chave no processo do agy. Sem a variável, a chave salva não é usada pelo CLI.
          </li>
          <li>
            <strong>Modelo:</strong> opcional. Vazio usa o padrão do agy; preenchido, o valor vai no argumento <code>--model</code>.
          </li>
          <li>
            <strong>Tradução:</strong> o agy roda em modo headless com permissões liberadas para trabalhar na pasta temporária da HQ e ler a skill{" "}
            <code>hq-traducao-ptbr</code>.
          </li>
        </ol>
        <p>Depois de salvar, use “Testar resposta” para confirmar que o login/CLI está respondendo antes de traduzir.</p>
      </>
    );
  }
  if (tipo === "claude") {
    return (
      <>
        <ol>
          <li>
            <strong>Instale o Claude Code</strong> e deixe o comando <code>claude</code> disponível no PATH. O cartão mostra “instalado” quando o CLI é
            encontrado.
          </li>
          <li>
            <strong>Login:</strong> clique em “Entrar com Claude” e autentique com a assinatura Claude Pro/Max na janela do navegador. O token fica no
            seu computador; “Verificar login” relê o status.
          </li>
          <li>
            <strong>Alternativa por chave:</strong> você pode usar <code>ANTHROPIC_API_KEY</code> já definida no ambiente (cobrança por uso) ou salvar
            uma chave no cartão e preencher “Variável da chave” com <code>ANTHROPIC_API_KEY</code> — o Batcaverna passa a chave ao processo do CLI.
          </li>
          <li>
            <strong>Modelo:</strong> opcional. Vazio usa o padrão do Claude Code; preenchido, vai no argumento <code>--model</code>.
          </li>
          <li>
            <strong>Tradução:</strong> o CLI roda com <code>-p</code> (modo não interativo), permissões liberadas e acesso à pasta de trabalho, à
            skill e à pasta de HQs.
          </li>
        </ol>
        <p>Salve a configuração e clique em “Testar resposta” para confirmar o login ou a chave.</p>
      </>
    );
  }
  if (tipo === "codex") {
    return (
      <>
        <ol>
          <li>
            <strong>Instale o OpenAI Codex CLI</strong> e deixe o comando <code>codex</code> no PATH. O status “instalado” confirma que o executável
            foi encontrado.
          </li>
          <li>
            <strong>Login:</strong> clique em “Entrar com OpenAI” e conclua o login da assinatura ChatGPT Plus/Pro na janela aberta. “Verificar
            login” atualiza o status.
          </li>
          <li>
            <strong>Alternativa por chave:</strong> defina <code>OPENAI_API_KEY</code> no ambiente ou salve a chave no cartão; este provedor já vem
            com “Variável da chave” preenchida com <code>OPENAI_API_KEY</code>, então a chave salva é injetada no CLI.
          </li>
          <li>
            <strong>Modelo:</strong> opcional. Vazio usa o padrão do Codex; preenchido, vai no argumento <code>-m</code>.
          </li>
          <li>
            <strong>Tradução:</strong> o Batcaverna executa <code>codex exec</code> sem sandbox e sem checagem de repositório Git, apontando a pasta de
            trabalho temporária com <code>-C</code>.
          </li>
        </ol>
        <p>Salve e use “Testar resposta” para confirmar que o Codex está autenticado e respondendo.</p>
      </>
    );
  }
  return (
    <>
      <ol>
        <li>
          <strong>Comando:</strong> informe o executável do seu CLI (nome no PATH ou caminho completo, ex.:{" "}
          <code>C:\caminho\do\cli.exe</code>). Ele precisa aceitar um prompt e terminar sozinho, sem abrir um chat interativo.
        </li>
        <li>
          <strong>Argumentos:</strong> monte a linha de chamada com os placeholders <code>{"{prompt}"}</code>, <code>{"{trabalho}"}</code>,{" "}
          <code>{"{skill}"}</code>, <code>{"{hqs}"}</code> e <code>{"{modelo}"}</code> (ex.:{" "}
          <code>run --dir {"{trabalho}"} --model {"{modelo}"} --prompt {"{prompt}"}</code>). Se não usar <code>{"{prompt}"}</code>, o prompt é
          acrescentado no fim. Com “Modelo” vazio, pares <code>--model {"{modelo}"}</code> são removidos.
        </li>
        <li>
          <strong>Chave opcional:</strong> salve a chave e informe a variável em “Variável da chave” (ex.: <code>MINHA_CHAVE</code>) para ela ser
          passada ao processo do CLI; sem a chave salva, o CLI usa o ambiente ou o próprio login.
        </li>
        <li>
          <strong>O que o CLI precisa fazer:</strong> na tradução, ele recebe a pasta de trabalho, a skill e a pasta de HQs nos placeholders, pode
          ler/editar arquivos e rodar Python para montar o PDF <code>[PT-BR]</code>. No teste, roda em uma pasta temporária vazia e só precisa
          responder à pergunta.
        </li>
      </ol>
      <p>Se o comando tiver espaços no caminho, salve-o entre aspas no campo “Comando” ou use um nome curto no PATH.</p>
    </>
  );
}
function VistaIA({
  ia,
  erroConexao,
  aoAtualizar,
  aoRecarregar,
  aoMudarSujo,
}: {
  ia: IAView | null;
  erroConexao: string;
  aoAtualizar: (v: IAView) => void;
  aoRecarregar: () => void;
  aoMudarSujo: (sujo: boolean) => void;
}) {
  const [provedores, setProvedores] = useState<ProvedorIA[]>(() => (ia?.provedores ?? []).map((p, i) => ({ ...comChaveLocal(p, i), chave: "", removerChave: false })));
  const [buscaModelos, setBuscaModelos] = useState<Record<string, { carregando?: boolean; opcoes?: string[]; erro?: string }>>({});
  const [testes, setTestes] = useState<Record<string, TesteIA>>({});
  const [padrao, setPadrao] = useState(ia?.padrao ?? "");
  const [salvando, setSalvando] = useState(false);
  const [status, setStatus] = useState<{ tipo: "ok" | "erro"; texto: string } | null>(null);
  const [logins, setLogins] = useState<Record<string, LoginInfo>>(() =>
    Object.fromEntries((ia?.provedores ?? []).map((p) => [p.id, p.login ?? { conectado: false, texto: "" }])),
  );
  const [entrando, setEntrando] = useState<string | null>(null);
  useEffect(() => {
    if (!ia) return;
    setProvedores(ia.provedores.map((p, i) => ({ ...comChaveLocal(p, i), chave: "", removerChave: false })));
    setPadrao(ia.padrao);
    setLogins(Object.fromEntries(ia.provedores.map((p) => [p.id, p.login ?? { conectado: false, texto: "" }])));
  }, [ia]);
  // Enquanto uma janela de login está aberta, consulta /api/ia a cada 3s e para quando conectar.
  useEffect(() => {
    if (!entrando) return;
    const id = entrando;
    let tentativas = 0;
    const timer = window.setInterval(async () => {
      tentativas++;
      if (tentativas > 60) {
        setEntrando(null);
        return;
      }
      try {
        const resp = await getJSON<IAView>("/api/ia");
        const alvo = resp.provedores.find((x) => x.id === id);
        if (!alvo?.login) return;
        setLogins((m) => ({ ...m, [id]: alvo.login as LoginInfo }));
        if (alvo.login.conectado) {
          setEntrando(null);
          setStatus({ tipo: "ok", texto: `Login concluído: ${alvo.login.texto}` });
        }
      } catch {
        /* tenta de novo no próximo ciclo */
      }
    }, 3000);
    return () => window.clearInterval(timer);
  }, [entrando]);
  function verificarLogin() {
    getJSON<IAView>("/api/ia")
      .then((resp) => {
        setLogins(Object.fromEntries(resp.provedores.map((p) => [p.id, p.login ?? { conectado: false, texto: "" }])));
        const alvo = entrando ? resp.provedores.find((x) => x.id === entrando) : undefined;
        if (alvo?.login?.conectado) {
          setEntrando(null);
          setStatus({ tipo: "ok", texto: `Login concluído: ${alvo.login.texto}` });
        }
      })
      .catch((err) => setStatus({ tipo: "erro", texto: (err as Error).message }));
  }
  async function entrar(p: ProvedorIA) {
    setStatus(null);
    try {
      const resp = await getJSON<{ mensagem: string }>("/api/ia/login", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ id: p.id }),
      });
      setEntrando(p.id);
      setStatus({ tipo: "ok", texto: resp.mensagem });
    } catch (err) {
      setStatus({ tipo: "erro", texto: (err as Error).message });
    }
  }
  const base = useMemo(
    () => assinaturaIA(ia?.padrao ?? "", (ia?.provedores ?? []).map((p) => ({ ...p, chave: "", removerChave: false }))),
    [ia],
  );
  const atual = useMemo(() => assinaturaIA(padrao, provedores), [padrao, provedores]);
  const sujo = !!ia && base !== atual;
  useEffect(() => {
    setTestes({});
  }, [atual]);
  useEffect(() => {
    aoMudarSujo(sujo);
  }, [sujo]);
  useEffect(() => {
    if (!sujo) return;
    const h = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", h);
    return () => window.removeEventListener("beforeunload", h);
  }, [sujo]);
  function alterar(chave: string, campo: keyof ProvedorIA, valor: string | boolean) {
    const atual = provedores.find((p) => chaveDoProvedor(p) === chave);
    if (atual && campo === "id" && padrao === atual.id) setPadrao(String(valor));
    setProvedores((ps) =>
      ps.map((p) => {
        if (chaveDoProvedor(p) !== chave) return p;
        const novo = { ...p, [campo]: valor } as ProvedorIA;
        if (campo === "tipo" && valor === "api") {
          novo.protocolo = novo.protocolo || PROTOCOLOS_API[0].valor;
          novo.baseUrl = novo.baseUrl || "";
          novo.modelos = novo.modelos ?? [];
        } else if (campo === "tipo" && p.tipo === "api") {
          novo.protocolo = "";
          novo.baseUrl = "";
          novo.modelos = [];
        }
        return novo;
      }),
    );
    setStatus(null);
  }
  function remover(chave: string) {
    setProvedores((ps) => {
      if (ps.length <= 1) return ps;
      const restantes = ps.filter((p) => chaveDoProvedor(p) !== chave);
      const removido = ps.find((p) => chaveDoProvedor(p) === chave);
      if (removido && padrao === removido.id) setPadrao(restantes[0]?.id || "");
      return restantes;
    });
    setStatus(null);
  }
  function adicionar(tipo: "personalizado" | "api") {
    if (provedores.length >= 12) {
      setStatus({ tipo: "erro", texto: "Máximo de 12 provedores." });
      return;
    }
    const id = (tipo === "api" ? "api-" : "custom-") + Date.now().toString(36) + Math.random().toString(36).slice(2, 6);
    const chaveLocal = `${id}#novo`;
    setProvedores((ps) => [
      ...ps,
      tipo === "api"
        ? {
            id,
            chaveLocal,
            nome: "Nova API",
            tipo: "api",
            protocolo: PROTOCOLOS_API[0].valor,
            baseUrl: "",
            modelos: [],
            modelo: "",
            chave: "",
            chaveDefinida: false,
            disponivel: false,
          }
        : { id, chaveLocal, nome: "Novo CLI", tipo: "personalizado", comando: "", argumentos: "", modelo: "", chaveEnv: "", chave: "", chaveDefinida: false, disponivel: false },
    ]);
    setStatus(null);
  }
  function alterarModelo(chave: string, indice: number, valor: string) {
    setProvedores((ps) =>
      ps.map((p) => {
        if (chaveDoProvedor(p) !== chave) return p;
        const modelos = [...(p.modelos ?? [])];
        const antigo = modelos[indice] ?? "";
        modelos[indice] = valor;
        const modelo = !p.modelo || p.modelo === antigo ? valor : p.modelo;
        return { ...p, modelos, modelo };
      }),
    );
    setStatus(null);
  }
  function removerModelo(chave: string, indice: number) {
    setProvedores((ps) =>
      ps.map((p) => {
        if (chaveDoProvedor(p) !== chave) return p;
        const modelos = [...(p.modelos ?? [])];
        const removido = modelos.splice(indice, 1)[0];
        let modelo = p.modelo || "";
        if (modelo === removido) modelo = modelos.find((m) => m.trim() !== "") || "";
        return { ...p, modelos, modelo };
      }),
    );
    setStatus(null);
  }
  function alternarModelo(chave: string, nome: string, marcado: boolean) {
    setProvedores((ps) =>
      ps.map((p) => {
        if (chaveDoProvedor(p) !== chave) return p;
        const atuais = p.modelos ?? [];
        const modelos = marcado ? (atuais.includes(nome) ? atuais : [...atuais, nome]) : atuais.filter((m) => m !== nome);
        let modelo = p.modelo || "";
        if (marcado && !modelo) modelo = nome;
        if (!marcado && modelo === nome) modelo = modelos.find((m) => m.trim() !== "") || "";
        return { ...p, modelos, modelo };
      }),
    );
    setStatus(null);
  }
  async function buscarModelos(p: ProvedorIA) {
    const chave = chaveDoProvedor(p);
    if (!p.protocolo || !p.baseUrl) {
      setBuscaModelos((m) => ({ ...m, [chave]: { erro: "Informe o protocolo e a Base URL antes de buscar." } }));
      return;
    }
    setBuscaModelos((m) => ({ ...m, [chave]: { carregando: true } }));
    try {
      const resp = await getJSON<{ modelos: string[] }>("/api/ia/modelos", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ id: p.id, protocolo: p.protocolo, baseUrl: p.baseUrl, chave: p.chave || "", removerChave: !!p.removerChave }),
      });
      setBuscaModelos((m) => ({ ...m, [chave]: { opcoes: resp.modelos } }));
    } catch (err) {
      setBuscaModelos((m) => ({ ...m, [chave]: { erro: (err as Error).message } }));
    }
  }
  async function testarResposta(p: ProvedorIA) {
    const chave = chaveDoProvedor(p);
    setTestes((m) => ({ ...m, [chave]: { carregando: true } }));
    try {
      const resultado = await getJSON<ResultadoTesteIA>("/api/ia/teste", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          id: p.id,
          nome: p.nome || "",
          tipo: p.tipo,
          modelo: p.modelo || "",
          comando: p.comando || "",
          argumentos: p.argumentos || "",
          chaveEnv: p.chaveEnv || "",
          chave: p.chave || "",
          removerChave: !!p.removerChave,
          protocolo: p.protocolo || "",
          baseUrl: p.baseUrl || "",
          modelos: p.modelos ?? [],
        }),
      });
      setTestes((m) => ({ ...m, [chave]: { resultado } }));
    } catch (err) {
      setTestes((m) => ({ ...m, [chave]: { erro: (err as Error).message } }));
    }
  }
  async function salvar() {
    if (salvando || !ia) return;
    setSalvando(true);
    setStatus(null);
    try {
      const resp = await getJSON<IAView>("/api/ia", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          padrao,
          provedores: provedores.map((p) => ({
            id: p.id,
            nome: p.nome,
            tipo: p.tipo,
            modelo: p.modelo || "",
            comando: p.comando || "",
            argumentos: p.argumentos || "",
            chaveEnv: p.chaveEnv || "",
            chave: p.chave || "",
            removerChave: !!p.removerChave,
            protocolo: p.protocolo || "",
            baseUrl: p.baseUrl || "",
            modelos: (p.modelos || []).map((m) => m.trim()).filter(Boolean),
          })),
        }),
      });
      aoAtualizar(resp);
      setStatus({ tipo: "ok", texto: "Configurações salvas." });
    } catch (err) {
      setStatus({ tipo: "erro", texto: (err as Error).message });
    } finally {
      setSalvando(false);
    }
  }
  const carregando = !ia && !erroConexao;
  return (
    <section className="ia" aria-labelledby="titulo-ia">
      <div className="ia__topo">
        <div>
          <p className="kicker">TRADUÇÃO COM IA</p>
          <h1 id="titulo-ia" className="cond titulo-tela">
            Inteligência artificial
          </h1>
          <p className="ia__intro">
            Escolha qual CLI de agente ou API compatível traduz as HQs para português-BR seguindo a skill <code>hq-traducao-ptbr</code>. A tradução
            roda em segundo plano e salva uma cópia <code>[PT-BR]</code> ao lado do PDF original. O login dos CLIs oficiais usa as assinaturas Claude
            Pro/Max, ChatGPT Plus/Pro e Google AI Pro pelo botão de cada provedor; os tokens ficam no seu computador e nunca aparecem aqui. Chaves de
            API têm cobrança por uso. Para gateways compatíveis com OpenAI, Anthropic ou Gemini, adicione uma API compatível com protocolo, Base URL e
            modelos.
          </p>
        </div>
        <div className="ia__topo-acoes">
          {sujo && (
            <span className="tag tag--aviso" role="status">
              alterações não salvas
            </span>
          )}
          <button type="button" className="btn btn--acao" onClick={salvar} disabled={salvando || !ia || !sujo}>
            {salvando ? "Salvando..." : "Salvar"}
          </button>
        </div>
      </div>
      {erroConexao && !ia && (
        <div className="aviso" role="alert">
          <span>Não foi possível carregar as configurações de IA: {erroConexao}</span>
          <button type="button" className="btn-link" onClick={aoRecarregar}>
            Tentar de novo
          </button>
        </div>
      )}
      {status && (
        <p className={status.tipo === "ok" ? "aviso aviso--ok" : "aviso"} role={status.tipo === "erro" ? "alert" : "status"}>
          {status.texto}
        </p>
      )}
      {carregando && <p className="ia__carregando">Carregando provedores...</p>}
      {ia && (
        <>
          <ul className="provedores">
            {provedores.map((p) => {
              const chave = chaveDoProvedor(p);
              const ehAPI = p.tipo === "api";
              const personalizado = p.tipo === "personalizado";
              const login = logins[p.id] ?? { conectado: false, texto: "" };
              const podeEntrar = !personalizado && !!p.disponivel;
              const rotuloLogin = p.tipo === "claude" ? "Entrar com Claude" : p.tipo === "codex" ? "Entrar com OpenAI" : "Entrar com Google";
              const busca = buscaModelos[chave] ?? {};
              const teste = testes[chave] ?? {};
              const protocolo = PROTOCOLOS_API.find((x) => x.valor === p.protocolo) ?? PROTOCOLOS_API[0];
              const modelos = p.modelos ?? [];
              const modeloPadrao = p.modelo || modelos.find((m) => m.trim() !== "") || "";
              return (
                <li key={chave} className="provedor">
                  <div className="provedor__topo">
                    <h2>{p.nome || p.id || (ehAPI ? "Nova API" : "Novo CLI")}</h2>
                    <span className={`tag ${p.disponivel ? "tag--ok" : "tag--erro"}`}>
                      {ehAPI ? (p.disponivel ? "pronta" : "incompleta") : p.disponivel ? "instalado" : "não encontrado"}
                    </span>
                    <label className="provedor__padrao">
                      <input type="radio" name="padrao-ia" checked={padrao === p.id} onChange={() => setPadrao(p.id)} />
                      <span>padrão</span>
                    </label>
                    {provedores.length > 1 && (
                      <button type="button" className="icone-btn icone-btn--mini" onClick={() => remover(chave)} aria-label={`Remover provedor ${p.nome || p.id || "sem nome"}`} title="Remover provedor">
                        <Icone nome="lixeira" tam={16} />
                      </button>
                    )}
                  </div>
                  {!ehAPI && (
                    <div className="provedor__login">
                      <span className={`tag ${login.conectado ? "tag--ok" : "tag--neutra"}`}>{login.conectado ? "conectado" : "sem login"}</span>
                      <span className="provedor__login-texto">{login.texto}</span>
                      {podeEntrar && !login.conectado && (
                        <button type="button" className="btn btn--sec btn--mini" onClick={() => entrar(p)} disabled={entrando === p.id}>
                          {entrando === p.id ? "Aguardando login..." : rotuloLogin}
                        </button>
                      )}
                      {podeEntrar && (
                        <button type="button" className="btn-link" onClick={verificarLogin}>
                          Verificar login
                        </button>
                      )}
                    </div>
                  )}
                  {ehAPI ? (
                    <>
                      <div className="provedor__campos">
                        <label className="campo">
                          <span>Provider ID</span>
                          <input
                            type="text"
                            value={p.id}
                            onChange={(e) => alterar(chave, "id", e.target.value.toLowerCase())}
                            placeholder="ex.: acme-gateway"
                            aria-invalid={!idAPIValido(p.id)}
                            autoComplete="off"
                            spellCheck={false}
                          />
                          <small>Identificador em minúsculas, começando por letra (letras, números e hífen).</small>
                        </label>
                        <label className="campo">
                          <span>Nome de exibição</span>
                          <input type="text" value={p.nome || ""} onChange={(e) => alterar(chave, "nome", e.target.value)} placeholder="ex.: Meu gateway" />
                        </label>
                        <label className="campo">
                          <span>Protocolo da API</span>
                          <select value={protocolo.valor} onChange={(e) => alterar(chave, "protocolo", e.target.value)}>
                            {PROTOCOLOS_API.map((x) => (
                              <option key={x.valor} value={x.valor}>
                                {x.nome}
                              </option>
                            ))}
                          </select>
                        </label>
                        <label className="campo">
                          <span>Base URL</span>
                          <input
                            type="text"
                            value={p.baseUrl || ""}
                            onChange={(e) => alterar(chave, "baseUrl", e.target.value)}
                            placeholder={protocolo.exemplo}
                            inputMode="url"
                            autoComplete="off"
                            spellCheck={false}
                          />
                        </label>
                        <label className="campo campo--largo">
                          <span>Chave de API{protocolo.valor === "google-generative-ai" ? " (obrigatória)" : " (opcional)"}</span>
                          <input
                            type="password"
                            value={p.chave || ""}
                            onChange={(e) => setProvedores((ps) => ps.map((x) => (chaveDoProvedor(x) === chave ? { ...x, chave: e.target.value, removerChave: false } : x)))}
                            placeholder={
                              p.chaveDefinida
                                ? "•••••• salva — digite para trocar"
                                : protocolo.valor === "google-generative-ai"
                                  ? "obrigatória para o Gemini API"
                                  : "opcional — some gateways aceitam sem chave"
                            }
                            autoComplete="new-password"
                          />
                        </label>
                        {p.chaveDefinida && (
                          <p className="provedor__chave-salva">
                            <span>Chave salva neste computador.</span>
                            <button
                              type="button"
                              className="btn-link"
                              onClick={() =>
                                setProvedores((ps) => ps.map((x) => (chaveDoProvedor(x) === chave ? { ...x, chaveDefinida: false, chave: "", removerChave: true } : x)))
                              }
                            >
                              Remover chave
                            </button>
                          </p>
                        )}
                        <div className="campo campo--largo api-modelos">
                          <div className="api-modelos__cabeca">
                            <span className="api-modelos__titulo">Modelos</span>
                            <button type="button" className="btn btn--sec btn--mini" onClick={() => buscarModelos(p)} disabled={!!busca.carregando}>
                              {busca.carregando ? "Buscando..." : "Buscar modelos disponíveis"}
                            </button>
                            <button
                              type="button"
                              className="btn btn--sec btn--mini"
                              onClick={() => {
                                setProvedores((ps) => ps.map((x) => (chaveDoProvedor(x) === chave ? { ...x, modelos: [...(x.modelos ?? []), ""] } : x)));
                                setStatus(null);
                              }}
                            >
                              <Icone nome="mais" tam={14} />
                              Adicionar modelo
                            </button>
                          </div>
                          {busca.erro && (
                            <p className="api-modelos__erro" role="alert">
                              {busca.erro} Você ainda pode adicionar modelos manualmente.
                            </p>
                          )}
                          {busca.opcoes && busca.opcoes.length > 0 && (
                            <div className="api-modelos__opcoes" role="group" aria-label="Modelos encontrados na API">
                              <p className="api-modelos__sub">Encontrados na API — marque os que quer usar:</p>
                              {busca.opcoes.map((m) => (
                                <label key={m} className="api-modelos__opcao">
                                  <input type="checkbox" checked={modelos.includes(m)} onChange={(e) => alternarModelo(chave, m, e.target.checked)} />
                                  <code>{m}</code>
                                </label>
                              ))}
                            </div>
                          )}
                          {modelos.length === 0 ? (
                            <p className="api-modelos__vazio">Nenhum modelo ainda. Busque na API ou adicione o id manualmente.</p>
                          ) : (
                            <ul className="api-modelos__lista">
                              {modelos.map((m, i) => (
                                <li key={i} className="api-modelos__item">
                                  <input
                                    type="radio"
                                    name={`modelo-${chave}`}
                                    checked={!!m && modeloPadrao === m}
                                    onChange={() => alterar(chave, "modelo", m)}
                                    disabled={!m}
                                    aria-label={`Usar ${m || "este modelo"} como modelo padrão`}
                                    title="Usar este modelo na tradução"
                                  />
                                  <input
                                    type="text"
                                    value={m}
                                    onChange={(e) => alterarModelo(chave, i, e.target.value)}
                                    placeholder="id do modelo, ex.: deepseek-chat"
                                    aria-label={`Modelo ${i + 1}`}
                                    autoComplete="off"
                                    spellCheck={false}
                                  />
                                  <button
                                    type="button"
                                    className="icone-btn icone-btn--mini"
                                    onClick={() => removerModelo(chave, i)}
                                    aria-label={`Remover modelo ${m || i + 1}`}
                                    title="Remover modelo"
                                  >
                                    <Icone nome="lixeira" tam={14} />
                                  </button>
                                </li>
                              ))}
                            </ul>
                          )}
                          <small>O modelo marcado com a bolinha é o usado na tradução.</small>
                        </div>
                      </div>
                      <p className="provedor__dica">
                        A tradução usa a API diretamente: a skill <code>hq-traducao-ptbr</code> extrai as páginas, o modelo (precisa aceitar imagens) devolve a
                        tradução e as coordenadas dos balões de cada página, e o PDF PT-BR é renderizado no fim. A precisão das coordenadas varia por modelo.
                      </p>
                    </>
                  ) : (
                    <>
                      <div className="provedor__campos">
                        <label className="campo">
                          <span>Nome</span>
                          <input type="text" value={p.nome || ""} onChange={(e) => alterar(chave, "nome", e.target.value)} placeholder="ex.: Meu CLI" />
                        </label>
                        <label className="campo">
                          <span>Tipo</span>
                          <select value={p.tipo} onChange={(e) => alterar(chave, "tipo", e.target.value)}>
                            {Object.entries(TIPO_TXT).map(([valor, texto]) => (
                              <option key={valor} value={valor}>
                                {texto}
                              </option>
                            ))}
                          </select>
                        </label>
                        <label className="campo">
                          <span>Modelo (opcional)</span>
                          <input type="text" value={p.modelo || ""} onChange={(e) => alterar(chave, "modelo", e.target.value)} placeholder="padrão do CLI" />
                        </label>
                        {personalizado && (
                          <>
                            <label className="campo campo--largo">
                              <span>Comando</span>
                              <input type="text" value={p.comando || ""} onChange={(e) => alterar(chave, "comando", e.target.value)} placeholder="ex.: t3-cli ou C:\caminho\do\cli.exe" />
                            </label>
                            <label className="campo campo--largo">
                              <span>Argumentos</span>
                              <input
                                type="text"
                                value={p.argumentos || ""}
                                onChange={(e) => alterar(chave, "argumentos", e.target.value)}
                                placeholder="ex.: run --dir {trabalho} --model {modelo} --prompt {prompt}"
                              />
                              <small>
                                Variáveis: <code>{"{prompt}"}</code> <code>{"{trabalho}"}</code> <code>{"{skill}"}</code> <code>{"{hqs}"}</code>{" "}
                                <code>{"{modelo}"}</code> — se não usar <code>{"{prompt}"}</code>, o prompt vai no fim.
                              </small>
                            </label>
                          </>
                        )}
                        <label className="campo">
                          <span>Chave de API (opcional)</span>
                          <input
                            type="password"
                            value={p.chave || ""}
                            onChange={(e) => setProvedores((ps) => ps.map((x) => (chaveDoProvedor(x) === chave ? { ...x, chave: e.target.value, removerChave: false } : x)))}
                            placeholder={p.chaveDefinida ? "•••••• salva — digite para trocar" : "vazia = usa o login do CLI ou a variável do ambiente"}
                            autoComplete="new-password"
                          />
                        </label>
                        <label className="campo">
                          <span>Variável da chave (opcional)</span>
                          <input type="text" value={p.chaveEnv || ""} onChange={(e) => alterar(chave, "chaveEnv", e.target.value)} placeholder="ex.: OPENAI_API_KEY" />
                        </label>
                        {p.chaveDefinida && (
                          <p className="provedor__chave-salva">
                            <span>Chave salva neste computador.</span>
                            <button
                              type="button"
                              className="btn-link"
                              onClick={() =>
                                setProvedores((ps) => ps.map((x) => (chaveDoProvedor(x) === chave ? { ...x, chaveDefinida: false, chave: "", removerChave: true } : x)))
                              }
                            >
                              Remover chave
                            </button>
                          </p>
                        )}
                      </div>
                      <p className="provedor__dica">
                        {p.tipo === "agy" && "Usa o login do Google AI Pro pelo CLI agy (detectado no PATH ou em %LOCALAPPDATA%\\agy\\bin)."}
                        {p.tipo === "claude" && "Usa o login do Claude Code (assinatura Pro/Max) ou a chave da variável ANTHROPIC_API_KEY do ambiente."}
                        {p.tipo === "codex" && "Usa o login do Codex CLI ou a chave OPENAI_API_KEY. Executa com permissões liberadas para escrever o PDF na pasta de HQs."}
                        {personalizado && "Qualquer CLI de agente que aceite um prompt e trabalhe na pasta indicada. Comando e argumentos são validados ao salvar."}
                      </p>
                    </>
                  )}
                  <div className="provedor__acoes">
                    <button
                      type="button"
                      className="btn btn--sec btn--mini"
                      onClick={() => testarResposta(p)}
                      disabled={!!teste.carregando}
                      title={`Pergunta: ${PERGUNTA_TESTE_IA} (resposta esperada: Thanos)`}
                    >
                      {teste.carregando ? "Testando..." : "Testar resposta"}
                    </button>
                    {teste.carregando && (
                      <p className="provedor__teste" role="status">
                        Aguardando resposta da IA...
                      </p>
                    )}
                    {!teste.carregando && teste.erro && (
                      <p className="provedor__teste provedor__teste--erro" role="alert">
                        Não respondeu: {teste.erro}
                      </p>
                    )}
                    {!teste.carregando && teste.resultado?.erro && (
                      <p className="provedor__teste provedor__teste--erro" role="alert">
                        Não respondeu: {teste.resultado.erro}
                      </p>
                    )}
                    {!teste.carregando && teste.resultado && !teste.resultado.erro && (
                      <p className={`provedor__teste ${teste.resultado.correto ? "provedor__teste--ok" : "provedor__teste--erro"}`} role="status">
                        {teste.resultado.correto ? "Respondeu corretamente" : "Respondeu, mas não citou “Thanos”"} em{" "}
                        {(teste.resultado.duracaoMs / 1000).toFixed(1)}s
                        {teste.resultado.resposta ? `: “${teste.resultado.resposta}”` : ""}
                      </p>
                    )}
                  </div>
                  <details className="provedor__ajuda">
                    <summary>Como configurar: {TIPO_TXT[p.tipo] || p.tipo}</summary>
                    <div className="provedor__ajuda-corpo">
                      <AjudaProvedor tipo={p.tipo} />
                      <p>
                        O botão “Testar resposta” pergunta “{PERGUNTA_TESTE_IA}” e considera correto quando a resposta cita “Thanos”. O teste não salva
                        configuração nem traduz páginas.
                      </p>
                    </div>
                  </details>
                </li>
              );
            })}
          </ul>
          <div className="ia__rodape">
            <button type="button" className="btn btn--sec" onClick={() => adicionar("personalizado")}>
              <Icone nome="mais" tam={16} />
              Adicionar CLI personalizado
            </button>
            <button type="button" className="btn btn--sec" onClick={() => adicionar("api")}>
              <Icone nome="mais" tam={16} />
              Adicionar API compatível
            </button>
            <p>As chaves ficam salvas apenas neste computador, no arquivo de configuração local do aplicativo.</p>
          </div>
        </>
      )}
    </section>
  );
}
function IlustracaoCaverna() {
  return (
    <svg className="caverna-svg" viewBox="0 0 560 220" role="img" aria-label="Ilustração de uma caverna com estante de gibis e morcegos" preserveAspectRatio="xMidYMid meet">
      <defs>
        <pattern id="ret" width="6" height="6" patternUnits="userSpaceOnUse">
          <circle cx="1.5" cy="1.5" r="1" fill="currentColor" opacity="0.28" />
        </pattern>
      </defs>
      <rect x="1" y="1" width="558" height="218" fill="var(--rebaixo)" stroke="var(--linha)" strokeWidth="2" />
      <g className="caverna-svg__tinta" fill="var(--tinta)">
        <path d="M0 220V118c34-44 70-64 112-58 18-34 52-52 92-46 26-30 70-34 104-8 38-8 72 4 96 28 34-2 64 16 84 44 26 0 50 14 72 40v102z" />
        <path className="caverna-svg__papel" d="M64 220v-72c0-6 5-10 11-10h28c6 0 11 4 11 10v72H92v-58h-6v58zm52 0v-58h-6v58zm92 0v-86c0-8 7-14 15-14h12v100h-8v-70h-6v70zm126 0v-66h44v66h-10v-48h-8v48h-8v-48h-8v48zm96 0v-90c0-8 6-14 14-14h30v104h-8v-76h-6v76h-8v-76h-6v76z" fill="var(--superficie)" />
      </g>
      <path d="M0 220V118c34-44 70-64 112-58 18-34 52-52 92-46 26-30 70-34 104-8 38-8 72 4 96 28 34-2 64 16 84 44 26 0 50 14 72 40v102z" fill="url(#ret)" />
      <g className="caverna-svg__morcego" fill="var(--tinta)">
        <path d="M382 52c8-8 14-4 20-12 4 10 8 12 18 10-6 6-8 12-6 18-6-4-12-2-16 4-2-6-8-8-14-6 4-4 4-10-2-14z" />
        <path d="M440 84c5-5 9-2 12-7 3 6 5 7 11 6-4 4-5 7-4 11-4-2-7-1-10 3-1-4-5-5-9-4 3-2 3-6 0-9z" />
      </g>
      <circle cx="118" cy="44" r="22" fill="var(--acao)" />
      <path d="M118 28a16 16 0 1 0 14 24 19 19 0 0 1-14-24z" fill="var(--rebaixo)" />
      <g fill="var(--marca)">
        <rect x="36" y="26" width="6" height="6" />
        <rect x="212" y="22" width="6" height="6" />
        <rect x="320" y="40" width="6" height="6" />
        <rect x="496" y="26" width="6" height="6" />
      </g>
      <g stroke="var(--tinta)" strokeWidth="2" fill="var(--acao)">
        <rect x="160" y="158" width="12" height="42" />
        <rect x="174" y="150" width="10" height="50" fill="var(--marca)" />
        <rect x="186" y="160" width="12" height="40" fill="var(--superficie)" />
        <rect x="200" y="152" width="9" height="48" fill="var(--tinta)" />
        <rect x="211" y="158" width="12" height="42" fill="var(--superficie)" />
      </g>
    </svg>
  );
}
function acharIrmao(item: ItemBiblioteca, itens: ItemBiblioteca[]): { ptbr?: ItemBiblioteca; original?: ItemBiblioteca } {
  const mesmaSerie = itens.filter((x) => x.serie === item.serie);
  const alvo = normalizar(item.nome);
  if (item.ptbr) return { ptbr: item, original: mesmaSerie.find((x) => !x.ptbr && normalizar(x.nome) === alvo) };
  return { ptbr: mesmaSerie.find((x) => x.ptbr && normalizar(x.nome) === alvo), original: item };
}
export default function App() {
  const inicial = useMemo(() => lerUrl(), []);
  const [aba, setAba] = useState<Aba>(inicial.aba);
  const [q, setQ] = useState(inicial.q);
  const [consultaFeita, setConsultaFeita] = useState(inicial.q);
  const [buscando, setBuscando] = useState(false);
  const [cards, setCards] = useState<Card[] | null>(null);
  const [avisoBusca, setAvisoBusca] = useState("");
  const [erroBusca, setErroBusca] = useState("");
  const [limite, setLimite] = useState(10);
  const [recentes, setRecentes] = useState<string[]>(() => {
    const v = LS.get<unknown>("batcave.buscas", []);
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === "string").slice(0, 6) : [];
  });
  const [rotaLeitor, setRotaLeitor] = useState(inicial.leitor || null);
  const [cardSerie, setCardSerie] = useState<Card | null>(null);
  const [serie, setSerie] = useState<Serie | null>(null);
  const [carregandoSerie, setCarregandoSerie] = useState(false);
  const [erroSerie, setErroSerie] = useState("");
  const [selecionados, setSelecionados] = useState<Set<number>>(new Set());
  const [paginas, setPaginas] = useState<Record<number, string>>({});
  const [totaisPaginas, setTotaisPaginas] = useState<Record<number, number>>({});
  const totaisBuscandoRef = useRef<Set<number>>(new Set());
  const [filtroEdicoes, setFiltroEdicoes] = useState("");
  const [faixasAbertas, setFaixasAbertas] = useState(false);
  const [formato, setFormato] = useState<Formato>(() => lerFormato(LS.get("batcave.formato", "pdf")));
  const [qualidade, setQualidade] = useState<Qualidade>(() => lerQualidade(LS.get("batcave.qualidade", "alta")));
  const [traduzirPref, setTraduzirPref] = useState(false);
  const [maisFormatos, setMaisFormatos] = useState(false);
  const [previa, setPrevia] = useState<{ leitor: string; edicao: Capitulo; tituloSerie: string } | null>(null);
  const [rascunho, setRascunho] = useState(false);
  const ultimoClicadoRef = useRef<number | null>(null);
  const [iniciando, setIniciando] = useState(false);
  const [carrinho, setCarrinho] = useState<GrupoCarrinho[]>(carregarCarrinhoInicial);
  const [erroPilha, setErroPilha] = useState("");
  const [pilhaAberta, setPilhaAberta] = useState(false);
  const [aviso, setAviso] = useState<Avanco | null>(null);
  const avisoTimer = useRef<number | null>(null);
  const [ia, setIa] = useState<IAView | null>(null);
  const [iaErro, setIaErro] = useState("");
  const [iaSujo, setIaSujo] = useState(false);
  const [provedorSel, setProvedorSel] = useState<string>(() => LS.get<string>("batcave.provedor", ""));
  const [idsTrabalhos, setIdsTrabalhos] = useState<string[]>(carregarIdsTrabalhos);
  const [trabalhos, setTrabalhos] = useState<Record<string, JobView>>({});
  const [estado, setEstado] = useState<EstadoResp | null>(null);
  const [acompanhados, setAcompanhados] = useState<Acompanhada[]>(carregarAcompanhados);
  const [verificandoAcomp, setVerificandoAcomp] = useState(false);
  const verificandoRef = useRef(false);
  const [itensBiblioteca, setItensBiblioteca] = useState<ItemBiblioteca[]>([]);
  const [bibliotecaCarregando, setBibliotecaCarregando] = useState(false);
  const [bibliotecaErro, setBibliotecaErro] = useState("");
  const [categoriaBiblioteca, setCategoriaBiblioteca] = useState<CategoriaBiblioteca>("todas");
  const [filtroBiblioteca, setFiltroBiblioteca] = useState("");
  const [gruposExpandidos, setGruposExpandidos] = useState<Set<string>>(new Set());
  const [thumbsFalhas, setThumbsFalhas] = useState<Set<string>>(new Set());
  const [progresso, setProgresso] = useState<Progresso>(() => {
    const v = LS.get<unknown>("batcave.progresso", {});
    return v && typeof v === "object" && !Array.isArray(v) ? (v as Progresso) : {};
  });
  const [leitorArquivo, setLeitorArquivo] = useState<string | null>(null);
  const [leitorMeta, setLeitorMeta] = useState<LeitorMeta | null>(null);
  const [leitorPagina, setLeitorPagina] = useState(1);
  const [leitorCarregando, setLeitorCarregando] = useState(false);
  const [leitorErro, setLeitorErro] = useState("");
  const [leitorImgCarregando, setLeitorImgCarregando] = useState(true);
  const [leitorImgErro, setLeitorImgErro] = useState(false);
  const paginaUrlRef = useRef(inicial.pagina);
  const popRef = useRef<(u: ReturnType<typeof lerUrl>) => void>(() => {});

  function mostrarAviso(texto: string, acao?: Avanco["acao"]) {
    if (avisoTimer.current) window.clearTimeout(avisoTimer.current);
    setAviso({ texto, acao });
    avisoTimer.current = window.setTimeout(() => setAviso(null), 8000);
  }
  useEffect(() => {
    return () => {
      if (avisoTimer.current) window.clearTimeout(avisoTimer.current);
    };
  }, []);
  useEffect(() => {
    LS.set("batcave.carrinho", carrinho);
  }, [carrinho]);
  useEffect(() => {
    LS.set("batcave.trabalhos", idsTrabalhos);
  }, [idsTrabalhos]);
  useEffect(() => {
    LS.set("batcave.formato", formato);
  }, [formato]);
  useEffect(() => {
    LS.set("batcave.qualidade", qualidade);
  }, [qualidade]);
  useEffect(() => {
    LS.set("batcave.buscas", recentes);
  }, [recentes]);
  useEffect(() => {
    LS.set("batcave.acompanhados", acompanhados);
  }, [acompanhados]);
  useEffect(() => {
    LS.set("batcave.progresso", progresso);
  }, [progresso]);
  useEffect(() => {
    LS.set("batcave.provedor", provedorSel);
  }, [provedorSel]);

  async function recarregarIA() {
    try {
      const r = await getJSON<IAView>("/api/ia");
      setIa(r);
      setIaErro("");
    } catch (err) {
      setIaErro((err as Error).message);
    }
  }
  useEffect(() => {
    void recarregarIA();
  }, []);
  useEffect(() => {
    if (!ia || ia.provedores.length === 0) return;
    const ids = ia.provedores.map((p) => p.id);
    if (ids.includes(provedorSel)) return;
    const padrao = ia.provedores.find((p) => p.id === ia.padrao && p.disponivel) ?? ia.provedores.find((p) => p.disponivel) ?? ia.provedores[0];
    setProvedorSel(padrao.id);
  }, [ia, provedorSel]);
  function escolherProvedor(id: string) {
    setProvedorSel(id);
    setErroPilha("");
  }
  async function carregarEstado() {
    try {
      setEstado(await getJSON<EstadoResp>("/api/estado"));
    } catch {
      /* mantém o último valor conhecido */
    }
  }
  useEffect(() => {
    void carregarEstado();
  }, []);
  async function carregarBiblioteca() {
    setBibliotecaCarregando(true);
    try {
      const [b, e] = await Promise.all([getJSON<BibliotecaResp>("/api/biblioteca"), getJSON<EstadoResp>("/api/estado")]);
      setItensBiblioteca(b.itens || []);
      setEstado(e);
      setBibliotecaErro("");
    } catch (err) {
      setBibliotecaErro((err as Error).message);
    } finally {
      setBibliotecaCarregando(false);
    }
  }
  useEffect(() => {
    if (aba === "biblioteca") void carregarBiblioteca();
  }, [aba]);
  async function verificarAcompanhados() {
    if (verificandoRef.current || acompanhados.length === 0) return;
    verificandoRef.current = true;
    setVerificandoAcomp(true);
    try {
      const atualizados = await Promise.all(
        acompanhados.map(async (a) => {
          try {
            const sr = await getJSON<Serie>(`/api/serie?leitor=${encodeURIComponent(a.leitor)}`);
            return { ...a, titulo: sr.titulo || a.titulo, capa: sr.poster || a.capa, total: sr.capitulos.length };
          } catch {
            return a;
          }
        }),
      );
      setAcompanhados(atualizados);
    } finally {
      verificandoRef.current = false;
      setVerificandoAcomp(false);
    }
  }
  useEffect(() => {
    if (aba === "acompanhando" && acompanhados.length > 0) void verificarAcompanhados();
  }, [aba]);

  // Busca os trabalhos salvos e continua atualizando os que estão em andamento.
  useEffect(() => {
    if (idsTrabalhos.length === 0) return;
    let vivo = true;
    async function tick() {
      if (document.hidden) return;
      const alvos = idsTrabalhos.filter((id) => {
        const j = trabalhos[id];
        return !j || ehAtivo(j.status);
      });
      if (alvos.length === 0) return;
      const respostas = await Promise.allSettled(alvos.map((id) => getJSON<JobView>(`/api/jobs/${id}`)));
      if (!vivo) return;
      const atualizacoes: Record<string, JobView> = {};
      const sumiram: string[] = [];
      respostas.forEach((r, i) => {
        if (r.status === "fulfilled") atualizacoes[alvos[i]] = r.value;
        else if (String((r.reason as Error)?.message || "").includes("não encontrado")) sumiram.push(alvos[i]);
      });
      if (Object.keys(atualizacoes).length > 0) setTrabalhos((t) => ({ ...t, ...atualizacoes }));
      if (sumiram.length > 0) {
        setIdsTrabalhos((ids) => ids.filter((id) => !sumiram.includes(id)));
        setTrabalhos((t) => {
          const novo = { ...t };
          sumiram.forEach((id) => delete novo[id]);
          return novo;
        });
      }
    }
    void tick();
    const timer = window.setInterval(() => void tick(), 900);
    const aoVoltarVisivel = () => {
      if (!document.hidden) void tick();
    };
    document.addEventListener("visibilitychange", aoVoltarVisivel);
    return () => {
      vivo = false;
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", aoVoltarVisivel);
    };
  }, [idsTrabalhos, trabalhos]);
  const trabalhosLista = idsTrabalhos.map((id) => trabalhos[id]).filter((j): j is JobView => !!j);
  const ativosCount = trabalhosLista.filter((j) => ehAtivo(j.status)).length;
  useEffect(() => {
    const base = "Batcaverna — catálogo de HQs";
    if (ativosCount === 0) {
      document.title = base;
      return;
    }
    const ativos = trabalhosLista.filter((j) => ehAtivo(j.status));
    const pct = Math.max(0, Math.min(100, ...ativos.map((j) => j.progresso)));
    document.title = ativos[0]?.etapa === "traduzindo" ? `Traduzindo… · Batcaverna` : `Baixando ${pct}% · Batcaverna`;
  }, [trabalhosLista, ativosCount]);
  const assinaturaJobs = trabalhosLista.map((j) => `${j.id}:${j.status}`).join("|");
  useEffect(() => {
    if (!assinaturaJobs) return;
    if (!trabalhosLista.some((j) => !ehAtivo(j.status))) return;
    void carregarEstado();
    if (aba === "biblioteca") void carregarBiblioteca();
  }, [assinaturaJobs]);

  // Série aberta: carrega capítulos e restaura a pilha ou a sugestão da busca.
  useEffect(() => {
    if (!rotaLeitor) {
      setSerie(null);
      setCarregandoSerie(false);
      setErroSerie("");
      return;
    }
    let vivo = true;
    setCarregandoSerie(true);
    setErroSerie("");
    setPrevia(null);
    getJSON<Serie>(`/api/serie?leitor=${encodeURIComponent(rotaLeitor)}`)
      .then((sr) => {
        if (!vivo) return;
        setSerie(sr);
        const grupo = carrinho.find((g) => g.leitor === rotaLeitor);
        if (grupo) {
          setSelecionados(new Set(grupo.capitulos.map((c) => c.id)));
          setPaginas(Object.fromEntries(grupo.capitulos.map((c) => [c.id, c.paginas])));
          setFormato(grupo.formato);
          setQualidade(grupo.qualidade);
          setTraduzirPref(grupo.traduzir);
          setMaisFormatos(!FORMATOS_PRINCIPAIS.includes(grupo.formato));
          if (grupo.provedor) escolherProvedor(grupo.provedor);
        } else {
          const procurado = /#\s*(\d+)/.exec(consultaFeita) ?? /#\s*(\d+)/.exec(cardSerie?.titulo || "");
          const inicialIds = new Set<number>();
          if (sr.capitulos.length === 1) inicialIds.add(sr.capitulos[0].id);
          else if (procurado) {
            const achado = sr.capitulos.find((c, i) => numeroEdicao(c, i) === procurado[1]);
            if (achado) inicialIds.add(achado.id);
          }
          setSelecionados(inicialIds);
          setPaginas({});
          setTraduzirPref(false);
        }
        setRascunho(false);
        setFiltroEdicoes("");
        setFaixasAbertas(false);
        setTotaisPaginas({});
        totaisBuscandoRef.current = new Set();
        ultimoClicadoRef.current = null;
        setAcompanhados((atuais) =>
          atuais.map((a) =>
            a.leitor === rotaLeitor
              ? { ...a, titulo: sr.titulo || a.titulo, capa: sr.poster || a.capa, total: sr.capitulos.length, vistas: sr.capitulos.length }
              : a,
          ),
        );
      })
      .catch((err) => {
        if (vivo) setErroSerie((err as Error).message);
      })
      .finally(() => {
        if (vivo) setCarregandoSerie(false);
      });
    return () => {
      vivo = false;
    };
  }, [rotaLeitor]);

  // Limites de páginas das coletâneas: busca o total só quando o usuário digita uma faixa.
  useEffect(() => {
    if (!rotaLeitor || !serie) return;
    for (const id of selecionados) {
      const expr = (paginas[id] || "").trim();
      if (!expr) continue;
      if (totaisPaginas[id] !== undefined || totaisBuscandoRef.current.has(id)) continue;
      const f = interpretarFaixasUI(expr);
      if (!f.ok) continue;
      totaisBuscandoRef.current.add(id);
      getJSON<{ titulo: string; totalPaginas: number }>(`/api/preview/meta?leitor=${encodeURIComponent(rotaLeitor)}&capitulo=${id}`)
        .then((m) => setTotaisPaginas((t) => ({ ...t, [id]: Number(m.totalPaginas) || 0 })))
        .catch(() => setTotaisPaginas((t) => ({ ...t, [id]: 0 })));
    }
  }, [paginas, selecionados, rotaLeitor, serie, totaisPaginas]);

  // Leitor da biblioteca: metadados e página inicial (progresso salvo ou URL).
  useEffect(() => {
    if (!leitorArquivo) {
      setLeitorMeta(null);
      setLeitorErro("");
      setLeitorCarregando(false);
      return;
    }
    let vivo = true;
    setLeitorMeta(null);
    setLeitorErro("");
    setLeitorCarregando(true);
    setLeitorImgCarregando(true);
    setLeitorImgErro(false);
    getJSON<LeitorMeta>(`/api/biblioteca/meta?arquivo=${encodeURIComponent(leitorArquivo)}`)
      .then((m) => {
        if (!vivo) return;
        setLeitorMeta(m);
        const total = Number(m.paginas) || 0;
        const salva = progresso[leitorArquivo]?.pagina || 1;
        const desejada = paginaUrlRef.current > 1 ? paginaUrlRef.current : salva;
        paginaUrlRef.current = 1;
        const pag = total > 0 ? Math.min(Math.max(1, desejada), total) : Math.max(1, desejada);
        setLeitorPagina(pag);
      })
      .catch((err) => {
        if (!vivo) return;
        setLeitorErro((err as Error).message);
      })
      .finally(() => {
        if (vivo) setLeitorCarregando(false);
      });
    return () => {
      vivo = false;
    };
  }, [leitorArquivo]);

  popRef.current = (u) => {
    setAba(u.aba);
    setQ(u.q);
    if (u.aba === "buscar") {
      setRotaLeitor(u.leitor || null);
      if (u.q && u.q !== consultaFeita) void executarBusca(undefined, u.q, { url: false, forcar: true });
    } else if (u.aba === "biblioteca") {
      if (u.pagina > 1) paginaUrlRef.current = u.pagina;
      setLeitorArquivo(u.arquivo || null);
    }
  };
  useEffect(() => {
    const onPop = () => popRef.current(lerUrl());
    window.addEventListener("popstate", onPop);
    return () => window.removeEventListener("popstate", onPop);
  }, []);
  useEffect(() => {
    if (inicial.aba === "buscar" && inicial.q && !inicial.leitor) void executarBusca(undefined, inicial.q, { url: false });
    else if (inicial.aba === "biblioteca" && inicial.arquivo) {
      if (inicial.pagina > 1) paginaUrlRef.current = inicial.pagina;
      setLeitorArquivo(inicial.arquivo);
    }
  }, []);
  const capsVisiveis = useMemo(() => {
    if (!serie) return [];
    const f = filtroEdicoes.trim();
    if (!f) return serie.capitulos;
    const exato = /^#?(\d+)$/.exec(f);
    if (exato) return serie.capitulos.filter((c, i) => numeroEdicao(c, i) === exato[1]);
    const nf = normalizar(f);
    return serie.capitulos.filter((c) => normalizar(c.titulo || "").includes(nf));
  }, [serie, filtroEdicoes]);
  const capsEscolhidas = useMemo(() => (serie ? serie.capitulos.filter((c) => selecionados.has(c.id)) : []), [serie, selecionados]);
  const errosFaixa = useMemo(() => {
    const e: Record<number, string> = {};
    for (const c of capsEscolhidas) {
      const expr = (paginas[c.id] || "").trim();
      if (!expr) continue;
      const total = (totaisPaginas[c.id] || 0) > 0 ? totaisPaginas[c.id] : undefined;
      const f = interpretarFaixasUI(expr, total);
      if (!f.ok) e[c.id] = f.erro;
    }
    return e;
  }, [capsEscolhidas, paginas, totaisPaginas]);
  const problemaFaixa = Object.keys(errosFaixa).length > 0;
  const temColetanea = capsEscolhidas.some((c) => ehColetanea(c.titulo || ""));
  const totalArquivosSel = contarArquivos(capsEscolhidas.map((c) => ({ paginas: paginas[c.id] || "" })));
  const estimativaSel = totalArquivosSel * GB_QUALIDADE[qualidade];
  const traduzEfetivo = formato === "pdf" && traduzirPref;
  const provedorAtual = ia?.provedores.find((p) => p.id === provedorSel);
  const provedorIndisponivel = !!ia && (!provedorAtual || !provedorAtual.disponivel);
  const traducaoBloqueada = traduzEfetivo && (!provedorAtual || !provedorAtual.disponivel);
  const seguindo = !!rotaLeitor && acompanhados.some((a) => a.leitor === rotaLeitor);
  const badgeAcomp = acompanhados.filter((a) => novasDe(a) > 0).length;
  const serieTitulo = serie?.titulo || cardSerie?.titulo || "HQ";
  const capaSerie = serie?.poster || cardSerie?.capa || "";
  const intervaloEdicoes = useMemo(() => {
    if (!serie || serie.capitulos.length === 0) return "";
    const a = rotuloEdicao(serie.capitulos[0], 0);
    const b = rotuloEdicao(serie.capitulos[serie.capitulos.length - 1], serie.capitulos.length - 1);
    return a === b ? a : `${a} a ${b}`;
  }, [serie]);
  const cardsVisiveis = cards ? cards.slice(0, limite) : [];
  const contagensBiblioteca = useMemo(() => {
    const total = itensBiblioteca.length;
    const ptbr = itensBiblioteca.filter((i) => i.ptbr).length;
    const naoLidas = itensBiblioteca.filter((i) => (progresso[i.arquivo]?.pagina || 0) <= 0).length;
    return { todas: total, ptbr, original: total - ptbr, "nao-lidas": naoLidas };
  }, [itensBiblioteca, progresso]);
  const gruposBiblioteca = useMemo(() => {
    const nf = normalizar(filtroBiblioteca);
    const filtrados = itensBiblioteca.filter((i) => {
      if (categoriaBiblioteca === "ptbr" && !i.ptbr) return false;
      if (categoriaBiblioteca === "original" && i.ptbr) return false;
      if (categoriaBiblioteca === "nao-lidas" && (progresso[i.arquivo]?.pagina || 0) > 0) return false;
      if (nf && !normalizar(`${i.serie} ${i.nome}`).includes(nf)) return false;
      return true;
    });
    const mapa = new Map<string, ItemBiblioteca[]>();
    for (const i of filtrados) {
      const chave = i.serie || "Avulsos";
      const arr = mapa.get(chave);
      if (arr) arr.push(i);
      else mapa.set(chave, [i]);
    }
    return Array.from(mapa.entries())
      .sort((a, b) => a[0].localeCompare(b[0], "pt-BR", { numeric: true, sensitivity: "base" }))
      .map(([nomeSerie, itens]) => ({
        nomeSerie,
        itens: [...itens].sort((a, b) => a.arquivo.localeCompare(b.arquivo, "pt-BR", { numeric: true, sensitivity: "base" })),
      }));
  }, [itensBiblioteca, categoriaBiblioteca, filtroBiblioteca, progresso]);
  const qtdSeriesBiblioteca = useMemo(() => new Set(itensBiblioteca.map((i) => i.serie || "Avulsos")).size, [itensBiblioteca]);
  const totalGBBiblioteca = useMemo(() => itensBiblioteca.reduce((s, i) => s + i.tamanhoMB, 0) / 1024, [itensBiblioteca]);
  const leitorItem = leitorArquivo ? itensBiblioteca.find((i) => i.arquivo === leitorArquivo) || null : null;
  const leitorIrmao = leitorItem ? acharIrmao(leitorItem, itensBiblioteca) : null;
  const leitorFormato = leitorMeta?.formato || rotuloArquivo(leitorArquivo || "");
  const leitorTotal = Number(leitorMeta?.paginas) || 0;
  const leitorPdf = leitorFormato === "PDF";
  const leitorPaginasOk = (leitorFormato === "PASTA" || leitorFormato === "CBZ" || leitorFormato === "CBT") && leitorTotal > 0;
  const leitorTitulo = leitorItem ? `${leitorItem.serie ? leitorItem.serie + " · " : ""}${leitorItem.nome}${leitorItem.ptbr ? " · [PT-BR]" : ""}` : nomeDoArquivo(leitorArquivo || "");

  function empurrarUrl(e: { aba: Aba; q?: string; leitor?: string | null; arquivo?: string | null; pagina?: number }) {
    const url = montarUrl(e);
    const atual = window.location.pathname + window.location.search;
    if (url !== atual) window.history.pushState(null, "", url);
  }
  function substituirUrl(e: { aba: Aba; q?: string; leitor?: string | null; arquivo?: string | null; pagina?: number }) {
    window.history.replaceState(null, "", montarUrl(e));
  }
  function irParaAba(destino: Aba) {
    if (destino === aba) return;
    if (aba === "ia" && iaSujo) {
      if (!window.confirm("Há alterações não salvas na configuração de IA. Sair mesmo assim?")) return;
      setIaSujo(false);
      void recarregarIA();
    }
    setAba(destino);
    if (destino === "biblioteca") {
      setPilhaAberta(false);
      void carregarBiblioteca();
    }
    empurrarUrl({
      aba: destino,
      q: consultaFeita || undefined,
      leitor: destino === "buscar" ? rotaLeitor : null,
      arquivo: destino === "biblioteca" ? leitorArquivo : null,
      pagina: destino === "biblioteca" ? leitorPagina : undefined,
    });
    window.scrollTo({ top: 0 });
  }
  async function executarBusca(e?: FormEvent, termoForcado?: string, opts?: { url?: boolean; forcar?: boolean }) {
    e?.preventDefault();
    const termo = (termoForcado ?? q).trim();
    if (!termo || (buscando && !opts?.forcar)) return;
    if (!opts?.forcar && rotaLeitor && rascunho) {
      const n = selecionados.size;
      if (!window.confirm(`Você marcou ${n} ${n === 1 ? "edição" : "edições"} que não foram para a pilha. Sair da série e buscar de novo?`)) return;
    }
    setQ(termo);
    setConsultaFeita(termo);
    setBuscando(true);
    setErroBusca("");
    setAvisoBusca("");
    setCards(null);
    setRotaLeitor(null);
    setSerie(null);
    setCardSerie(null);
    setSelecionados(new Set());
    setPaginas({});
    setRascunho(false);
    setLimite(10);
    setErroPilha("");
    setPilhaAberta(false);
    setRecentes((atuais) => [termo, ...atuais.filter((x) => normalizar(x) !== normalizar(termo))].slice(0, 6));
    if (opts?.url !== false) empurrarUrl({ aba: "buscar", q: termo });
    try {
      const resp = await getJSON<BuscaResp>(`/api/search?q=${encodeURIComponent(termo)}`);
      setCards(resp.cards || []);
      setAvisoBusca(resp.aviso || "");
    } catch (err) {
      setErroBusca((err as Error).message);
    } finally {
      setBuscando(false);
    }
  }
  function usarExemplo(termo: string) {
    setQ(termo);
    void executarBusca(undefined, termo);
  }
  function abrirSerie(card: Card) {
    if (rotaLeitor === card.leitor) {
      window.scrollTo({ top: 0 });
      return;
    }
    if (rotaLeitor && rascunho) {
      const n = selecionados.size;
      if (!window.confirm(`Você marcou ${n} ${n === 1 ? "edição" : "edições"} que não foram para a pilha. Abrir outra série?`)) return;
    }
    setCardSerie(card);
    setRotaLeitor(card.leitor);
    setPrevia(null);
    setErroSerie("");
    empurrarUrl({ aba: "buscar", q: consultaFeita || undefined, leitor: card.leitor });
    window.scrollTo({ top: 0 });
  }
  function voltarBuscar() {
    if (rotaLeitor && rascunho) {
      const n = selecionados.size;
      if (!window.confirm(`Você marcou ${n} ${n === 1 ? "edição" : "edições"} que não foram para a pilha. Voltar para a busca?`)) return;
    }
    setRotaLeitor(null);
    setPrevia(null);
    setSerie(null);
    setCardSerie(null);
    setRascunho(false);
    empurrarUrl({ aba: "buscar", q: consultaFeita || undefined });
    window.scrollTo({ top: 0 });
  }
  function aplicarGrupo(g: GrupoCarrinho) {
    setSelecionados(new Set(g.capitulos.map((c) => c.id)));
    setPaginas(Object.fromEntries(g.capitulos.map((c) => [c.id, c.paginas])));
    setFormato(g.formato);
    setQualidade(g.qualidade);
    setTraduzirPref(g.traduzir);
    setMaisFormatos(!FORMATOS_PRINCIPAIS.includes(g.formato));
    if (g.provedor) escolherProvedor(g.provedor);
    setRascunho(false);
    ultimoClicadoRef.current = null;
  }
  function abrirGrupo(leitor: string) {
    const g = carrinho.find((x) => x.leitor === leitor);
    if (!g) return;
    setPilhaAberta(false);
    if (rotaLeitor === leitor) {
      setAba("buscar");
      aplicarGrupo(g);
      empurrarUrl({ aba: "buscar", q: consultaFeita || undefined, leitor });
      window.scrollTo({ top: 0 });
      return;
    }
    if (aba === "ia" && iaSujo) {
      if (!window.confirm("Há alterações não salvas na configuração de IA. Sair mesmo assim?")) return;
      setIaSujo(false);
      void recarregarIA();
    }
    if (aba === "buscar" && rotaLeitor && rascunho) {
      const n = selecionados.size;
      if (!window.confirm(`Você marcou ${n} ${n === 1 ? "edição" : "edições"} que não foram para a pilha. Abrir outra série?`)) return;
    }
    setAba("buscar");
    setCardSerie({ titulo: g.serieTitulo, link: "", leitor: g.leitor, capa: "", descricao: "", meta: "" });
    setRotaLeitor(leitor);
    empurrarUrl({ aba: "buscar", q: consultaFeita || undefined, leitor });
    window.scrollTo({ top: 0 });
  }
  function alternarEdicao(id: number, shift: boolean) {
    if (!serie) return;
    const lista = capsVisiveis;
    setSelecionados((atuais) => {
      const novo = new Set(atuais);
      const marcar = !atuais.has(id);
      const ultimo = ultimoClicadoRef.current;
      if (shift && ultimo !== null) {
        const i1 = lista.findIndex((c) => c.id === ultimo);
        const i2 = lista.findIndex((c) => c.id === id);
        if (i1 >= 0 && i2 >= 0) {
          const ini = Math.min(i1, i2);
          const fim = Math.max(i1, i2);
          for (let k = ini; k <= fim; k++) {
            if (marcar) novo.add(lista[k].id);
            else novo.delete(lista[k].id);
          }
        } else if (marcar) novo.add(id);
        else novo.delete(id);
      } else if (marcar) novo.add(id);
      else novo.delete(id);
      return novo;
    });
    ultimoClicadoRef.current = id;
    setRascunho(true);
    setErroPilha("");
  }
  function selecionarTodasVisiveis() {
    setSelecionados((atuais) => {
      const novo = new Set(atuais);
      capsVisiveis.forEach((c) => novo.add(c.id));
      return novo;
    });
    setRascunho(true);
  }
  function limparSelecao() {
    const antes = new Set(selecionados);
    if (antes.size === 0) return;
    setSelecionados(new Set());
    setRascunho(true);
    mostrarAviso(`${antes.size} ${antes.size === 1 ? "edição desmarcada" : "edições desmarcadas"}.`, { rotulo: "Desfazer", fn: () => setSelecionados(antes) });
  }
  function mudarPaginas(id: number, valor: string) {
    setPaginas((p) => ({ ...p, [id]: valor }));
    setRascunho(true);
    setErroPilha("");
  }
  function abrirPrevia(edicao?: Capitulo) {
    if (!serie || !rotaLeitor || serie.capitulos.length === 0) return;
    const alvo = edicao ?? capsEscolhidas[0] ?? serie.capitulos[0];
    setPrevia({ leitor: rotaLeitor, edicao: alvo, tituloSerie: serie.titulo || cardSerie?.titulo || "HQ" });
  }
  function alternarSeguir() {
    if (!rotaLeitor || !serie) return;
    if (seguindo) {
      setAcompanhados((a) => a.filter((x) => x.leitor !== rotaLeitor));
      mostrarAviso("Série removida de Acompanhando.");
    } else {
      setAcompanhados((a) => [
        ...a.filter((x) => x.leitor !== rotaLeitor),
        { leitor: rotaLeitor, titulo: serie.titulo || cardSerie?.titulo || "HQ", capa: serie.poster || cardSerie?.capa || "", total: serie.capitulos.length, vistas: serie.capitulos.length },
      ]);
      mostrarAviso("Série adicionada a Acompanhando.");
    }
  }
  function adicionarPilha() {
    if (!rotaLeitor || !serie || capsEscolhidas.length === 0 || problemaFaixa) return;
    const itensNovos: ItemCarrinho[] = capsEscolhidas.map((c) => ({
      id: c.id,
      titulo: c.titulo || `Edição #${c.id}`,
      paginas: (paginas[c.id] || "").trim(),
    }));
    const grupo: GrupoCarrinho = {
      leitor: rotaLeitor,
      serieTitulo: serie.titulo || cardSerie?.titulo || "HQ",
      capitulos: itensNovos,
      formato,
      qualidade,
      traduzir: traduzirPref,
      provedor: provedorSel,
    };
    setCarrinho((atual) => {
      if (!atual.some((g) => g.leitor === rotaLeitor)) return [...atual, grupo];
      return atual.map((g) => (g.leitor === rotaLeitor ? grupo : g));
    });
    setRascunho(false);
    setErroPilha("");
    const n = itensNovos.length;
    mostrarAviso(`${n} ${n === 1 ? "edição posta" : "edições postas"} na pilha.`, { rotulo: "Abrir pilha", fn: () => setPilhaAberta(true) });
  }
  function removerGrupo(leitor: string) {
    const idx = carrinho.findIndex((g) => g.leitor === leitor);
    if (idx < 0) return;
    const removido = carrinho[idx];
    setCarrinho((atual) => atual.filter((g) => g.leitor !== leitor));
    setErroPilha("");
    mostrarAviso(`${removido.serieTitulo || "Série"} removida da pilha.`, {
      rotulo: "Desfazer",
      fn: () =>
        setCarrinho((atual) => (atual.some((g) => g.leitor === removido.leitor) ? atual : [...atual.slice(0, idx), removido, ...atual.slice(idx)])),
    });
  }
  function removerTrabalho(id: string) {
    setIdsTrabalhos((ids) => ids.filter((x) => x !== id));
    setTrabalhos((t) => {
      const novo = { ...t };
      delete novo[id];
      return novo;
    });
  }
  async function baixarCarrinho() {
    if (carrinho.length === 0 || iniciando) return;
    setErroPilha("");
    for (const g of carrinho) {
      for (const c of g.capitulos) {
        const expr = (c.paginas || "").trim();
        const f = expr ? interpretarFaixasUI(expr) : null;
        if (f && !f.ok) {
          setErroPilha(`Faixa inválida em "${c.titulo || "edição #" + c.id}" (${g.serieTitulo}): ${f.erro} Abra a série pela pilha para corrigir.`);
          return;
        }
      }
      if (g.formato === "pdf" && g.traduzir) {
        const p = ia?.provedores.find((x) => x.id === (g.provedor || provedorSel));
        if (!p || !p.disponivel) {
          setErroPilha(`Provedor de IA indisponível para "${g.serieTitulo}". Escolha outro em IA ou abra a série e desmarque a tradução.`);
          return;
        }
      }
    }
    setIniciando(true);
    const enviados: string[] = [];
    try {
      for (const g of carrinho) {
        const traduz = g.formato === "pdf" && g.traduzir;
        const provedor = g.provedor || provedorSel;
        const capitulos: CapituloPedido[] = g.capitulos.map((c) => {
          const pg = (c.paginas || "").trim();
          return { id: c.id, titulo: c.titulo || `Edição #${c.id}`, leitor: g.leitor, serie: g.serieTitulo, ...(pg ? { paginas: pg } : {}) };
        });
        const pedido: PedidoJob = {
          leitor: g.leitor,
          titulo: g.serieTitulo || "HQ",
          capitulos,
          traduzir: traduz,
          formato: g.formato,
          qualidade: g.qualidade,
          ...(traduz ? { provedor } : {}),
        };
        const j = await getJSON<JobView>("/api/jobs", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(pedido) });
        enviados.push(g.leitor);
        setTrabalhos((t) => ({ ...t, [j.id]: j }));
        setIdsTrabalhos((ids) => [j.id, ...ids.filter((x) => x !== j.id)].slice(0, 15));
      }
      setCarrinho((atual) => atual.filter((g) => !enviados.includes(g.leitor)));
      const n = enviados.length;
      mostrarAviso(`${n} ${n === 1 ? "download iniciado" : "downloads iniciados"}.`, { rotulo: "Ver fila", fn: () => setPilhaAberta(true) });
    } catch (err) {
      setErroPilha((err as Error).message);
      if (enviados.length > 0) setCarrinho((atual) => atual.filter((g) => !enviados.includes(g.leitor)));
    } finally {
      setIniciando(false);
    }
  }
  async function baixarAgora() {
    if (!rotaLeitor || !serie || capsEscolhidas.length === 0 || problemaFaixa || iniciando) return;
    if (traduzEfetivo && (!provedorAtual || !provedorAtual.disponivel)) {
      mostrarAviso("O provedor de IA escolhido não está instalado. Escolha outro em IA ou desmarque a tradução.");
      return;
    }
    setIniciando(true);
    setErroPilha("");
    try {
      const capitulos: CapituloPedido[] = capsEscolhidas.map((c) => {
        const pg = (paginas[c.id] || "").trim();
        return { id: c.id, titulo: c.titulo || `Edição #${c.id}`, leitor: rotaLeitor, serie: serieTitulo, ...(pg ? { paginas: pg } : {}) };
      });
      const pedido: PedidoJob = {
        leitor: rotaLeitor,
        titulo: serie.titulo || cardSerie?.titulo || "HQ",
        capitulos,
        traduzir: traduzEfetivo,
        formato,
        qualidade,
        ...(traduzEfetivo ? { provedor: provedorSel } : {}),
      };
      const j = await getJSON<JobView>("/api/jobs", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(pedido) });
      setTrabalhos((t) => ({ ...t, [j.id]: j }));
      setIdsTrabalhos((ids) => [j.id, ...ids.filter((x) => x !== j.id)].slice(0, 15));
      setRascunho(false);
      mostrarAviso("Download iniciado.", { rotulo: "Ver fila", fn: () => setPilhaAberta(true) });
    } catch (err) {
      mostrarAviso((err as Error).message);
    } finally {
      setIniciando(false);
    }
  }
  function abrirLeitor(item: ItemBiblioteca) {
    const pag = progresso[item.arquivo]?.pagina || 1;
    setLeitorArquivo(item.arquivo);
    setLeitorPagina(pag);
    setLeitorImgCarregando(true);
    setLeitorImgErro(false);
    empurrarUrl({ aba: "biblioteca", arquivo: item.arquivo, pagina: pag });
    window.scrollTo({ top: 0, behavior: "smooth" });
  }
  function mudarPaginaLeitor(n: number) {
    if (!leitorArquivo || leitorTotal <= 0) return;
    const alvo = Math.min(Math.max(1, n), leitorTotal);
    if (alvo === leitorPagina) return;
    setLeitorPagina(alvo);
    setLeitorImgCarregando(true);
    setLeitorImgErro(false);
    setProgresso((p) => ({ ...p, [leitorArquivo]: { pagina: alvo, total: leitorTotal } }));
    substituirUrl({ aba: "biblioteca", arquivo: leitorArquivo, pagina: alvo });
  }
  // Atalhos do leitor (setas) e efeitos derivados da tela.
  useEffect(() => {
    if (aba !== "biblioteca" || !leitorArquivo || !leitorPaginasOk) return;
    const aoTeclar = (e: KeyboardEvent) => {
      if (e.target instanceof HTMLElement && /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName)) return;
      if (e.key === "ArrowLeft") mudarPaginaLeitor(leitorPagina - 1);
      if (e.key === "ArrowRight") mudarPaginaLeitor(leitorPagina + 1);
    };
    window.addEventListener("keydown", aoTeclar);
    return () => window.removeEventListener("keydown", aoTeclar);
  }, [aba, leitorArquivo, leitorPaginasOk, leitorPagina, leitorTotal]);

  // Carrega a biblioteca ao abrir uma série para marcar as edições já salvas.
  useEffect(() => {
    if (rotaLeitor) void carregarBiblioteca();
  }, [rotaLeitor]);

  const totalEdicoesPilha = carrinho.reduce((n, g) => n + g.capitulos.length, 0);
  const pctAtivos = ativosCount > 0 ? Math.max(0, Math.min(100, ...trabalhosLista.filter((j) => ehAtivo(j.status)).map((j) => j.progresso))) : 0;
  const edicoesNaBiblioteca = useMemo(() => {
    const alvo = normalizar(serieTitulo);
    const nums = new Set<number>();
    for (const i of itensBiblioteca) {
      if (normalizar(i.serie) !== alvo) continue;
      const m = /#\s*(\d+)/.exec(i.nome || "") || /#\s*(\d+)/.exec(i.arquivo || "");
      if (m) nums.add(Number(m[1]));
    }
    return nums;
  }, [itensBiblioteca, serieTitulo]);
  const marcarThumbFalha = (arquivo: string) =>
    setThumbsFalhas((atual) => {
      if (atual.has(arquivo)) return atual;
      const novo = new Set(atual);
      novo.add(arquivo);
      return novo;
    });
  function abrirAcompanhada(a: Acompanhada) {
    if (aba === "ia" && iaSujo && !window.confirm("Há alterações não salvas na configuração de IA. Sair mesmo assim?")) return;
    setIaSujo(false);
    setAba("buscar");
    setCardSerie({ titulo: a.titulo, link: "", leitor: a.leitor, capa: a.capa, descricao: "", meta: "" });
    setRotaLeitor(a.leitor);
    setPilhaAberta(false);
    empurrarUrl({ aba: "buscar", q: consultaFeita || undefined, leitor: a.leitor });
    window.scrollTo({ top: 0 });
  }
  function deixarDeAcompanhar(leitor: string) {
    const alvo = acompanhados.find((a) => a.leitor === leitor);
    setAcompanhados((atuais) => atuais.filter((a) => a.leitor !== leitor));
    if (alvo) mostrarAviso(`${alvo.titulo || "Série"} saiu de Acompanhando.`);
  }
  function clicarAba(destino: Aba) {
    if (aba === "buscar" && destino === "buscar" && rotaLeitor) {
      voltarBuscar();
      return;
    }
    irParaAba(destino);
  }
  const pilhaProps = {
    carrinho,
    trabalhos: trabalhosLista,
    estado,
    iniciando,
    erro: erroPilha,
    aoBaixar: () => void baixarCarrinho(),
    aoRemoverGrupo: removerGrupo,
    aoAbrirGrupo: abrirGrupo,
    aoRemoverTrabalho: removerTrabalho,
  };
  const abas: { id: Aba; rotulo: string; badge?: number }[] = [
    { id: "buscar", rotulo: "Buscar" },
    { id: "biblioteca", rotulo: "Biblioteca" },
    { id: "acompanhando", rotulo: "Acompanhando", badge: badgeAcomp },
    { id: "ia", rotulo: "IA" },
  ];

  const telaBusca = (
    <div className="inicio-grade">
      <div className="inicio-principal">
        <section className="painel-busca" aria-labelledby="titulo-busca">
          <p className="kicker">CATÁLOGO DE SÉRIES</p>
          <h1 id="titulo-busca" className="titulo-tela">
            Que HQ vai ler hoje?
          </h1>
          <p className="painel-busca__nota">Os títulos estão em inglês — Homem-Aranha é Spider-Man.</p>
          <form className="busca-form" onSubmit={(e) => void executarBusca(e)} role="search">
            <input
              id="campo-busca"
              className="busca-input"
              aria-label="Buscar série ou edição"
              type="search"
              value={q}
              onChange={(e) => setQ(e.target.value)}
              placeholder="Ex.: Iron Man #21 (2007)"
              autoComplete="off"
              maxLength={200}
              aria-describedby="busca-dica"
            />
            <button type="submit" className="btn btn--acao" disabled={buscando || !q.trim()}>
              {buscando ? "Buscando..." : "Buscar"}
            </button>
          </form>
          <p id="busca-dica" className="painel-busca__dica">
            {avisoBusca || "Aceita séries, edições avulsas e coletâneas. Ex.: Iron Man #21 (2007)."}
          </p>
          <div className="recentes">
            <span className="recentes__rotulo">{recentes.length > 0 ? "BUSCAS RECENTES:" : "EXPERIMENTE:"}</span>
            <ul className="chips">
              {(recentes.length > 0 ? recentes : EXEMPLOS).map((r) => (
                <li key={r}>
                  <button type="button" className="chip" onClick={() => usarExemplo(r)}>
                    {r}
                  </button>
                </li>
              ))}
            </ul>
          </div>
        </section>

        <section className="destaques" aria-labelledby="titulo-destaques" aria-busy={buscando}>
          <div className="secao-topo">
            <h2 id="titulo-destaques" className="secao-titulo">
              {cards ? "SÉRIES ENCONTRADAS" : "SÉRIES EM DESTAQUE"}
            </h2>
            {cards && (
              <span className="secao-nota">
                {cards.length} {cards.length === 1 ? "série exibida" : "séries exibidas"}
              </span>
            )}
          </div>
          {buscando && (
            <p className="estado-linha" role="status">
              <span className="spinner" aria-hidden="true" /> Buscando no catálogo...
            </p>
          )}
          {erroBusca && !buscando && (
            <p className="aviso aviso--erro" role="alert">
              Não foi possível buscar: {erroBusca}
            </p>
          )}
          {!buscando && !erroBusca && cards && cards.length === 0 && (
            <div className="vazia">
              <p>Nenhuma série encontrada para “{consultaFeita}”.</p>
              <p>
                Tente o nome em inglês, sem o número da edição — por exemplo <em>Iron Man</em> em vez de “Homem de Ferro”.
              </p>
            </div>
          )}
          {!buscando && !erroBusca && !cards && (
            <div className="boas-vindas">
              <IlustracaoCaverna />
              <p>
                Digite o nome de uma série ou de uma edição em inglês. Os resultados mostram capa, ano e quantidade de edições — clique em uma
                série para escolher as edições e pôr na pilha.
              </p>
            </div>
          )}
          {cards && cards.length > 0 && (
            <>
              <ul className="grade-cards">
                {cardsVisiveis.map((c) => {
                  const ac = acompanhados.find((a) => a.leitor === c.leitor);
                  const novas = ac ? novasDe(ac) : 0;
                  return (
                    <li key={c.link || c.leitor}>
                      <button type="button" className="card" onClick={() => abrirSerie(c)}>
                        <span className="card__capa">
                          <span className="capa-vazia" aria-hidden="true">
                            {(c.titulo || "?").replace(/^[^A-Za-z0-9]+/, "").slice(0, 1) || "?"}
                          </span>
                          {c.capa && <img src={capaSrc(c.capa)} alt="" width={300} height={450} loading="lazy" onError={(e) => e.currentTarget.classList.add("falhou")} />}
                          {novas > 0 && (
                            <span className="card__novas">
                              {novas} {novas === 1 ? "NOVA" : "NOVAS"}
                            </span>
                          )}
                        </span>
                        <span className="card__titulo">{c.titulo}</span>
                        {c.meta && <span className="card__meta">{c.meta}</span>}
                      </button>
                    </li>
                  );
                })}
              </ul>
              {cards.length > limite && (
                <button type="button" className="btn btn--sec btn--vermais" onClick={() => setLimite((n) => Math.min(cards.length, n + 10))}>
                  Ver mais séries ({cards.length - limite} restantes)
                </button>
              )}
            </>
          )}
        </section>
      </div>
      <aside className="inicio-lateral">
        <PainelPilha id="titulo-pilha-inicio" {...pilhaProps} />
      </aside>
    </div>
  );

  const telaSerie = (
    <div className="tela--serie">
      <button type="button" className="voltar" onClick={voltarBuscar}>
        <Icone nome="voltar" tam={16} /> Voltar para Buscar
      </button>
      {carregandoSerie && (
        <p className="estado-linha" role="status">
          <span className="spinner" aria-hidden="true" /> Carregando edições...
        </p>
      )}
      {!carregandoSerie && erroSerie && (
        <p className="aviso aviso--erro" role="alert">
          Não foi possível abrir a série: {erroSerie}
        </p>
      )}
      {!carregandoSerie && !erroSerie && serie && (
        <>
          <header className="serie-cabeca">
            <div className="serie-capa">
              <span className="capa-vazia" aria-hidden="true">
                SEM CAPA
              </span>
              {capaSerie && <img src={capaSrc(capaSerie)} alt={`Capa de ${serieTitulo}`} width={400} height={600} onError={(e) => e.currentTarget.classList.add("falhou")} />}
            </div>
            <div className="serie-info">
              <p className="kicker">{[cardSerie?.meta, intervaloEdicoes].filter(Boolean).join(" · ") || "SÉRIE"}</p>
              <h1 className="titulo-tela">{serieTitulo}</h1>
              <p className="serie-info__sub">
                {serie.capitulos.length} {serie.capitulos.length === 1 ? "edição" : "edições"} · {selecionados.size}{" "}
                {selecionados.size === 1 ? "marcada" : "marcadas"} · {edicoesNaBiblioteca.size} já na biblioteca
              </p>
              {cardSerie?.descricao && <p className="serie-info__sinopse">{cardSerie.descricao}</p>}
              <div className="serie-acoes">
                <button type="button" className="btn btn--sec" onClick={() => abrirPrevia()} disabled={serie.capitulos.length === 0}>
                  <Icone nome="livro" tam={16} /> Folhear a {rotuloEdicao(serie.capitulos[0], 0)}
                </button>
                <button type="button" className={`btn btn--sec ${seguindo ? "btn--seguindo" : ""}`} onClick={alternarSeguir} aria-pressed={seguindo}>
                  {seguindo ? "Acompanhando — deixar de seguir" : "Acompanhar série"}
                </button>
              </div>
            </div>
          </header>

          <section className="opcoes" aria-label="Opções do download">
            <fieldset className="opcao-grupo">
              <legend className="kicker">FORMATO</legend>
              <div className="formato-grade">
                {FORMATOS.filter((f) => FORMATOS_PRINCIPAIS.includes(f.valor) || maisFormatos || f.valor === formato).map((f) => (
                  <label key={f.valor} className={`radio-bloco ${formato === f.valor ? "radio-bloco--on" : ""}`} title={f.dica}>
                    <input type="radio" name="formato" value={f.valor} checked={formato === f.valor} onChange={() => setFormato(f.valor)} />
                    <span className="radio-bloco__nome">{f.curto}</span>
                    <span className="radio-bloco__dica">{f.dica}</span>
                  </label>
                ))}
              </div>
              <button type="button" className="btn-link" onClick={() => setMaisFormatos((v) => !v)} aria-expanded={maisFormatos}>
                {maisFormatos ? "Menos formatos" : "Mais formatos"}
              </button>
            </fieldset>
            <fieldset className="opcao-grupo">
              <legend className="kicker">QUALIDADE</legend>
              <div className="qualidade-lista">
                {QUALIDADES.map((q) => (
                  <label key={q.valor} className={`radio-bloco ${qualidade === q.valor ? "radio-bloco--on" : ""}`} title={q.dica}>
                    <input type="radio" name="qualidade" value={q.valor} checked={qualidade === q.valor} onChange={() => setQualidade(q.valor)} />
                    <span className="radio-bloco__nome">{q.nome}</span>
                  </label>
                ))}
              </div>
            </fieldset>
            <fieldset className="opcao-grupo">
              <legend className="kicker">IDIOMA</legend>
              <label className="check-bloco">
                <input type="checkbox" checked={traduzirPref} onChange={(e) => setTraduzirPref(e.target.checked)} aria-describedby="dica-traducao" />
                <span>Traduzir para português</span>
                {traduzirPref && <span className="tag tag--marca">PT-BR</span>}
              </label>
              <p id="dica-traducao" className="opcao-dica">
                {formato !== "pdf"
                  ? "A tradução vale só para PDF. Sua escolha fica guardada para quando voltar ao PDF."
                  : traducaoBloqueada
                    ? "O provedor de IA escolhido não está instalado. Troque em IA ou desmarque a tradução."
                    : "Gera uma cópia [PT-BR] ao lado do PDF original."}
              </p>
              {traduzEfetivo && (
                <div className="opcao-provedor">
                  <label className="campo">
                    <span>Provedor de IA</span>
                    <select
                      value={provedorSel}
                      onChange={(e) => escolherProvedor(e.target.value)}
                      aria-invalid={provedorIndisponivel}
                    >
                      {(ia?.provedores ?? []).map((p) => (
                        <option key={p.id} value={p.id}>
                          {p.nome}
                          {p.disponivel ? "" : " (não encontrado)"}
                        </option>
                      ))}
                    </select>
                  </label>
                  <button type="button" className="btn-link" onClick={() => clicarAba("ia")}>
                    Configurar IA
                  </button>
                </div>
              )}
            </fieldset>
          </section>

          <section className="edicoes" aria-labelledby="titulo-edicoes">
            <div className="secao-topo">
              <h2 id="titulo-edicoes" className="secao-titulo">
                EDIÇÕES ({intervaloEdicoes.toUpperCase()})
              </h2>
              <div className="edicoes-acoes">
                <label className="edicoes-filtro">
                  <span className="sr-only">Filtrar edições</span>
                  <input
                    type="search"
                    value={filtroEdicoes}
                    onChange={(e) => setFiltroEdicoes(e.target.value)}
                    placeholder="Filtrar: 3, 12 ou Extremis"
                    maxLength={80}
                  />
                </label>
                <button type="button" className="btn-link" onClick={selecionarTodasVisiveis} disabled={capsVisiveis.length === 0}>
                  Marcar todas
                </button>
                <button type="button" className="btn-link" onClick={limparSelecao} disabled={selecionados.size === 0}>
                  Limpar seleção
                </button>
              </div>
            </div>
            {capsVisiveis.length === 0 ? (
              <p className="vazia">Nenhuma edição corresponde a “{filtroEdicoes}”.</p>
            ) : (
              <ul className="grade-edicoes" role="group" aria-label="Edições da série">
                {capsVisiveis.map((c, i) => {
                  const idx = serie.capitulos.indexOf(c);
                  const num = numeroEdicao(c, idx >= 0 ? idx : i);
                  const marcada = selecionados.has(c.id);
                  const salva = edicoesNaBiblioteca.has(Number(num));
                  return (
                    <li key={c.id}>
                      <button
                        type="button"
                        className={`edicao ${marcada ? "edicao--marcada" : ""} ${salva ? "edicao--salva" : ""}`}
                        aria-pressed={marcada}
                        aria-label={`Edição #${num}${salva ? ", já na biblioteca" : ""}${marcada ? ", marcada para baixar" : ""}${c.titulo ? " — " + c.titulo : ""}`}
                        title={c.titulo || `Edição #${num}`}
                        onClick={(e) => alternarEdicao(c.id, e.shiftKey)}
                      >
                        <span className="edicao__num">#{num}</span>
                        {salva && <span className="edicao__sub">SALVA</span>}
                      </button>
                    </li>
                  );
                })}
              </ul>
            )}
            <ul className="legenda" aria-label="Legenda das edições">
              <li>
                <span className="legenda__marca legenda__marca--vermelha" aria-hidden="true" /> Marcada para baixar
              </li>
              <li>
                <span className="legenda__marca legenda__marca--cinza" aria-hidden="true" /> Já na biblioteca
              </li>
              <li>
                <span className="legenda__marca legenda__marca--clara" aria-hidden="true" /> Disponível
              </li>
              <li className="legenda__dica">Shift + clique marca um intervalo.</li>
            </ul>

            {(capsEscolhidas.length > 0 || temColetanea) && (
              <details
                className="faixas"
                open={faixasAbertas}
                onToggle={(e) => setFaixasAbertas(e.currentTarget.open)}
              >
                <summary>
                  Páginas por edição (opcional){temColetanea ? " — coletânea detectada" : ""}
                </summary>
                {capsEscolhidas.length === 0 ? (
                  <p className="opcao-dica">Marque ao menos uma edição para escolher páginas.</p>
                ) : (
                  <div className="faixas-lista">
                    {capsEscolhidas.map((c, i) => {
                      const num = numeroEdicao(c, Math.max(0, serie.capitulos.indexOf(c)));
                      const erro = errosFaixa[c.id];
                      const idCampo = `faixa-${c.id}`;
                      const total = totaisPaginas[c.id];
                      return (
                        <div key={c.id} className="faixa-linha">
                          <label htmlFor={idCampo} className="faixa-linha__rotulo">
                            #{num}
                          </label>
                          <input
                            id={idCampo}
                            type="text"
                            inputMode="numeric"
                            value={paginas[c.id] || ""}
                            onChange={(e) => mudarPaginas(c.id, e.target.value)}
                            placeholder={i === 0 ? "ex.: 3-24, 25-47 (vazio = todas)" : "vazio = todas"}
                            aria-invalid={!!erro}
                            aria-describedby={erro ? `${idCampo}-erro` : total ? `${idCampo}-total` : undefined}
                          />
                          {total !== undefined && total > 0 && (
                            <span id={`${idCampo}-total`} className="faixa-linha__total">
                              {total} páginas
                            </span>
                          )}
                          {erro && (
                            <span id={`${idCampo}-erro`} className="faixa-linha__erro" role="alert">
                              {erro}
                            </span>
                          )}
                        </div>
                      );
                    })}
                  </div>
                )}
              </details>
            )}
          </section>

          <div className={`barra-fixa ${capsEscolhidas.length === 0 ? "barra-fixa--vazia" : ""}`} role="region" aria-label="Resumo e ações da seleção">
            <p className="barra-fixa__resumo" aria-live="polite">
              {capsEscolhidas.length === 0 ? (
                "Marque ao menos uma edição acima"
              ) : problemaFaixa ? (
                <span className="barra-fixa__alerta">Corrija as faixas de páginas para continuar</span>
              ) : (
                <>
                  {capsEscolhidas.length} {capsEscolhidas.length === 1 ? "edição" : "edições"} · {formato.toUpperCase()} ·{" "}
                  {QUALIDADES.find((q) => q.valor === qualidade)?.curto} · {traduzEfetivo ? "com tradução" : "sem tradução"} · ~
                  {formatarGB(estimativaSel)}
                </>
              )}
            </p>
            <div className="barra-fixa__acoes">
              <button
                type="button"
                className="btn btn--sec"
                onClick={adicionarPilha}
                disabled={capsEscolhidas.length === 0 || problemaFaixa || iniciando}
              >
                Pôr na pilha
              </button>
              <button
                type="button"
                className="btn btn--acao"
                onClick={() => void baixarAgora()}
                disabled={capsEscolhidas.length === 0 || problemaFaixa || iniciando || (traduzEfetivo && provedorIndisponivel)}
              >
                {iniciando ? "Começando..." : "Baixar agora"}
              </button>
            </div>
          </div>
        </>
      )}
    </div>
  );
  function alternarGrupo(nomeSerie: string) {
    setGruposExpandidos((atual) => {
      const novo = new Set(atual);
      if (novo.has(nomeSerie)) novo.delete(nomeSerie);
      else novo.add(nomeSerie);
      return novo;
    });
  }
  const rotuloCategoria: { id: CategoriaBiblioteca; rotulo: string }[] = [
    { id: "todas", rotulo: "Todas" },
    { id: "ptbr", rotulo: "Com [PT-BR]" },
    { id: "original", rotulo: "Somente original" },
    { id: "nao-lidas", rotulo: "Não lidas" },
  ];
  const telaBiblioteca = (
    <div className="tela--biblioteca">
      <div className="bib-grade">
        <section className="bib-lista" aria-labelledby="titulo-bib">
          <div className="bib-topo">
            <div>
              <p className="kicker">SUA BIBLIOTECA</p>
              <h1 id="titulo-bib" className="secao-titulo">
                Biblioteca
              </h1>
              <p className="bib-sub">
                {estado?.pastaExibicao || "~/Quadrinhos"} · {itensBiblioteca.length} {itensBiblioteca.length === 1 ? "edição salva" : "edições salvas"} ·{" "}
                {qtdSeriesBiblioteca} {qtdSeriesBiblioteca === 1 ? "série" : "séries"} · {formatarGB(totalGBBiblioteca)} no disco
              </p>
            </div>
            <label className="bib-filtro">
              <span className="sr-only">Filtrar por série ou edição</span>
              <input
                type="search"
                value={filtroBiblioteca}
                onChange={(e) => setFiltroBiblioteca(e.target.value)}
                placeholder="Filtrar por série ou edição"
                maxLength={120}
              />
            </label>
          </div>
          <div className="chips chips--filtro" role="group" aria-label="Filtrar biblioteca">
            {rotuloCategoria.map((c) => (
              <button
                key={c.id}
                type="button"
                className={`chip ${categoriaBiblioteca === c.id ? "chip--ativa" : ""}`}
                aria-pressed={categoriaBiblioteca === c.id}
                onClick={() => setCategoriaBiblioteca(c.id)}
              >
                {c.rotulo} ({contagensBiblioteca[c.id]})
              </button>
            ))}
          </div>
          <div className="bib-rolagem">
            {bibliotecaCarregando && itensBiblioteca.length === 0 && (
              <p className="estado-linha" role="status">
                <span className="spinner" aria-hidden="true" /> Lendo a pasta de HQs...
              </p>
            )}
            {bibliotecaErro && (
              <p className="aviso aviso--erro" role="alert">
                Não foi possível ler a biblioteca: {bibliotecaErro}{" "}
                <button type="button" className="btn-link" onClick={() => void carregarBiblioteca()}>
                  Tentar de novo
                </button>
              </p>
            )}
            {!bibliotecaErro && !bibliotecaCarregando && itensBiblioteca.length === 0 && (
              <p className="vazia">
                Nenhuma HQ salva em {estado?.pastaExibicao || "~/Quadrinhos"} ainda. Baixe uma série e ela aparece aqui.
              </p>
            )}
            {!bibliotecaErro && itensBiblioteca.length > 0 && gruposBiblioteca.length === 0 && (
              <p className="vazia">Nada encontrado com esse filtro.</p>
            )}
            <div className="bib-grupos" aria-busy={bibliotecaCarregando}>
              {gruposBiblioteca.map((g) => {
                const aberto = gruposExpandidos.has(g.nomeSerie) || g.itens.length <= 2;
                const visiveis = aberto ? g.itens : g.itens.slice(0, 2);
                return (
                  <section key={g.nomeSerie} className="bib-grupo" aria-label={g.nomeSerie}>
                    <div className="bib-grupo__topo">
                      <h2 className="bib-grupo__titulo">{g.nomeSerie}</h2>
                      <span className="bib-grupo__conta">
                        {g.itens.length} {g.itens.length === 1 ? "edição na pasta" : "edições na pasta"}
                      </span>
                      {g.itens.length > 2 && (
                        <button type="button" className="btn-link bib-grupo__ver" onClick={() => alternarGrupo(g.nomeSerie)} aria-expanded={aberto}>
                          {aberto ? "Ver menos" : `Ver todas as ${g.itens.length}`}
                        </button>
                      )}
                    </div>
                    <ul className="bib-arquivos">
                      {visiveis.map((item) => {
                        const ativo = leitorArquivo === item.arquivo;
                        const irmaos = acharIrmao(item, itensBiblioteca);
                        const primario = item.ptbr ? item : (irmaos.ptbr ?? item);
                        const secundario = item.ptbr ? irmaos.original : irmaos.ptbr ? item : undefined;
                        const p = progresso[item.arquivo];
                        const leitura = p?.pagina ? (p.total ? `Lendo pág. ${p.pagina}/${p.total}` : `Lendo pág. ${p.pagina}`) : null;
                        const podeThumb = !["PDF", "CBR", "EPUB"].includes(item.formato) && !thumbsFalhas.has(item.arquivo);
                        return (
                          <li key={item.arquivo} className={`arquivo ${ativo ? "arquivo--ativo" : ""}`}>
                            <button
                              type="button"
                              className="arquivo__abrir"
                              onClick={() => abrirLeitor(item)}
                              aria-current={ativo ? "true" : undefined}
                              aria-label={`Abrir no leitor: ${item.nome}${item.ptbr ? ", PT-BR" : ""}`}
                            >
                              <span className="arquivo__thumb">
                                <span className="arquivo__sem-thumb" aria-hidden="true">
                                  {item.formato}
                                </span>
                                {podeThumb && (
                                  <img
                                    src={bibliotecaPaginaSrc(item.arquivo, 1)}
                                    alt=""
                                    width={56}
                                    height={84}
                                    loading="lazy"
                                    onError={() => marcarThumbFalha(item.arquivo)}
                                  />
                                )}
                              </span>
                              <span className="arquivo__texto">
                                <span className="arquivo__titulo">{item.nome}</span>
                                <span className="arquivo__meta">
                                  {item.formato} · {formatarMB(item.tamanhoMB)}
                                  {leitura ? ` · ${leitura}` : ""}
                                </span>
                                <span className={`tag ${item.ptbr ? "tag--marca" : "tag--neutra"}`}>{item.ptbr ? "[PT-BR]" : "[EN]"}</span>
                              </span>
                            </button>
                            <div className="arquivo__acoes">
                              <button type="button" className="btn btn--acao btn--mini" onClick={() => abrirLeitor(primario)}>
                                Ler {primario.ptbr ? "[PT-BR]" : ""}
                              </button>
                              {secundario && (
                                <button type="button" className="btn btn--sec btn--mini" onClick={() => abrirLeitor(secundario)}>
                                  Original
                                </button>
                              )}
                            </div>
                          </li>
                        );
                      })}
                    </ul>
                  </section>
                );
              })}
            </div>
          </div>
        </section>

        <aside className="bib-leitor" aria-labelledby="titulo-leitor">
          <p className="kicker">LEITOR ATIVO</p>
          {!leitorItem ? (
            <p className="bib-leitor__vazio">Escolha uma edição na lista para ler aqui mesmo.</p>
          ) : (
            <>
              <h2 id="titulo-leitor" className="bib-leitor__titulo">
                {leitorItem.nome}
              </h2>
              <p className="bib-leitor__serie">
                {leitorItem.serie} · {leitorFormato}
                {leitorTotal > 0 ? ` · ${leitorTotal} páginas` : ""}
              </p>
              {leitorIrmao && (leitorIrmao.ptbr || leitorIrmao.original) && (
                <div className="bib-leitor__alternar" role="group" aria-label="Versão do arquivo">
                  {leitorIrmao.ptbr && (
                    <button
                      type="button"
                      className={`chip ${leitorArquivo === leitorIrmao.ptbr.arquivo ? "chip--marca" : ""}`}
                      aria-pressed={leitorArquivo === leitorIrmao.ptbr.arquivo}
                      onClick={() => abrirLeitor(leitorIrmao.ptbr!)}
                    >
                      PT-BR
                    </button>
                  )}
                  {leitorIrmao.original && (
                    <button
                      type="button"
                      className={`chip ${leitorArquivo === leitorIrmao.original.arquivo ? "chip--ativa" : ""}`}
                      aria-pressed={leitorArquivo === leitorIrmao.original.arquivo}
                      onClick={() => abrirLeitor(leitorIrmao.original!)}
                    >
                      Original
                    </button>
                  )}
                </div>
              )}
              <div className={`leitor-moldura ${leitorPdf ? "leitor-moldura--pdf" : ""}`}>
                {leitorCarregando && (
                  <p className="estado-linha" role="status">
                    <span className="spinner" aria-hidden="true" /> Abrindo arquivo...
                  </p>
                )}
                {!leitorCarregando && leitorErro && (
                  <p className="aviso aviso--erro" role="alert">
                    Não foi possível abrir o arquivo: {leitorErro}
                  </p>
                )}
                {!leitorCarregando && !leitorErro && leitorPdf && (
                  <iframe
                    key={leitorArquivo}
                    className="leitor-pdf"
                    src={bibliotecaArquivoSrc(leitorArquivo || "")}
                    title={`PDF: ${leitorItem.nome}`}
                  />
                )}
                {!leitorCarregando && !leitorErro && !leitorPdf && leitorPaginasOk && (
                  <>
                    {leitorImgCarregando && (
                      <p className="estado-linha leitor-carregando" role="status">
                        <span className="spinner" aria-hidden="true" /> Carregando página {leitorPagina}...
                      </p>
                    )}
                    {leitorImgErro ? (
                      <p className="aviso aviso--erro" role="alert">
                        Não deu para carregar esta página.
                      </p>
                    ) : (
                      <img
                        key={`${leitorArquivo}-${leitorPagina}`}
                        className="leitor-pagina"
                        width={800}
                        height={1200}
                        src={bibliotecaPaginaSrc(leitorArquivo || "", leitorPagina)}
                        alt={`Página ${leitorPagina} de ${leitorTotal} de ${leitorItem.nome}`}
                        onLoad={() => setLeitorImgCarregando(false)}
                        onError={() => {
                          setLeitorImgCarregando(false);
                          setLeitorImgErro(true);
                        }}
                      />
                    )}
                  </>
                )}
                {!leitorCarregando && !leitorErro && !leitorPdf && !leitorPaginasOk && (
                  <p className="vazia">
                    Prévia dentro do app não disponível para {leitorFormato}. Abra o arquivo no seu leitor de quadrinhos — ele está em{" "}
                    <code>
                      {estado?.pastaExibicao || "~/Quadrinhos"}/{leitorItem.arquivo}
                    </code>
                    .
                  </p>
                )}
              </div>
              {!leitorCarregando && !leitorErro && !leitorPdf && leitorPaginasOk && (
                <div className="leitor-pager">
                  <button type="button" className="btn btn--sec btn--mini" onClick={() => mudarPaginaLeitor(leitorPagina - 1)} disabled={leitorPagina <= 1}>
                    ‹ Anterior
                  </button>
                  <span className="leitor-pager__conta" aria-live="polite">
                    Pág. <strong>{leitorPagina}</strong> / {leitorTotal}
                  </span>
                  <button
                    type="button"
                    className="btn btn--sec btn--mini"
                    onClick={() => mudarPaginaLeitor(leitorPagina + 1)}
                    disabled={leitorPagina >= leitorTotal}
                  >
                    Próxima ›
                  </button>
                </div>
              )}
              {leitorArquivo && (
                <p className="leitor-caminho">
                  Arquivo local:{" "}
                  <code>
                    {(estado?.pastaExibicao || "~/Quadrinhos").replace(/[\\/]+$/, "")}/{leitorArquivo}
                  </code>
                </p>
              )}
            </>
          )}
        </aside>
      </div>
    </div>
  );

  const telaAcompanhando = (
    <div className="tela--acompanhando">
      <div className="secao-topo secao-topo--tela">
        <div>
          <p className="kicker">SÉRIES QUE VOCÊ ACOMPANHA</p>
          <h1 className="titulo-tela">Acompanhando</h1>
        </div>
        <button
          type="button"
          className="btn btn--sec"
          onClick={() => void verificarAcompanhados()}
          disabled={verificandoAcomp || acompanhados.length === 0}
        >
          {verificandoAcomp ? "Verificando..." : "Verificar novas edições"}
        </button>
      </div>
      {acompanhados.length === 0 ? (
        <p className="vazia">
          Você ainda não acompanha nenhuma série. Abra uma série em Buscar e toque em “Acompanhar série” — quando o catálogo tiver edições novas, elas
          aparecem aqui e no contador do topo.
        </p>
      ) : (
        <ul className="grade-acomp">
          {acompanhados.map((a) => {
            const novas = novasDe(a);
            return (
              <li key={a.leitor} className="acomp">
                <button type="button" className="acomp__abrir" onClick={() => abrirAcompanhada(a)} aria-label={`Abrir série ${a.titulo}`}>
                  <span className="acomp__capa">
                    <span className="capa-vazia" aria-hidden="true">
                      {(a.titulo || "?").slice(0, 1)}
                    </span>
                    {a.capa && <img src={capaSrc(a.capa)} alt="" width={300} height={450} loading="lazy" onError={(e) => e.currentTarget.classList.add("falhou")} />}
                    {novas > 0 && (
                      <span className="card__novas">
                        {novas} {novas === 1 ? "NOVA" : "NOVAS"}
                      </span>
                    )}
                  </span>
                  <span className="acomp__titulo">{a.titulo}</span>
                  <span className="acomp__meta">
                    {a.total} {a.total === 1 ? "edição" : "edições"}
                    {a.total > 0 ? ` · ${a.vistas} vistas` : ""}
                  </span>
                </button>
                <button type="button" className="btn-link" onClick={() => deixarDeAcompanhar(a.leitor)}>
                  Deixar de acompanhar
                </button>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );

  const telaIA = (
    <VistaIA
      ia={ia}
      erroConexao={iaErro}
      aoAtualizar={(v) => {
        setIa(v);
        setIaErro("");
      }}
      aoRecarregar={() => void recarregarIA()}
      aoMudarSujo={setIaSujo}
    />
  );

  return (
    <div className="app">
      <a className="pular" href="#conteudo">
        Pular para o conteúdo
      </a>
      <header className="topo">
        <div className="topo__interno">
          <button type="button" className="marca" onClick={() => clicarAba("buscar")} aria-label="Batcaverna — início">
            <svg className="marca__icone" viewBox="0 0 32 16" aria-hidden="true" focusable="false">
              <path
                d="M16 2c-2.2 2.8-5.2 3.6-8 3-1.5 2.8-4.6 4.2-8 4 2.4 1.6 5 2.3 7.6 2 2 .5 3.8 1.7 5 3.2l1.4-2.6.4 3.4h3.2l.4-3.4 1.4 2.6c1.2-1.5 3-2.7 5-3.2 2.6.3 5.2-.4 7.6-2-3.4.2-6.5-1.2-8-4-2.8.6-5.8-.2-8-3z"
                fill="currentColor"
              />
            </svg>
            <span>BATCAVERNA</span>
          </button>
          <nav className="abas" aria-label="Seções do app">
            {abas.map((a) => (
              <button
                key={a.id}
                type="button"
                className={`aba ${aba === a.id ? "aba--ativa" : ""}`}
                aria-current={aba === a.id ? "page" : undefined}
                onClick={() => clicarAba(a.id)}
              >
                {a.rotulo}
                {!!a.badge && a.badge > 0 && (
                  <span className="aba__badge" aria-label={`${a.badge} ${a.badge === 1 ? "série com" : "séries com"} edições novas`}>
                    {a.badge}
                  </span>
                )}
              </button>
            ))}
          </nav>
          <div className="topo__dir">
            <button
              type="button"
              className="pilha-btn"
              onClick={() => setPilhaAberta(true)}
              aria-label={`Abrir pilha: ${totalEdicoesPilha} ${totalEdicoesPilha === 1 ? "edição" : "edições"}${
                ativosCount > 0 ? `, ${ativosCount} em andamento` : ""
              }`}
            >
              <span className="pilha-btn__rotulo">PILHA</span>
              <span className="pilha-btn__num">{totalEdicoesPilha}</span>
              {ativosCount > 0 && (
                <span className="pilha-btn__pulso" aria-hidden="true">
                  {pctAtivos}%
                </span>
              )}
            </button>
            <span className="topo__pasta" title={estado?.pasta || "Pasta de HQs"}>
              {estado?.pastaExibicao || "~/Quadrinhos"}
            </span>
          </div>
        </div>
      </header>
      <main id="conteudo" className="conteudo" tabIndex={-1}>
        {aba === "buscar" ? rotaLeitor ? telaSerie : telaBusca : aba === "biblioteca" ? telaBiblioteca : aba === "acompanhando" ? telaAcompanhando : telaIA}
      </main>

      {pilhaAberta && (
        <Modal idTitulo="titulo-pilha-sheet" aoFechar={() => setPilhaAberta(false)} classe="modal--pilha">
          <div className="modal__topo">
            <p className="kicker">PILHA E FILA</p>
            <button type="button" className="icone-btn" onClick={() => setPilhaAberta(false)} aria-label="Fechar pilha" data-autofocus>
              <Icone nome="x" />
            </button>
          </div>
          <PainelPilha id="titulo-pilha-sheet" {...pilhaProps} />
        </Modal>
      )}
      {previa && (
        <ModalPrevia leitor={previa.leitor} edicao={previa.edicao} tituloSerie={previa.tituloSerie} aoFechar={() => setPrevia(null)} />
      )}
      {aviso && (
        <div className="toast" role="status" aria-live="polite">
          <span className="toast__texto">{aviso.texto}</span>
          {aviso.acao && (
            <button
              type="button"
              className="toast__acao"
              onClick={() => {
                aviso.acao?.fn();
                setAviso(null);
              }}
            >
              {aviso.acao.rotulo}
            </button>
          )}
          <button type="button" className="icone-btn icone-btn--mini" onClick={() => setAviso(null)} aria-label="Fechar aviso">
            <Icone nome="x" tam={14} />
          </button>
        </div>
      )}
    </div>
  );
}

