package domain

import (
	"fmt"
	"strings"
)

// TextKind diz o papel do texto na tela. Começa em 1 pelo mesmo motivo de AnnotType:
// o zero value não pode parecer um papel válido por engano.
type TextKind int

const (
	Button TextKind = iota + 1
	Label
	Empty
	Message
)

// UIText é uma entrada do catálogo de microcopy. O ID é a chave estável para o teste e
// para quem procura um texto; o Text é o que a pessoa lê.
type UIText struct {
	ID   string
	Kind TextKind
	Text string
}

// UITexts é a fonte única dos textos fixos da interface. Só entra o que a spec da v0.1
// cita: rótulos inventados viram fluxo que ninguém aprovou.
var UITexts = []UIText{
	{"tela_vazia", Empty, "Arraste um PDF para cá ou use Cmd+O"},
	// Aviso de duplicata (AC4.15): a pergunta diz o que aconteceu, e os botões dizem a ação.
	{"duplicata_pergunta", Message, "Este trecho já tem uma anotação igual neste PDF. Anotar mesmo assim?"},
	{"duplicata_anotar", Button, "Anotar mesmo assim"},
	{"duplicata_cancelar", Button, "Cancelar"},
	// Troca de documento com pendências: a pergunta diz o que acontece, e os botões dizem a ação.
	{"troca_pergunta", Message, "Este PDF tem alterações não salvas. Salvar antes de abrir outro?"},
	{"troca_salvar", Button, "Salvar"},
	{"troca_descartar", Button, "Descartar"},
	{"troca_cancelar", Button, "Cancelar"},
	// Fechar a janela com pendências (AC8.4): a pergunta diz o que acontece; os botões são os de troca.
	{"fecha_pergunta", Message, "Este PDF tem alterações não salvas. Salvar antes de fechar?"},
	// Copiar Seleção sem texto recuperável (AC9.8b): a pergunta diz a causa e o próximo passo; o botão
	// diz que foi lido, porque "OK" é proibido no catálogo.
	{"copia_sem_texto", Message, "Esta seleção não tem texto para copiar. Páginas digitalizadas como imagem não têm texto."},
	{"copia_sem_texto_botao", Button, "Entendi"},
	// Export de Anotações (AC11.7): o corte de 10.000 é aviso depois de gravado; a falha de gravação
	// diz o que aconteceu. Os dois usam o botão "Entendi", que o catálogo já tem como rótulo de leitura.
	{"exporta_corte", Message, "O export parou em 10.000 anotações. O restante não entrou no arquivo."},
	{"exporta_erro", Message, "Não foi possível gravar o arquivo de anotações. Nada foi alterado no PDF."},
	{"exporta_aviso_botao", Button, "Entendi"},
	// Link de URI (AC8.5): a pergunta vem seguida da URL escapada; os botões dizem a ação. Recusa de
	// esquema fora da allowlist tem um aviso só, com um botão que diz que foi lido (o catálogo proíbe "OK" como rótulo).
	{"link_pergunta", Message, "Abrir link?"},
	{"link_abrir", Button, "Abrir"},
	{"link_cancelar", Button, "Cancelar"},
	{"link_recusado", Message, "Este link usa um endereço que o OpenLitePDF não abre."},
	{"link_recusado_ok", Button, "Entendi"},
	// Nota de texto (ferramenta Nota): o alerta pede o texto, e os botões dizem a ação.
	{"nota_pergunta", Message, "Digite o texto da nota."},
	{"nota_adicionar", Button, "Adicionar nota"},
	{"nota_cancelar", Button, "Cancelar"},
	// Dicas das amostras de cor do realce (AC17.2): o nome da cor, lido pela dica e pelo leitor de tela.
	{"cor_amarelo", Label, "Amarelo"},
	{"cor_verde", Label, "Verde"},
	{"cor_laranja", Label, "Laranja"},
	{"cor_rosa", Label, "Rosa"},
	{"salvar_falhou_botao", Button, "Voltar ao documento"},
	{"botao_salvar_imprimir", Button, "Salvar e imprimir"},
	// Imprimir com alteração não salva (AC8.7b): a pergunta diz que a impressão usa o arquivo gravado;
	// os botões são "Salvar e imprimir" (acima) e o Cancelar de troca.
	{"imprime_pergunta", Message, "Este PDF tem alterações não salvas. A impressão usa o arquivo gravado. Salvar e imprimir?"},
	// Falha de impressão (página que não virou imagem, ou ponte sem painel): causa e próximo passo.
	{"imprime_falhou", Message, "Uma página não pôde ser preparada para impressão. Tente imprimir de novo; se a falha continuar, salve o PDF e imprima o arquivo salvo."},
	{"imprime_falhou_botao", Button, "Entendi"},
	// Botões Anterior e Próxima ao lado do campo de busca (AC15.1). Button porque são rótulo de botão;
	// o contador "i / n" não tem texto aqui, sai de domain.FormataIndicadorPagina, como o P / N.
	{"busca_anterior", Button, "Anterior"},
	{"busca_proxima", Button, "Próxima"},
	// Painel de busca (AC22.5): o aviso do fim da lista quando o teto cortou ocorrências, e o texto
	// da lista vazia depois de uma busca sem resultado.
	{"busca_fora", Label, "fora da lista; refine o termo"},
	{"busca_vazia", Label, "Nenhuma ocorrência."},
	{"botao_cancelar", Button, "Cancelar"},
	{"botao_anotar_mesmo_assim", Button, "Anotar mesmo assim"},
	// Reusa a constante do painel: o trecho ausente tem um texto só, e duas cópias
	// divergiriam sem que nenhum teste reclamasse.
	{"rotulo_trecho_indisponivel", Label, ExcerptUnavailable},
	// Painel de anotações (AC9.4): o título da página na linha e o aviso quando o PDF não tem nenhuma.
	{"painel_pagina", Label, "Página"},
	{"painel_vazio", Message, "Nenhuma anotação neste PDF."},
	{"painel_copiar_citacao", Button, "Copiar como citação"},
	// Causa e próximo passo do erro de abrir: a tela mostra estes textos quando o erro não traz os seus.
	{"erro_causa_padrao", Message, "Não foi possível abrir este PDF."},
	{"erro_proximo_passo", Message, "Tente outro arquivo."},
	// Aviso no lugar de uma página cujo render falhou: sem ele a página fica só com o fundo, sem explicação.
	{"pagina_falhou", Message, "Não foi possível mostrar esta página."},
	// Rótulos do menu nativo (macOS). Ficam no catálogo para o menu e a tela não divergirem;
	// são Label porque um item de menu não é botão, então a regra de rótulo genérico não se aplica.
	{"menu_app", Label, "OpenLitePDF"},
	{"menu_app_sobre", Label, "Sobre o OpenLitePDF"},
	{"menu_app_ocultar", Label, "Ocultar OpenLitePDF"},
	{"menu_app_sair", Label, "Sair do OpenLitePDF"},
	{"menu_arquivo", Label, "Arquivo"},
	{"menu_arquivo_abrir", Label, "Abrir"},
	{"menu_arquivo_salvar", Label, "Salvar"},
	{"menu_arquivo_fechar", Label, "Fechar"},
	{"menu_arquivo_imprimir", Label, "Imprimir"},
	{"menu_arquivo_exportar_anotacoes", Label, "Exportar Anotações…"},
	{"menu_editar", Label, "Editar"},
	{"menu_editar_desfazer", Label, "Desfazer"},
	{"menu_editar_refazer", Label, "Refazer"},
	{"menu_editar_copiar", Label, "Copiar"},
	{"menu_editar_copiar_citacao", Label, "Copiar como citação"},
	{"menu_editar_excluir_anotacao", Label, "Excluir Anotação"},
	{"barra_selecionar", Label, "Selecionar"},
	{"menu_visualizar", Label, "Visualizar"},
	{"menu_visualizar_zoom_mais", Label, "Zoom mais"},
	{"menu_visualizar_zoom_menos", Label, "Zoom menos"},
	{"menu_visualizar_zoom_real", Label, "Zoom real"},
	{"menu_visualizar_buscar", Label, "Buscar"},
	{"menu_visualizar_proxima", Label, "Próxima ocorrência"},
	{"menu_visualizar_anterior", Label, "Ocorrência anterior"},
	{"menu_visualizar_painel", Label, "Painel de Anotações"},
	{"menu_visualizar_painel_busca", Label, "Painel de busca"},
	{"menu_ir", Label, "Ir"},
	{"menu_ir_pagina_seguinte", Label, "Página seguinte"},
	{"menu_ir_pagina_anterior", Label, "Página anterior"},
	{"menu_ir_voltar", Label, "Voltar"},
	{"menu_ir_avancar", Label, "Avançar"},
	// Rótulos da barra (AC13.4) que o menu não tem com este texto. Os demais botões da barra
	// reusam o ID do menu. Label, e não Button: são nomes de botão de barra, não pergunta
	// com resposta, e a regra de rótulo genérico só vale para Button.
	{"barra_zoom_menos", Label, "Diminuir"},
	{"barra_zoom_mais", Label, "Aumentar"},
	{"barra_destacar", Label, "Destacar"},
	{"barra_sublinhar", Label, "Sublinhar"},
	{"barra_nota", Label, "Nota"},
}

// genericos são os rótulos que o AC9.5 proíbe em botão. WHY: rótulo genérico obriga a
// pessoa a reler a pergunta para saber o que o clique faz; um verbo diz a ação.
var genericos = []string{"OK", "Sim", "Não", "Yes", "No"}

// validateUITexts reprova defeitos de microcopy: texto vazio, ID repetido e botão com
// rótulo genérico. A comparação de rótulo ignora caixa e espaços das pontas, senão
// " yes " passaria como se fosse outro rótulo.
func validateUITexts(ts []UIText) error {
	ids := make(map[string]bool, len(ts))
	for _, u := range ts {
		if strings.TrimSpace(u.Text) == "" {
			return fmt.Errorf("texto %s vazio", u.ID)
		}
		if ids[u.ID] {
			return fmt.Errorf("ID %s repetido", u.ID)
		}
		ids[u.ID] = true
		if u.Kind != Button {
			continue
		}
		t := strings.TrimSpace(u.Text)
		for _, g := range genericos {
			if strings.EqualFold(t, g) {
				return fmt.Errorf("botão %s usa rótulo genérico %q (AC9.5): use um verbo", u.ID, g)
			}
		}
	}
	return nil
}
