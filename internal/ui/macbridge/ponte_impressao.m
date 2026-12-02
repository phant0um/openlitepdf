// Impressão por raster (ADR 0008). O cgo compila este arquivo junto com os outros da ponte.
// WHY um .m separado: a impressão tem uma NSView própria e um NSPrintOperation; misturar no
// ponte_darwin.m deixaria o arquivo de menu e drop com duas responsabilidades.
// WHY MRC e não ARC: o projeto não passa -fobjc-arc (ponte_darwin.m depende de retain/release manual
// e de ponteiros C). Por isso cada alloc aqui tem o seu release explícito; sem ele, a view e a cópia
// do NSPrintInfo vazariam a cada impressão.

#import <Cocoa/Cocoa.h>
#include <stdlib.h>
#include "_cgo_export.h"

// gioLiberaPixels é chamado pelo CoreGraphics quando a última referência ao provider some. WHY aqui:
// o buffer foi copiado para memória C pelo Go (C.CBytes) e pertence a quem o criou; o CGImage só o
// empresta. Liberar no release do provider garante que o free aconteça depois do último desenho,
// mesmo que a CGImage falhe ao ser criada.
static void gioLiberaPixels(void *info, const void *data, size_t size) {
	(void)info;
	(void)size;
	free((void *)data);
}

// GioImpressaoView é a view que o NSPrintOperation pagina. WHY uma NSView e não PDFKit: o raster
// vem do motor PDFium em WASM (ADR 0008). Assim o PDF nunca é parseado por código nativo.
// Os retângulos vêm do Go já empilhados (apilhaPaginas) e validados; ficam num NSArray de NSValue.
@interface GioImpressaoView : NSView
@property (nonatomic) NSInteger total;
@property (nonatomic, retain) NSArray<NSValue *> *retangulos;
@end

@implementation GioImpressaoView

// dealloc solta o array que a view retém. WHY: sob MRC a propriedade retain não é solta sozinha
// quando a view morre; sem isto o array de retângulos vaza junto com a view.
- (void)dealloc {
	[_retangulos release];
	[super dealloc];
}

// knowsPageRange informa o intervalo 1..N ao painel. WHY 1-based: é a convenção do NSPrintOperation,
// e o Go também usa páginas 1-based (ADR 0005), então o índice passa sem conversão.
- (BOOL)knowsPageRange:(NSRangePointer)range {
	range->location = 1;
	range->length = self.total;
	return self.total > 0;
}

// rectForPage devolve o retângulo da página na folha, já com a origem da pilha. WHY o retângulo
// vem do Go e não é recalculado aqui: a geometria tem um único dono, o teste de Go, e a view só
// a consome. Índice fora do intervalo devolve retângulo vazio: a view não desenha.
- (NSRect)rectForPage:(NSInteger)page {
	if (page < 1 || page > self.total) {
		return NSZeroRect;
	}
	return [self.retangulos[page - 1] rectValue];
}

// drawRect pede ao Go o raster da página que o painel está imprimindo e o desenha no retângulo DA
// PÁGINA, não no bounds da view. WHY o retângulo da página: com a pilha, a view inteira tem o
// tamanho de todas as páginas; desenhar no bounds espalharia a página 1 sobre o espaço das outras.
// WHY currentPage e não o dirty rect: o NSPrintOperation pode chamar drawRect várias vezes por
// página (prévia, faixas), e só o número da página diz qual raster pedir.
// WHY o Go é chamado daqui: a página só existe quando o motor a rasteriza, e o motor roda na
// goroutine do render; esta chamada espera essa resposta, o que é aceito porque a impressão é
// modal e a main thread já está parada no painel.
// WHY @autoreleasepool: drawRect pode rodar várias vezes por página; sem pool, os objetos
// autoreleased do desenho (CGImage e o contexto) só saem no fim do ciclo da main thread.
- (void)drawRect:(NSRect)dirty {
	(void)dirty;
	@autoreleasepool {
		NSInteger pagina = [[NSPrintOperation currentOperation] currentPage];
		int w = 0;
		int h = 0;
		// WHY não confiar em w e h que o Go devolve sem checar: se o Go mandar zero ou negativo, a
		// aritmética de bytes abaixo estoura. Checamos aqui também, não só no Go.
		unsigned char *px = gioPrintaPagina((int)pagina, &w, &h);
		if (px == NULL) {
			// Fora do intervalo, sessão encerrada ou falha de render: a página sai em branco e o Go
			// já marcou a falha para avisar a pessoa depois do painel.
			return;
		}
		if (w <= 0 || h <= 0) {
			free(px);
			return;
		}
		CGColorSpaceRef cs = CGColorSpaceCreateDeviceRGB();
		// WHY kCGImageAlphaPremultipliedLast: o PDFium devolve RGBA com alfa no último byte; a página
		// é opaca (fundo branco do render), então o modo premultiplicado não muda a cor.
		CGDataProviderRef prov = CGDataProviderCreateWithData(NULL, px, (size_t)w * (size_t)h * 4, gioLiberaPixels);
		CGImageRef img = CGImageCreate((size_t)w, (size_t)h, 8, 32, (size_t)w * 4, cs,
		                               kCGBitmapByteOrderDefault | kCGImageAlphaPremultipliedLast,
		                               prov, NULL, false, kCGRenderingIntentDefault);
		CGDataProviderRelease(prov);
		CGColorSpaceRelease(cs);
		if (img != NULL) {
			CGContextRef ctx = [[NSGraphicsContext currentContext] CGContext];
			// WHY o retângulo da página: é ali que a página vive dentro da folha empilhada. O clip do
			// painel corta o que sobra; a imagem não se espalha pelas outras páginas.
			CGContextDrawImage(ctx, [self rectForPage:pagina], img);
			CGImageRelease(img);
		}
	}
}

@end

// ponte_imprime roda o NSPrintOperation com o painel nativo (intervalo, cópias, Salvar como PDF).
// Devolve 1 se o job rodou até o fim, 0 se a pessoa cancelou ou o sistema recusou, e -1 se a
// chamada nem chegou a rodar. Chamada síncrona: quem chama espera o painel fechar.
// retangulos traz 4 doubles por página (x, y, w, h) já empilhados pelo Go; larg e alt são o tamanho
// da folha que os contém. WHY a folha vem do Go: a view precisa do frame inteiro antes do painel
// paginar, e a conta fica num único lugar, testada.
// WHY os retângulos entram como doubles e são copiados para NSValue antes do dispatch: o bloco da
// main thread não guarda ponteiro do Go nem do C de quem chamou.
// WHY dispatch_sync: o NSPrintOperation só roda na main thread. A goroutine do Go espera o painel;
// nenhuma trava do Go está presa nesse instante (ver tentaImprimir), então o laço de quadros segue.
int ponte_imprime(const char *titulo, const double *retangulos, int n, double larg, double alt) {
	@autoreleasepool {
		// WHY checar larg e alt: um frame zero ou NaN é exatamente o caso que deixava as páginas em
		// branco; recusar aqui faz a falha aparecer como -1 e não como folha vazia.
		if (n <= 0 || retangulos == NULL || !(larg > 0) || !(alt > 0)) {
			return -1;
		}
		// WHY nil-check: stringWithUTF8String devolve nil para bytes UTF-8 inválidos. Um título nil
		// sem fallback derrubaria o job; o título vazio só some do cabeçalho do painel.
		NSString *t = titulo ? [NSString stringWithUTF8String:titulo] : nil;
		if (t == nil) {
			t = @"";
		}
		NSMutableArray<NSValue *> *arr = [NSMutableArray arrayWithCapacity:(NSUInteger)n];
		for (int i = 0; i < n; i++) {
			NSRect r = NSMakeRect(retangulos[4 * i], retangulos[4 * i + 1], retangulos[4 * i + 2], retangulos[4 * i + 3]);
			[arr addObject:[NSValue valueWithRect:r]];
		}
		__block int resultado = -1;
		void (^roda)(void) = ^{
			@autoreleasepool {
				// WHY o frame vem da folha empilhada e não de zero: com NSZeroRect o AppKit pode recortar
				// todas as páginas e o painel mostrar folhas em branco; a falha era silenciosa.
				GioImpressaoView *v = [[GioImpressaoView alloc] initWithFrame:NSMakeRect(0, 0, larg, alt)];
				v.total = n;
				v.retangulos = arr;
				// WHY cópia do sharedPrintInfo: a impressora e as margens são as da pessoa; alterar a
				// instância compartilhada mudaria a impressão seguinte do app, e de outros apps.
				NSPrintInfo *info = [[[NSPrintInfo sharedPrintInfo] copy] autorelease];
				// WHY ajustar ao papel: uma página maior que o papel sairia cortada sem isso. O ajuste só
				// reduz; página menor sai no tamanho real.
				// WHY o pragma: NSFitPagination está marcado como depreciado desde o macOS 11, mas o
				// NSPrintInfo não tem substituto direto para "ajustar ao papel". O aviso não muda o
				// comportamento e a API segue funcionando; silenciá-lo aqui deixa o log do build limpo.
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
				[info setHorizontalPagination:NSFitPagination];
				[info setVerticalPagination:NSFitPagination];
#pragma clang diagnostic pop
				// WHY autorelease: printOperationWithView devolve o op já autoreleased e ele retém a view;
				// soltar a nossa referência depois de criar o op é seguro e não deixa a view vazar.
				NSPrintOperation *op = [NSPrintOperation printOperationWithView:v printInfo:info];
				[v release];
				[op setJobTitle:t];
				// WHY painel visível: é o que dá intervalo de páginas, cópias e Salvar como PDF (AC8.7c).
				[op setShowsPrintPanel:YES];
				[op setShowsProgressPanel:YES];
				resultado = [op runOperation] ? 1 : 0;
			}
		};
		if ([NSThread isMainThread]) {
			roda();
		} else {
			dispatch_sync(dispatch_get_main_queue(), roda);
		}
		return resultado;
	}
}
