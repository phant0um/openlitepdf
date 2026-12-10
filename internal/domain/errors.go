package domain

import (
	"errors"
	"fmt"
	"strings"
)

// ExitCode é o código de saída do processo. Os valores são o contrato com quem
// chama o app (scripts, CI): mudar um número quebra quem depende dele.
type ExitCode int

const (
	ExitOK         ExitCode = 0 // operação concluída
	ExitFail       ExitCode = 1 // falha da operação: limite estourado, arquivo hostil, erro de save
	ExitUsage      ExitCode = 2 // uso ou entrada inválida: flag, quad, texto, página
	ExitDependency ExitCode = 3 // dependência ausente no sistema (sandbox-exec, ADR 0006)
)

// UserError é o que chega ao usuário: um código estável, a causa em português e o
// próximo passo. Exige causa e próximo passo porque mensagem sem ação é o que AC9.5 proíbe.
type UserError struct {
	Code  string
	Cause string
	Next  string
	Exit  ExitCode
}

// Error devolve só a causa. Assim um UserError pode viajar como error comum
// e ainda assim mostrar a frase certa quando alguém só imprime o erro.
func (e UserError) Error() string { return e.Cause }

// Sentinelas de save e ambiente. Ficam no domínio porque a regra (o que é inseguro,
// o que é somente leitura) vale antes de qualquer I/O; a borda só observa e reporta.
var (
	ErrDiskChanged = errors.New("arquivo mudou no disco desde a abertura")
	ErrReadOnly    = errors.New("arquivo somente leitura")
	// ErrNotIncremental: o worker não deixou o original como prefixo exato do novo arquivo.
	// Sem essa prova, o rename substituiria o PDF por uma reescrita que pode perder dados.
	ErrNotIncremental     = errors.New("gravação não incremental")
	ErrNeedRewrite        = errors.New("versão do PDF abaixo de 1.4")
	ErrSignatureWillBreak = errors.New("salvar quebraria assinatura digital")
	ErrSandboxMissing     = errors.New("sandbox-exec ausente")
	ErrCacheInsecure      = errors.New("cache com permissão insegura")
	// ErrKeymap é um bug do próprio app (DefaultKeymap quebrado), não entrada do usuário.
	// Fica no catálogo com exit 1 para o desenvolvedor ver a causa e o próximo passo.
	ErrKeymap = errors.New("mapa de teclas inválido")
	// ErrEditStackFull é o teto de MaxEditDepth na pilha de edição. É limite da sessão,
	// não entrada inválida: a pessoa salva para liberar espaço.
	ErrEditStackFull = errors.New("pilha de edição cheia")
	// ErrSearchQuery recusa o termo de busca antes de chegar ao motor: vazio, longo demais ou
	// com controle/bidi. É entrada do usuário, então exit 2 (uso), não falha do arquivo.
	ErrSearchQuery = errors.New("termo de busca inválido")
	// ErrInterrupted: SIGINT ou SIGTERM chegou durante o save. Entra como causa do contexto
	// (context.WithCancelCause), e o Save a devolve no lugar de "context canceled" para o
	// chamador dizer ao usuário o que aconteceu.
	ErrInterrupted = errors.New("gravação interrompida por sinal")
	// ErrAnotacaoNaoEncontrada: nenhuma anotação da página casa com a chave do pedido de exclusão.
	// Pode acontecer se o arquivo mudou por fora; o PDF fica intacto e o usuário reabre.
	ErrAnotacaoNaoEncontrada = errors.New("anotação não encontrada pela chave")
	// ErrChaveAmbigua: a chave casa com mais de uma anotação. Excluir uma delas seria escolher
	// no escuro, então nenhuma sai (a chave vem do arquivo, que é entrada hostil).
	ErrChaveAmbigua = errors.New("chave casa com mais de uma anotação")
	// ErrExcluirVersao: exclusão incremental exige PDF 1.4 ou mais novo. Sem reescrita para excluir,
	// versão antiga recusa com a causa em vez de gravar algo que o leitor não aceita.
	ErrExcluirVersao = errors.New("exclusão exige PDF 1.4 ou mais novo")
)

// entry liga um sentinela ao erro que o usuário vê. Campo embutido: UserError
// fica acessível direto (e.Next), sem prefixo de struct aninhada.
type entry struct {
	sentinel error
	UserError
}

// catalog é a única fonte de texto de erro. Todo sentinela exportado precisa de uma
// linha aqui; o teste de cobertura quebra se alguém esquecer.
var catalog = []entry{
	// Entrada de usuário do T010: a pessoa corrige o comando e roda de novo.
	{ErrAnnotType, UserError{"annot_type", "Tipo de anotação desconhecido.", "Use highlight, underline ou note.", ExitUsage}},
	{ErrQuadEmpty, UserError{"quad_empty", "Faltam coordenadas do quad.", "Informe 8 valores por quad (4 pontos x,y).", ExitUsage}},
	{ErrQuadCount, UserError{"quad_count", "O número de coordenadas não é múltiplo de 8.", "Informe 8 valores por quad (4 pontos x,y).", ExitUsage}},
	{ErrQuadTooMany, UserError{"quad_too_many", "Há quads demais numa só anotação.", "Divida a seleção em anotações menores.", ExitUsage}},
	{ErrQuadNonFinite, UserError{"quad_non_finite", "Uma coordenada não é número finito.", "Confira as coordenadas; use só números, sem NaN nem infinito.", ExitUsage}},
	{ErrQuadOutOfBounds, UserError{"quad_out_of_bounds", "O quad cai fora da área da página.", "Confira as coordenadas; elas devem estar dentro da página.", ExitUsage}},
	{ErrTextTooLong, UserError{"text_too_long", "O texto da nota passa do limite de bytes.", "Encurte a nota.", ExitUsage}},
	{ErrTextEncoding, UserError{"text_encoding", "O texto não é UTF-8 válido.", "Salve o texto em UTF-8 e tente de novo.", ExitUsage}},
	{ErrTextEmpty, UserError{"text_empty", "A nota está sem texto.", "Informe o texto da nota ou use outro tipo de anotação.", ExitUsage}},
	{ErrPageRange, UserError{"page_range", "A página não existe no documento.", "Use um número de página entre 1 e o total de páginas.", ExitUsage}},
	{ErrRenderSize, UserError{"render_size", "Tamanho de renderização inválido.", "Informe largura e altura maiores que zero.", ExitUsage}},
	{ErrSearchQuery, UserError{"search_query", "O termo de busca está vazio, é longo demais ou tem caractere de controle.", "Informe um termo de até 256 caracteres, sem quebra de linha nem caractere invisível.", ExitUsage}},

	// Limites e entrada hostil: o arquivo não é processado; a saída é outro arquivo.
	{ErrFileTooLarge, UserError{"file_too_large", "O arquivo passa de 500 MB, o limite do app.", "Divida o PDF em partes menores e abra cada uma.", ExitFail}},
	{ErrTooManyPages, UserError{"too_many_pages", "O PDF passa de 10.000 páginas, o limite do app.", "Divida o PDF em partes menores e abra cada uma.", ExitFail}},
	{ErrNoPages, UserError{"no_pages", "O PDF não tem nenhuma página.", "Confira se o arquivo está completo e gere o PDF de novo.", ExitFail}},
	{ErrPageTooLarge, UserError{"page_too_large", "A página passa de 64 megapixels, o limite do app.", "Renderize em resolução menor; a impressão já ajusta a página ao limite.", ExitFail}},
	{ErrRenderTimeout, UserError{"render_timeout", "A página demorou mais de 5 segundos para renderizar.", "Tente de novo; se repetir, rode `openlitepdf doctor`.", ExitFail}},
	{ErrEngineMemory, UserError{"engine_memory", "O motor PDF estourou o limite de 1 GiB de memória.", "Divida o PDF em partes menores e abra cada uma.", ExitFail}},
	{ErrWorkerRSS, UserError{"worker_rss", "O processo passou de 1 GiB de memória residente.", "Divida o PDF em partes menores e abra cada uma.", ExitFail}},
	{ErrWorkerTimeout, UserError{"worker_timeout", "O processo de leitura não respondeu a tempo e foi encerrado.", "Tente de novo; se repetir, rode `openlitepdf doctor`.", ExitFail}},
	{ErrWorkerKilled, UserError{"worker_killed", "O processo de leitura foi encerrado pelo sistema antes de terminar.", "Tente de novo; se repetir, divida o PDF em partes menores.", ExitFail}},
	{ErrWorkerProtocol, UserError{"worker_protocol", "O processo de leitura respondeu fora do contrato e o resultado foi descartado.", "Tente de novo; se repetir, rode `openlitepdf doctor`.", ExitFail}},
	{ErrMalformed, UserError{"malformed", "O PDF é malformado ou tem estrutura recusada (bomba de compressão ou referência circular).", "Abra o arquivo no leitor original, salve uma cópia limpa e tente com ela.", ExitFail}},

	// Save e ambiente: a operação para e nada é gravado no original.
	{ErrDiskChanged, UserError{"disk_changed", "O arquivo mudou no disco desde que foi aberto.", "Rode de novo para reabrir o arquivo atual; nada foi gravado.", ExitFail}},
	{ErrReadOnly, UserError{"read_only", "O arquivo está somente leitura.", "Dê permissão de escrita ao arquivo e rode de novo.", ExitFail}},
	{ErrNotIncremental, UserError{"not_incremental", "A gravação não manteve o conteúdo original; o arquivo não foi alterado.", "Rode de novo; se repetir, rode `openlitepdf doctor` e anote a mensagem.", ExitFail}},
	{ErrNeedRewrite, UserError{"need_rewrite", "O PDF é versão anterior a 1.4 e não aceita a anotação sem reescrita.", "Rode de novo com --rewrite (cria backup antes).", ExitFail}},
	{ErrSignatureWillBreak, UserError{"signature_break", "Reescrever o PDF invalidaria a assinatura digital; a assinatura será invalidada.", "Rode de novo com --rewrite --force para aceitar a invalidação (cria backup antes).", ExitFail}},
	{ErrSandboxMissing, UserError{"sandbox_missing", "O sandbox-exec, necessário para ler PDFs, não foi encontrado.", "Rode `openlitepdf doctor`; leitura e busca continuam disponíveis.", ExitDependency}},
	{ErrCacheInsecure, UserError{"cache_insecure", "A pasta de cache tem permissão insegura e foi recusada.", "Deixe a pasta de cache acessível só ao seu usuário e rode de novo.", ExitFail}},
	{ErrInterrupted, UserError{"interrupted", "A gravação foi interrompida antes de terminar.", "Nada foi gravado no arquivo original; rode de novo.", ExitFail}},
	{ErrAnotacaoNaoEncontrada, UserError{"annot_not_found", "A anotação não está mais no arquivo.", "Reabra o arquivo para ver o estado atual; nada foi alterado.", ExitFail}},
	{ErrChaveAmbigua, UserError{"annot_ambiguous", "Mais de uma anotação casa com esta, então nenhuma foi excluída.", "Remova as duplicadas pelo leitor original e reabra o arquivo.", ExitFail}},
	{ErrExcluirVersao, UserError{"delete_version", "O PDF é anterior a 1.4 e não aceita exclusão sem reescrita.", "Exclusão em PDF antigo ainda não é suportada; nada foi alterado.", ExitFail}},

	// Mapa de teclas: defeito do código, não da entrada. O app não sobe com atalho em conflito.
	{ErrKeymap, UserError{"keymap", "Atalho duplicado no mapa de teclas.", "Corrija DefaultKeymap; cada tecla serve a uma ação só.", ExitFail}},

	// Pilha de edição: é limite da sessão. Salvar zera a pilha, então o próximo passo é salvar.
	{ErrEditStackFull, UserError{"edit_stack_full", "Há anotações pendentes demais para desfazer nesta sessão.", "Salve o documento para liberar a pilha de edição.", ExitFail}},
}

// validateCatalog reprova qualquer entrada que quebraria a promessa de AC9.5 ou
// deixaria Classify ambíguo. Roda como teste, não em runtime, porque um catálogo
// ruim é erro de código e não de entrada do usuário.
func validateCatalog(es []entry) error {
	codes := make(map[string]bool, len(es))
	sentinels := make([]error, 0, len(es))
	for i, e := range es {
		if e.sentinel == nil {
			return fmt.Errorf("entrada %d sem sentinela", i)
		}
		for _, s := range sentinels {
			if s == e.sentinel {
				return fmt.Errorf("entrada %d repete sentinela %q", i, e.sentinel)
			}
		}
		sentinels = append(sentinels, e.sentinel)
		if strings.TrimSpace(e.Code) == "" {
			return fmt.Errorf("entrada %d sem código", i)
		}
		if codes[e.Code] {
			return fmt.Errorf("código %q repetido", e.Code)
		}
		codes[e.Code] = true
		// TrimSpace faz "   " contar como vazio. Sem ele, um próximo passo só de espaços
		// passaria no gate e o usuário ficaria sem ação, que é o defeito que AC9.5 proíbe.
		if strings.TrimSpace(e.Cause) == "" {
			return fmt.Errorf("%s sem causa", e.Code)
		}
		if strings.TrimSpace(e.Next) == "" {
			return fmt.Errorf("%s sem próximo passo (AC9.5)", e.Code)
		}
		if e.Exit < ExitFail || e.Exit > ExitDependency {
			return fmt.Errorf("%s com exit %d fora de 1..3", e.Code, e.Exit)
		}
	}
	return nil
}

// Classify traduz qualquer erro para UserError. Usa errors.Is e não ==, porque os
// erros chegam embrulhados com %w (ex.: "...: valor 12") e a identidade se perde no wrap.
func Classify(err error) UserError {
	if err == nil {
		return UserError{Exit: ExitOK}
	}
	for _, e := range catalog {
		if errors.Is(err, e.sentinel) {
			ue := e.UserError
			// O detalhe (ex.: "valor 12") é o que diferencia duas ocorrências do mesmo erro.
			// Anexa à causa só quando sobra texto depois de tirar a mensagem do sentinela.
			if det := detalhe(err, e.sentinel); det != "" {
				ue.Cause = strings.TrimSuffix(ue.Cause, ".") + " (" + det + ")."
			}
			return ue
		}
	}
	// Desconhecido vira internal e não um código inventado: quem vê "internal" sabe
	// que é bug do app e pode anotar a mensagem para o relato.
	return UserError{
		Code:  "internal",
		Cause: "Erro interno inesperado.",
		Next:  "Tente de novo; se repetir, rode `openlitepdf doctor` e anote a mensagem.",
		Exit:  ExitFail,
	}
}

// CodeFor devolve o código estável do catálogo para o erro, ou "" quando nenhum sentinela casa.
//
// WHY "" e não "internal": o worker só repassa códigos que o pai consegue traduzir de volta com
// SentinelForCode. Erro desconhecido fica sem código e segue o caminho de falha genérica.
func CodeFor(err error) string {
	for _, e := range catalog {
		if errors.Is(err, e.sentinel) {
			return e.Code
		}
	}
	return ""
}

// SentinelForCode é o inverso de CodeFor: dado o código que veio do worker, devolve o sentinela
// do catálogo. Código vazio ou desconhecido devolve false.
//
// WHY função pura sobre o catálogo: o pai confia no código do filho só para escolher a mensagem
// de erro. Quem decide se grava é o store, nunca o código.
func SentinelForCode(code string) (error, bool) {
	if code == "" {
		return nil, false
	}
	for _, e := range catalog {
		if e.Code == code {
			return e.sentinel, true
		}
	}
	return nil, false
}

// detalhe tira o texto do sentinela da mensagem do erro e devolve o que sobrou
// (sem ": " de separação). Vazio quando o erro é só o próprio sentinela.
func detalhe(err error, sentinel error) string {
	msg := err.Error()
	if msg == sentinel.Error() {
		return ""
	}
	rest := strings.Replace(msg, sentinel.Error(), "", 1)
	return strings.Trim(rest, ": ")
}
