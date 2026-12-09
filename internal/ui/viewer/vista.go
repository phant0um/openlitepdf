package viewer

// DeslocamentoParaVer diz o novo topo da vista para que o trecho [topo, base] apareça (AC15.4).
// Todos os valores estão no mesmo referencial, em dp do documento. Se o trecho já cabe na vista, o
// deslocamento não muda. Senão, o trecho vai para o meio da vista.
// WHY centralizar e não encostar na borda: encostar põe a ocorrência colada no topo ou no fundo, e a
// pessoa não vê o que vem antes e depois dela. Centralizado, sobra contexto dos dois lados.
// WHY não mexer quando já visível: a regra do AC15.4 é que a vista não se move à toa. Sem isto,
// Próxima numa ocorrência na mesma página rolaria a vista a cada toque.
func DeslocamentoParaVer(rolagem, altura, topo, base float64) float64 {
	if altura <= 0 {
		// Vista sem altura (documento ainda não medido): não há o que calcular, fica como está.
		return rolagem
	}
	if topo >= rolagem && base <= rolagem+altura {
		return rolagem
	}
	return (topo+base)/2 - altura/2
}

// RolagemParaTrecho aplica DeslocamentoParaVer à página n. y0 e y1 vêm medidos do topo da página em
// dp, como devolve o desenho da busca. O resultado passa pelo mesmo limite do documento, para que a
// rolagem nunca saia do intervalo, mesmo com um trecho perto da borda.
func (m *Modelo) RolagemParaTrecho(n int, y0, y1 float64) float64 {
	topo := m.Topo(n)
	return m.limitaRolagem(DeslocamentoParaVer(m.rolagem, m.viewport, topo+y0, topo+y1))
}
