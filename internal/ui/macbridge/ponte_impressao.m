// Impressão por raster (ADR 0008). O cgo compila este arquivo junto com os outros da ponte.
// WHY um .m separado: a impressão tem uma NSView própria e um NSPrintOperation; misturar no
// ponte_darwin.m deixaria o arquivo de menu e drop com duas responsabilidades.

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
// Os tamanhos vêm do Go já validados (tamanhoValido) e são guardados num NSArray de NSValue.
@interface GioImpressaoView : NSView
@property (nonatomic) NSInteger total;
@property (nonatomic, strong) NSArray<NSValue *> *tamanhos;
@end

@implementation GioImpressaoView

// knowsPageRange informa o intervalo 1..N ao painel. WHY 1-based: é a convenção do NSPrintOperation,
// e o Go também usa páginas 1-based (ADR 0005), então o índice passa sem conversão.
- (BOOL)knowsPageRange:(NSRangePointer)range {
	range->location = 1;
	range->length = self.total;
	return self.total > 0;
}

// rectForPage devolve o retângulo da página em pontos. WHY o tamanho vem do PDF e não de um A4
// fixo: uma página maior que o papel sai reduzida pela paginação ajustada (ver ponte_imprime), e
// uma menor não é esticada. Índice fora do intervalo devolve retângulo vazio: a view não desenha.
- (NSRect)rectForPage:(NSInteger)page {
	if (page < 1 || page > self.total) {
		return NSZeroRect;
	}
	NSSize s = [self.tamanhos[page - 1] sizeValue];
	return NSMakeRect(0, 0, s.width, s.height);
}

// drawRect pede ao Go o raster da página que o painel está imprimindo e o desenha no retângulo da
// página. WHY currentPage e não o dirty rect: o NSPrintOperation pode chamar drawRect várias vezes
// por página (prévia, faixas), e só o número da página diz qual raster pedir.
// WHY o Go é chamado daqui: a página só existe quando o motor a rasteriza, e o motor roda na
// goroutine do render; esta chamada espera essa resposta, o que é aceito porque a impressão é
// modal e a main thread já está parada no painel.
- (void)drawRect:(NSRect)dirty {
	(void)dirty;
	NSInteger pagina = [[NSPrintOperation currentOperation] currentPage];
	int w = 0;
	int h = 0;
	// WHY não confiar em w e h que o Go devolve sem checar: se o Go mandar zero ou negativo, a aritmética
	// de bytes abaixo estoura. Checamos aqui também, não só no Go.
	unsigned char *px = gioPrintaPagina((int)pagina, &w, &h);
	if (px == NULL) {
		// Fora do intervalo, sessão encerrada ou falha de render: a página sai em branco e o Go já
		// marcou a falha para avisar a pessoa depois do painel.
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
		// WHY bounds e não dirty: a imagem cobre a página inteira; o clip do painel corta o resto.
		CGContextDrawImage(ctx, [self bounds], img);
		CGImageRelease(img);
	}
}

@end

// ponte_imprime roda o NSPrintOperation com o painel nativo (intervalo, cópias, Salvar como PDF).
// Devolve 1 se o job rodou até o fim, 0 se a pessoa cancelou ou o sistema recusou, e -1 se a
// chamada nem chegou a rodar. Chamada síncrona: quem chama espera o painel fechar.
// WHY os tamanhos entram como double pareados (w, h) e são copiados para NSValue antes do dispatch:
// o bloco da main thread não guarda ponteiro do Go nem do C de quem chamou.
// WHY dispatch_sync: o NSPrintOperation só roda na main thread. A goroutine do Go espera o painel;
// nenhuma trava do Go está presa nesse instante (ver tentaImprimir), então o laço de quadros segue.
int ponte_imprime(const char *titulo, const double *tamanhos, int n) {
	if (n <= 0) {
		return -1;
	}
	NSString *t = [NSString stringWithUTF8String:titulo];
	NSMutableArray<NSValue *> *arr = [NSMutableArray arrayWithCapacity:(NSUInteger)n];
	for (int i = 0; i < n; i++) {
		[arr addObject:[NSValue valueWithSize:NSMakeSize(tamanhos[2 * i], tamanhos[2 * i + 1])]];
	}
	__block int resultado = -1;
	void (^roda)(void) = ^{
		GioImpressaoView *v = [[GioImpressaoView alloc] initWithFrame:NSZeroRect];
		v.total = n;
		v.tamanhos = arr;
		// WHY cópia do sharedPrintInfo: a impressora e as margens são as da pessoa; alterar a
		// instância compartilhada mudaria a impressão seguinte do app, e de outros apps.
		NSPrintInfo *info = [[NSPrintInfo sharedPrintInfo] copy];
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
		NSPrintOperation *op = [NSPrintOperation printOperationWithView:v printInfo:info];
		[op setJobTitle:t];
		// WHY painel visível: é o que dá intervalo de páginas, cópias e Salvar como PDF (AC8.7c).
		[op setShowsPrintPanel:YES];
		[op setShowsProgressPanel:YES];
		resultado = [op runOperation] ? 1 : 0;
	};
	if ([NSThread isMainThread]) {
		roda();
	} else {
		dispatch_sync(dispatch_get_main_queue(), roda);
	}
	return resultado;
}
