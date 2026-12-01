// Implementação AppKit da ponte. O cgo compila este arquivo junto com ponte_darwin.go.
// WHY um .m separado: o AppKit é Objective-C; o Go só enxerga C, então as funções abaixo são
// a fronteira. Tudo que mexe na janela ou no menu roda na main thread.

#import <Cocoa/Cocoa.h>
#import <objc/runtime.h>
#include <stdlib.h>
#include "_cgo_export.h"

// WHY static: o menu é estado único do processo. Só é tocado na main queue, em série, então
// não precisa de lock: a fila já ordena as chamadas na mesma ordem em que o Go as fez.
static NSMenu *gioMenuRaiz;
static NSMenu *gioMenuAtual;
static id gioAlvo;

// WHY dispatch: o AppKit não é thread-safe. Se a chamada veio de uma goroutine, o bloco vai
// para a main queue (FIFO, então a ordem do Go se mantém). Se já estamos na main thread,
// roda na hora: enfileirar aqui deixaria um teste síncrono lendo o valor antes da escrita.
static void gioNaMain(void (^bloco)(void)) {
	if ([NSThread isMainThread]) {
		bloco();
		return;
	}
	dispatch_async(dispatch_get_main_queue(), bloco);
}

// Alvo único dos itens de ação. WHY um alvo só: o NSMenuItem guarda o Action do domínio em
// representedObject, então não é preciso uma classe por item.
@interface GioPonteAlvo : NSObject
- (void)disparaAcao:(NSMenuItem *)item;
@end

@implementation GioPonteAlvo
- (void)disparaAcao:(NSMenuItem *)item {
	gioPonteAcao([[item representedObject] intValue]);
}
@end

// gioDragEntra diz ao AppKit que a janela aceita arrastar arquivo. Só anuncia a intenção:
// quem valida se é PDF é o Go (EscolhePDF), para a regra morar num lugar só.
static NSDragOperation gioDragEntra(id self, SEL _cmd, id<NSDraggingInfo> info) {
	NSDictionary *opts = @{NSPasteboardURLReadingFileURLsOnlyKey : @YES};
	BOOL temArquivo = [[info draggingPasteboard] canReadObjectForClasses:@[ [NSURL class] ] options:opts];
	return temArquivo ? NSDragOperationCopy : NSDragOperationNone;
}

// gioDragSolta entrega todos os caminhos de arquivo ao Go. Dono da memória: o array de
// ponteiros é nosso (calloc, liberado aqui). As strings não: UTF8String aponta para o
// NSString, que o pool de autorelease da chamada mantém vivo até o retorno; o Go copia com
// C.GoString antes de voltar, então nada vaza nem é liberado do lado errado.
static BOOL gioDragSolta(id self, SEL _cmd, id<NSDraggingInfo> info) {
	NSDictionary *opts = @{NSPasteboardURLReadingFileURLsOnlyKey : @YES};
	NSArray<NSURL *> *urls = [[info draggingPasteboard] readObjectsForClasses:@[ [NSURL class] ] options:opts];
	NSUInteger n = [urls count];
	NSMutableArray<NSString *> *caminhos = [NSMutableArray arrayWithCapacity:n];
	char **arr = calloc(n > 0 ? n : 1, sizeof(char *));
	for (NSUInteger i = 0; i < n; i++) {
		[caminhos addObject:[[urls objectAtIndex:i] path]];
		arr[i] = (char *)[[caminhos objectAtIndex:i] UTF8String];
	}
	gioPonteArquivos(arr, (int)n);
	free(arr);
	return YES;
}

// ponte_drop_registra habilita o drop na view do Gio sem trocar nenhum método existente.
// WHY class_addMethod e não swizzle: o GioView não implementa nenhum seletor de arrasto
// (conferido em os_macos.m), então acrescentar método é só somar. Swizzle trocaria uma
// implementação que o Gio usa, e a janela quebraria em silêncio se o Gio mudasse.
// WHY no nível da classe: há uma janela só; registrar por instância daria o mesmo resultado.
void ponte_drop_registra(uintptr_t view) {
	NSView *v = (NSView *)(void *)view;
	gioNaMain(^{
		Class cls = object_getClass(v);
		class_addMethod(cls, @selector(draggingEntered:), (IMP)gioDragEntra, "Q@:@");
		class_addMethod(cls, @selector(draggingUpdated:), (IMP)gioDragEntra, "Q@:@");
		class_addMethod(cls, @selector(performDragOperation:), (IMP)gioDragSolta, "B@:@");
		[v registerForDraggedTypes:@[ NSPasteboardTypeFileURL ]];
	});
}

// ponte_menu_comeca cria a raiz nova. WHY raiz nova: o Gio já põe um menu mínimo no launch
// (os_macos.m:444-458); a nossa substitui por inteiro, e o Go repõe Ocultar e Sair.
void ponte_menu_comeca(void) {
	gioNaMain(^{
		gioMenuRaiz = [[NSMenu alloc] init];
		gioAlvo = [[GioPonteAlvo alloc] init];
	});
}

// ponte_menu_titulo abre um menu da barra. WHY sem release: a barra mantém o menu vivo pelo
// tempo do app; liberar aqui deixaria um menu sem dono.
void ponte_menu_titulo(const char *titulo) {
	NSString *t = [NSString stringWithUTF8String:titulo];
	gioNaMain(^{
		NSMenuItem *topo = [[NSMenuItem alloc] initWithTitle:t action:nil keyEquivalent:@""];
		gioMenuAtual = [[NSMenu alloc] initWithTitle:t];
		[topo setSubmenu:gioMenuAtual];
		[gioMenuRaiz addItem:topo];
	});
}

// ponte_menu_item adiciona um item ao menu aberto. Ação do domínio (acao > 0) vai para o
// alvo do Go; item do sistema (acao == 0) usa o seletor do AppKit pela cadeia de respondedores.
void ponte_menu_item(const char *titulo, const char *atalho, int mods, int acao, const char *sel) {
	NSString *t = [NSString stringWithUTF8String:titulo];
	NSString *k = [NSString stringWithUTF8String:atalho];
	NSString *s = [NSString stringWithUTF8String:sel];
	gioNaMain(^{
		SEL acaoSel = acao ? @selector(disparaAcao:) : NSSelectorFromString(s);
		NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:t action:acaoSel keyEquivalent:k];
		[item setKeyEquivalentModifierMask:(NSEventModifierFlags)mods];
		if (acao) {
			[item setTarget:gioAlvo];
			[item setRepresentedObject:@(acao)];
		}
		[gioMenuAtual addItem:item];
	});
}

// ponte_menu_termina instala a raiz como barra do app. Só aqui o menu aparece na tela.
void ponte_menu_termina(void) {
	gioNaMain(^{
		[NSApp setMainMenu:gioMenuRaiz];
	});
}

// ponte_janela_edita põe ou tira a bolinha de não salvo no título da janela da view.
// WHY o setDocumentEdited: é o indicador nativo do macOS; o app não desenha um próprio.
void ponte_janela_edita(uintptr_t view, int editado) {
	NSView *v = (NSView *)(void *)view;
	gioNaMain(^{
		[[v window] setDocumentEdited:(editado != 0)];
	});
}

// ponte_pergunta mostra um NSAlert com a mensagem e até três botões, e devolve o índice do botão
// escolhido (0 é o primeiro), ou -1 se o alerta não rodou. Chamada síncrona: quem chama espera a
// escolha, então o Go pode decidir o próximo passo logo depois.
// WHY runModal e não sheet: a pergunta bloqueia uma decisão de salvar ou fechar, e um sheet
// exigiria a view e um retorno assíncrono que o fluxo de fechar não tem como esperar.
// WHY dispatch_sync: o NSAlert só pode rodar na main thread; a chamada vem da goroutine do Go.
long ponte_pergunta(const char *texto, const char *b1, const char *b2, const char *b3) {
	NSString *t = [NSString stringWithUTF8String:texto];
	NSString *s1 = b1 ? [NSString stringWithUTF8String:b1] : nil;
	NSString *s2 = b2 ? [NSString stringWithUTF8String:b2] : nil;
	NSString *s3 = b3 ? [NSString stringWithUTF8String:b3] : nil;
	__block NSModalResponse resposta = -1;
	void (^mostra)(void) = ^{
		NSAlert *alerta = [[NSAlert alloc] init];
		[alerta setMessageText:t];
		if (s1) [alerta addButtonWithTitle:s1];
		if (s2) [alerta addButtonWithTitle:s2];
		if (s3) [alerta addButtonWithTitle:s3];
		resposta = [alerta runModal];
	};
	if ([NSThread isMainThread]) {
		mostra();
	} else {
		dispatch_sync(dispatch_get_main_queue(), mostra);
	}
	// WHY 1000: NSAlertFirstButtonReturn é 1000 e os seguintes sobem de um em um. Qualquer outro
	// valor (alerta fechado por código) vira -1, para o Go tratar como "sem resposta".
	if (resposta < NSAlertFirstButtonReturn || resposta > NSAlertFirstButtonReturn + 2) {
		return -1;
	}
	return resposta - NSAlertFirstButtonReturn;
}

// Helpers de teste: criam a janela e leem o estado de volta. Ficam no .m porque o cgo não
// filtra .m por tag de build; são inertes em produção (nada os chama fora do teste).
uintptr_t ponte_teste_janela(void) {
	[NSApplication sharedApplication];
	NSWindow *w = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 100, 100)
	                                          styleMask:NSWindowStyleMaskTitled
	                                            backing:NSBackingStoreBuffered
	                                              defer:NO];
	NSView *v = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 100, 100)];
	[w setContentView:v];
	return (uintptr_t)v;
}

int ponte_teste_editado(uintptr_t view) {
	return [[(NSView *)(void *)view window] isDocumentEdited] ? 1 : 0;
}
