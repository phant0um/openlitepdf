package domain

import (
	"errors"
	"math"
	"time"
)

// Erros sentinela de limite. Ficam aqui porque cada um é um teto de recurso do app,
// e não um erro de sistema: a CLI mapeia cada um para uma causa e um próximo passo.
var (
	ErrFileTooLarge  = errors.New("arquivo acima do limite de tamanho")
	ErrTooManyPages  = errors.New("documento acima do teto de páginas")
	ErrNoPages       = errors.New("documento sem páginas")
	ErrRenderSize    = errors.New("tamanho de renderização inválido")
	ErrPageTooLarge  = errors.New("página acima do teto de pixels")
	ErrRenderTimeout = errors.New("renderização de página excedeu o tempo")
	ErrEngineMemory  = errors.New("motor PDF excedeu o limite de memória")
	ErrWorkerRSS     = errors.New("processo excedeu o limite de memória residente")
	ErrWorkerTimeout = errors.New("worker não respondeu a tempo")
	// ErrWorkerKilled é o worker morto por sinal que o pai não mandou (ex.: SIGKILL do sandbox).
	// Não é teto do app: o usuário só precisa tentar de novo ou dividir o arquivo.
	ErrWorkerKilled = errors.New("worker morto por sinal externo")
	// ErrWorkerProtocol é a resposta do worker fora do contrato (ausente, JSON inválido ou
	// nonce de outro pedido). O pai descarta tudo: não há como confiar no resultado.
	ErrWorkerProtocol = errors.New("resposta do worker fora do contrato")
	// ErrMalformed agrupa parse falho, bomba de compressão e referência circular.
	// Um código só porque, para o usuário, todos pedem a mesma ação: outro arquivo ou cópia limpa.
	ErrMalformed = errors.New("PDF malformado ou estrutura hostil")
)

// Os tetos abaixo são o contrato de segurança do app. Mudar um valor muda o que
// o usuário consegue abrir, então cada um tem a unidade e o motivo escritos ao lado.
const (
	// Unidade binária (MiB) porque é tamanho de arquivo e de memória, que o sistema
	// mede em potências de 2. Um MB decimal aqui daria um limite menor que o esperado.
	MaxFileBytes int64 = 500 << 20

	// Um byte além do limite: o leitor lê até aqui e, se chegar a ler esse byte,
	// sabe que o arquivo é maior que o teto sem precisar carregar o arquivo inteiro.
	ReadCapBytes = MaxFileBytes + 1

	// Teto de páginas do documento, valor fixado na spec (AC6.1). Não é medido: se o
	// número mudar, muda junto a mensagem de ErrTooManyPages no catálogo.
	MaxPages = 10000

	// Teto da listagem de anotações, valor da spec. Mesmo papel de MaxPages: limita a
	// saída que um arquivo com muitas anotações consegue produzir.
	MaxAnnotsListed = 10000

	// Caracteres de contexto de cada lado de uma ocorrência da busca (AC20.1). 40 cabe numa
	// linha do painel de busca junto com o termo; mais que isso seria cortado no desenho.
	ContextoBusca = 40

	// Teto de linhas da lista do painel de busca (AC22.5). O motor pode devolver até 10.000
	// ocorrências; desenhar todas a cada quadro pesaria. O contador continua contando todas.
	MaxSearchListed = 500

	// Decimal (10^6) porque megapixel é a unidade que o usuário lê em medidores de câmera.
	// Pixels, não bytes: o custo de renderizar cresce com a área.
	MaxRenderPixels int64 = 64_000_000

	// Tempo por página. Cinco segundos separa página pesada legítima de travamento,
	// e um teto menor reprovaria PDFs com fontes grandes em máquina lenta.
	PageTimeout = 5 * time.Second

	// Memória do motor WASM, em bytes binários: é o que o runtime aloca de fato.
	EngineMemoryBytes int64 = 1 << 30

	// Página WASM tem 64 KiB fixos. Derivar o número de páginas daqui evita
	// um valor mágico que divergiria de EngineMemoryBytes se um dos dois mudasse.
	EngineMemoryPages = EngineMemoryBytes / 65536

	// Teto de RSS do worker, também binário pelo mesmo motivo de MaxFileBytes.
	WorkerRSSBytes int64 = 1 << 30

	// Limite macio do heap Go (runtime/debug.SetMemoryLimit), aplicado no início do processo.
	// WHY: cada página a 144 dpi vira um RGBA de ~8 MB que vira lixo logo depois; com o GOGC
	// padrão o coletor deixa o heap dobrar antes de rodar, e o pico de 300 páginas oscilava
	// entre ~410 e ~660 MiB (AC1.4 pede < 600). Medido no M5 (T045): 256 MiB faz o GC rodar
	// sem parar durante a compilação do wazero e o frio sobe para ~1,2 s; 384 MiB deu pico de
	// 380 a 460 MiB com frio de ~0,62 s. É macio: o runtime ultrapassa se precisar, não aborta.
	GoSoftMemoryLimitBytes int64 = 384 << 20

	// Resolução da impressão por raster (ADR 0008). 300 dpi é o que a impressora de escritório
	// reproduz sem serrilhado; mais que isso só aumenta o job e o custo do WASM por página.
	PrintDPI = 300

	// PrintScale converte pontos (1/72 pol) em pixels de impressão. WHY uma constante e não um
	// número no código do render: o ADR 0008 fixa 300 dpi, e o teste e a UI precisam ler o mesmo valor.
	PrintScale = PrintDPI / 72.0

	// Folga de 15% porque a amostragem de RSS é a cada 10 ms: entre duas amostras o
	// pico pode passar do limite, e sem a folga o gate acusaria falso positivo.
	WorkerRSSSlack = 0.15

	// Prazo total do processo worker (um save inteiro). WHY 30 s: a página tem 5 s (PageTimeout)
	// e o worker faz parse, cópia e anexo do documento todo; 30 s cobre PDF grande legítimo sem
	// deixar um filho travado segurar o save para sempre.
	WorkerTimeout = 30 * time.Second
)

// CheckFileSize recusa o arquivo antes de qualquer leitura quando o tamanho já é conhecido.
// Por isso o caller passa o tamanho do stat e não do conteúdo: não abre o que já sabemos grande.
func CheckFileSize(n int64) error {
	if n > MaxFileBytes {
		return ErrFileTooLarge
	}
	return nil
}

// CheckPageCount recusa documentos sem página e documentos acima do teto.
func CheckPageCount(n int) error {
	if n < 1 {
		return ErrNoPages
	}
	if n > MaxPages {
		return ErrTooManyPages
	}
	return nil
}

// CheckRenderSize valida w*h contra MaxRenderPixels sem nunca multiplicar antes do teste.
// A divisão vem antes porque w*h em int64 pode estourar e dar um valor pequeno que passa
// o teto por engano; comparar w com Max/h é o mesmo teste sem o risco de overflow.
func CheckRenderSize(w, h int64) error {
	if w <= 0 || h <= 0 {
		return ErrRenderSize
	}
	if w > MaxRenderPixels/h {
		return ErrPageTooLarge
	}
	return nil
}

// FitPixels reduz w e h na mesma proporção até caber em MaxRenderPixels. Usado na
// impressão (ADR 0008). Nunca aumenta: se já cabe, devolve o tamanho original.
// Floor em vez de round porque round pode empurrar o produto acima do teto por 1 px.
func FitPixels(w, h float64) (int64, int64) {
	area := w * h
	if area <= float64(MaxRenderPixels) {
		return int64(math.Floor(w)), int64(math.Floor(h))
	}
	// Escala pela raiz da razão de áreas: fator linear que leva a área exatamente ao teto.
	s := math.Sqrt(float64(MaxRenderPixels) / area)
	return int64(math.Floor(w * s)), int64(math.Floor(h * s))
}
