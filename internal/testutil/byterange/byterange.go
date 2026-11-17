// Package byterange confere, só com stdlib, uma assinatura PDF em três pontos: a cobertura do
// ByteRange, o prefixo original (gravação incremental) e o messageDigest do CMS. É teste de
// fixture (T007) e vai servir ao AC4.10, então não entra no binário do produto.
//
// Não verifica a assinatura criptográfica (RSA/ECDSA sobre os atributos assinados) nem a cadeia
// de confiança. Ele prova que os bytes cobertos são os que o assinante digeriu, que é o que o
// OpenLitePDF precisa garantir ao gravar de forma incremental.
package byterange

import (
	"bytes"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Sentinelas: quem chama distingue a causa com errors.Is, e o negativo do Makefile confere a
// mensagem que sai da CLI.
var (
	ErrCobertura = errors.New("cobertura do ByteRange")
	ErrPrefixo   = errors.New("prefixo original")
	ErrDigest    = errors.New("messageDigest do CMS")
	ErrCMS       = errors.New("CMS malformado")
)

// oidMessageDigest é 1.2.840.113549.1.9.4 (atributo messageDigest do PKCS#9).
var oidMessageDigest = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 4}

// Verificar roda as três checagens. original é a revisão antes da assinatura: se nil, a checagem
// de prefixo é pulada (o digest e a cobertura valem sozinhos). Retorna nil só se as três passam.
func Verificar(pdf, original []byte) error {
	// O ByteRange é [o1 l1 o2 l2]. Os dois trechos cobertos são [o1, o1+l1) e [o2, o2+l2).
	// Na prática o PDF cobre [0, l1) e [o2, fim), e o hole é [l1, o2) onde mora /Contents.
	r, err := lerByteRange(pdf)
	if err != nil {
		return err
	}
	if err := checarCobertura(pdf, r); err != nil {
		return err
	}
	if original != nil {
		if err := checarPrefixo(pdf, original, r); err != nil {
			return err
		}
	}
	return checarDigest(pdf, r)
}

// lerByteRange acha o único /ByteRange do arquivo e lê os quatro inteiros. Mais de uma assinatura
// falha de propósito: este verificador só conhece uma, e a segunda ficaria sem checagem.
func lerByteRange(pdf []byte) ([4]int, error) {
	var r [4]int
	marca := []byte("/ByteRange")
	if bytes.Count(pdf, marca) != 1 {
		return r, fmt.Errorf("esperava exatamente um /ByteRange, achei %d", bytes.Count(pdf, marca))
	}
	i := bytes.Index(pdf, marca)
	abre := bytes.IndexByte(pdf[i:], '[')
	fecha := bytes.IndexByte(pdf[i:], ']')
	if abre < 0 || fecha < abre {
		return r, errors.New("/ByteRange sem colchetes")
	}
	campos := strings.Fields(string(pdf[i+abre+1 : i+fecha]))
	if len(campos) != 4 {
		return r, fmt.Errorf("/ByteRange com %d campos, esperava 4", len(campos))
	}
	for k, c := range campos {
		n, err := strconv.Atoi(c)
		if err != nil || n < 0 {
			return r, fmt.Errorf("/ByteRange campo %d inválido: %q", k, c)
		}
		r[k] = n
	}
	return r, nil
}

// checarCobertura prova que o ByteRange cobre o arquivo inteiro menos o hole, e que o hole é
// exatamente o /Contents hexadecimal entre < e >. Truncar o arquivo quebra o "fim" da cobertura,
// porque o ByteRange continua apontando para o tamanho original.
func checarCobertura(pdf []byte, r [4]int) error {
	o1, l1, o2, l2 := r[0], r[1], r[2], r[3]
	if o1 != 0 {
		return fmt.Errorf("%w: primeiro trecho começa em %d, deveria começar em 0", ErrCobertura, o1)
	}
	// O hole tem de caber "<>" no mínimo; menos que isso nem é um /Contents.
	if l1 == 0 || o2-l1 < 2 {
		return fmt.Errorf("%w: hole inválido, [%d, %d)", ErrCobertura, l1, o2)
	}
	if o2+l2 != len(pdf) {
		return fmt.Errorf("%w: ByteRange vai até %d, arquivo tem %d bytes (truncado ou com lixo)", ErrCobertura, o2+l2, len(pdf))
	}
	// O hole precisa ser a string hex inteira, com os delimitadores. Se não for, a assinatura
	// estaria cobrindo ou deixando de cobrir bytes que não são o próprio /Contents.
	if pdf[l1] != '<' || pdf[o2-1] != '>' {
		return fmt.Errorf("%w: hole [%d, %d) não está entre < e >", ErrCobertura, l1, o2)
	}
	for _, c := range pdf[l1+1 : o2-1] {
		if !isHex(c) {
			return fmt.Errorf("%w: hole contém byte não hexadecimal 0x%02x", ErrCobertura, c)
		}
	}
	return nil
}

// checarPrefixo confere a gravação incremental: a revisão original tem de estar inteira dentro
// do trecho coberto e ser idêntica ao começo do arquivo. Sem isso, a assinatura poderia cobrir
// bytes que não eram a revisão que o usuário assinou.
func checarPrefixo(pdf, original []byte, r [4]int) error {
	if len(original) > r[1] {
		return fmt.Errorf("%w: a revisão original (%d bytes) passa do hole em %d", ErrPrefixo, len(original), r[1])
	}
	if !bytes.Equal(pdf[:len(original)], original) {
		return fmt.Errorf("%w: os primeiros %d bytes do arquivo diferem da revisão original", ErrPrefixo, len(original))
	}
	return nil
}

// checarDigest recalcula SHA-256 sobre os bytes cobertos e compara com o messageDigest do CMS
// que está dentro do hole. Um byte alterado no trecho coberto muda o digest e reprova aqui.
func checarDigest(pdf []byte, r [4]int) error {
	l1, o2 := r[1], r[2]
	// Os bytes do hole ficam de fora da conta: o próprio CMS está lá. Os de fora é que são
	// digeridos, na ordem do arquivo.
	cobertos := make([]byte, 0, l1+len(pdf)-o2)
	cobertos = append(cobertos, pdf[:l1]...)
	cobertos = append(cobertos, pdf[o2:]...)

	hexCMS := pdf[l1+1 : o2-1]
	cms, err := hex.DecodeString(string(hexCMS))
	if err != nil {
		return fmt.Errorf("%w: hex do /Contents: %v", ErrCMS, err)
	}
	esperado, err := messageDigestDoCMS(cms)
	if err != nil {
		return err
	}
	calculado := sha256.Sum256(cobertos)
	if !bytes.Equal(esperado, calculado[:]) {
		return fmt.Errorf("%w: CMS declara %x, bytes cobertos dão %x", ErrDigest, esperado, calculado[:])
	}
	return nil
}

// messageDigestDoCMS anda pela estrutura DER do CMS (ContentInfo > SignedData > SignerInfo >
// signedAttrs) e devolve o valor do atributo messageDigest. Cada passo lê um TLV e desce no
// conteúdo; o restante depois do TLV (padding de zeros do /Contents) é ignorado de propósito.
func messageDigestDoCMS(cms []byte) ([]byte, error) {
	// ContentInfo ::= SEQUENCE { contentType OID, content [0] EXPLICIT SignedData }
	ci, _, err := tlv(cms)
	if err != nil {
		return nil, err
	}
	partes, err := filhos(ci.Bytes)
	if err != nil || len(partes) < 2 {
		return nil, fmt.Errorf("%w: ContentInfo", ErrCMS)
	}
	// [0] EXPLICIT embrulha o SignedData: o SEQUENCE está dentro do TLV de contexto.
	sd, _, err := tlv(partes[1].Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: [0] do SignedData: %v", ErrCMS, err)
	}
	// SignedData ::= SEQUENCE { version, digestAlgorithms, encapContentInfo, [0] certificates?,
	// [1] crls?, signerInfos }. signerInfos é sempre o último elemento, então não precisa contar
	// os opcionais.
	campos, err := filhos(sd.Bytes)
	if err != nil || len(campos) < 4 {
		return nil, fmt.Errorf("%w: SignedData sem campos", ErrCMS)
	}
	signerInfos := campos[len(campos)-1]
	infos, err := filhos(signerInfos.Bytes)
	if err != nil || len(infos) == 0 {
		return nil, fmt.Errorf("%w: sem SignerInfo", ErrCMS)
	}
	// SignerInfo ::= SEQUENCE { version, sid, digestAlgorithm, signedAttrs [0] IMPLICIT?, ... }.
	// O índice 3 é o signedAttrs. O sid pode ser [0] (SKI), por isso não dá para achar a tag [0]
	// por varredura: ela aparece duas vezes em versões novas.
	si, err := filhos(infos[0].Bytes)
	if err != nil || len(si) < 4 {
		return nil, fmt.Errorf("%w: SignerInfo sem campos", ErrCMS)
	}
	attrs := si[3]
	if attrs.Class != asn1.ClassContextSpecific || attrs.Tag != 0 {
		return nil, fmt.Errorf("%w: SignerInfo sem signedAttrs (sem messageDigest)", ErrCMS)
	}
	lista, err := filhos(attrs.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: signedAttrs: %v", ErrCMS, err)
	}
	for _, a := range lista {
		// Attribute ::= SEQUENCE { attrType OID, attrValues SET OF ANY }
		par, err := filhos(a.Bytes)
		if err != nil || len(par) != 2 {
			return nil, fmt.Errorf("%w: Attribute", ErrCMS)
		}
		var tipo asn1.ObjectIdentifier
		if _, err := asn1.Unmarshal(par[0].FullBytes, &tipo); err != nil {
			return nil, fmt.Errorf("%w: OID do atributo: %v", ErrCMS, err)
		}
		if !tipo.Equal(oidMessageDigest) {
			continue
		}
		// attrValues é um SET com um OCTET STRING: o digest em si.
		valores, err := filhos(par[1].Bytes)
		if err != nil || len(valores) != 1 {
			return nil, fmt.Errorf("%w: messageDigest sem exatamente um valor", ErrCMS)
		}
		return valores[0].Bytes, nil
	}
	return nil, fmt.Errorf("%w: signedAttrs sem messageDigest", ErrCMS)
}

// tlv lê o primeiro TLV de b e devolve ele junto com o resto. Usa asn1.RawValue, que aceita
// qualquer tag/classe, então não precisa de struct por tipo de objeto.
func tlv(b []byte) (asn1.RawValue, []byte, error) {
	var rv asn1.RawValue
	resto, err := asn1.Unmarshal(b, &rv)
	if err != nil {
		return rv, nil, fmt.Errorf("%w: %v", ErrCMS, err)
	}
	return rv, resto, nil
}

// filhos lê todos os TLVs seguidos dentro de b.
func filhos(b []byte) ([]asn1.RawValue, error) {
	var out []asn1.RawValue
	for len(b) > 0 {
		rv, resto, err := tlv(b)
		if err != nil {
			return nil, err
		}
		out = append(out, rv)
		b = resto
	}
	return out, nil
}

func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}
