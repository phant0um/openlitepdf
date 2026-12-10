// Implementação AppKit da ponte. O cgo compila este arquivo junto com ponte_darwin.go.
// WHY um .m separado: o AppKit é Objective-C; o Go só enxerga C, então as funções abaixo são
// a fronteira. Tudo que mexe na janela ou no menu roda na main thread.
// WHY MRC: o projeto compila sem ARC (cgo, sem -fobjc-arc). Por isso cada alloc tem um release
// explícito ou um motivo escrito para não ter, e cada função chamada pelo Go abre o próprio
// @autoreleasepool: a goroutine do Go não tem pool, e o autorelease cairia num pool nunca drenado.

#import <Cocoa/Cocoa.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import <objc/runtime.h>
#include <stdlib.h>
#include <string.h>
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

// gioTexto converte C em NSString sem devolver nil. WHY: stringWithUTF8String devolve nil para
// NULL e para UTF-8 inválido, e um nil passado a setTitle:/addItem: derruba a chamada no meio do
// menu. Texto vazio é o fallback: o item aparece sem nome em vez de sumir a janela inteira.
static NSString *gioTexto(const char *c) {
	if (c == NULL) {
		return @"";
	}
	NSString *s = [NSString stringWithUTF8String:c];
	return s != nil ? s : @"";
}

// Alvo único dos itens de ação. WHY um alvo só: o NSMenuItem guarda o Action do domínio em
// representedObject, então não é preciso uma classe por item.
@interface GioPonteAlvo : NSObject
- (void)disparaAcao:(NSMenuItem *)item;
- (void)pedeSair:(id)sender;
@end

@implementation GioPonteAlvo
- (void)disparaAcao:(NSMenuItem *)item {
	gioPonteAcao([[item representedObject] intValue]);
}
// pedeSair é o Cmd+Q. WHY não terminate: direto: o delegate do NSApplication é o do Gio e não
// implementa applicationShouldTerminate:, então terminate: sairia sem perguntar e as anotações
// pendentes se perderiam (AC8.4). O Go pergunta e, se puder sair, chama ponte_sai.
- (void)pedeSair:(id)sender {
	gioPonteSair();
}
// validateMenuItem: é o protocolo do AppKit para acender ou apagar um item. HOW: o AppKit chama
// isto no alvo antes de mostrar o menu e antes de aceitar o atalho; NO deixa o item cinza e
// também bloqueia o atalho. Só os itens de ação perguntam ao Go; pedeSair fica sempre ativo.
- (BOOL)validateMenuItem:(NSMenuItem *)item {
	if ([item action] != @selector(disparaAcao:)) {
		return YES;
	}
	return gioPonteHabilitada([[item representedObject] intValue]) != 0;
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

// gioPinca recebe a pinça do trackpad (magnifyWithEvent:) e repassa a variação ao Go. HOW: o AppKit
// manda um evento por passo do gesto, com magnification = variação relativa desde o passo anterior
// (0.02 = 2% maior). Só o número atravessa: a regra de zoom é do Go.
static void gioPinca(id self, SEL _cmd, NSEvent *ev) {
	gioPontePinca([ev magnification]);
}

// ponte_pinca_registra liga a pinça do trackpad na view do Gio. WHY class_addMethod, como no drop:
// o GioView não implementa magnifyWithEvent: (conferido em os_macos.m do Gio v0.10.3), então o
// evento subia pela cadeia de responders e se perdia. Somar o método não troca nada que o Gio usa.
void ponte_pinca_registra(uintptr_t view) {
	@autoreleasepool {
		NSView *v = (NSView *)(void *)view;
		gioNaMain(^{
			class_addMethod(object_getClass(v), @selector(magnifyWithEvent:), (IMP)gioPinca, "v@:@");
		});
	}
}

// ponte_drop_registra habilita o drop na view do Gio sem trocar nenhum método existente.
// WHY class_addMethod e não swizzle: o GioView não implementa nenhum seletor de arrasto
// (conferido em os_macos.m), então acrescentar método é só somar. Swizzle trocaria uma
// implementação que o Gio usa, e a janela quebraria em silêncio se o Gio mudasse.
// WHY no nível da classe: há uma janela só; registrar por instância daria o mesmo resultado.
void ponte_drop_registra(uintptr_t view) {
	@autoreleasepool {
		NSView *v = (NSView *)(void *)view;
		gioNaMain(^{
			Class cls = object_getClass(v);
			class_addMethod(cls, @selector(draggingEntered:), (IMP)gioDragEntra, "Q@:@");
			class_addMethod(cls, @selector(draggingUpdated:), (IMP)gioDragEntra, "Q@:@");
			class_addMethod(cls, @selector(performDragOperation:), (IMP)gioDragSolta, "B@:@");
			[v registerForDraggedTypes:@[ NSPasteboardTypeFileURL ]];
		});
	}
}

// ponte_menu_comeca cria a raiz nova. WHY raiz nova: o Gio já põe um menu mínimo no launch
// (os_macos.m:444-458); a nossa substitui por inteiro, e o Go repõe Ocultar e Sair.
// WHY sem release em gioMenuRaiz e gioAlvo: são singletons do processo. A barra do app e os
// itens de ação os retêm pelo tempo de vida do app, e o ponteiro estático precisa continuar
// válido para ponte_menu_item e ponte_menu_termina.
void ponte_menu_comeca(void) {
	@autoreleasepool {
		gioNaMain(^{
			gioMenuRaiz = [[NSMenu alloc] init];
			gioAlvo = [[GioPonteAlvo alloc] init];
		});
	}
}

// ponte_menu_titulo abre um menu da barra. WHY os releases: addItem e setSubmenu retêm o que
// recebem, então o +1 do alloc é nosso e sai aqui. Sem o release, o topo e o submenu vazariam
// a cada título. gioMenuAtual continua válido porque o topo o retém, e o topo fica na raiz.
void ponte_menu_titulo(const char *titulo) {
	@autoreleasepool {
		NSString *t = gioTexto(titulo);
		gioNaMain(^{
			NSMenuItem *topo = [[NSMenuItem alloc] initWithTitle:t action:nil keyEquivalent:@""];
			gioMenuAtual = [[NSMenu alloc] initWithTitle:t];
			[topo setSubmenu:gioMenuAtual];
			[gioMenuRaiz addItem:topo];
			[gioMenuAtual release];
			[topo release];
		});
	}
}

// ponte_menu_item adiciona um item ao menu aberto. Ação do domínio (acao > 0) vai para o
// alvo do Go; item do sistema (acao == 0) usa o seletor do AppKit pela cadeia de respondedores.
// WHY release do item: addItem retém o item; o +1 do alloc é nosso e sai depois do addItem.
void ponte_menu_item(const char *titulo, const char *atalho, int mods, int acao, const char *sel) {
	@autoreleasepool {
		NSString *t = gioTexto(titulo);
		NSString *k = gioTexto(atalho);
		NSString *s = gioTexto(sel);
		gioNaMain(^{
			SEL acaoSel = acao ? @selector(disparaAcao:) : NSSelectorFromString(s);
			NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:t action:acaoSel keyEquivalent:k];
			[item setKeyEquivalentModifierMask:(NSEventModifierFlags)mods];
			// pedeSair: só o nosso alvo responde; pela cadeia de respondedores o item ficaria cinza.
			if (acaoSel == @selector(pedeSair:)) {
				[item setTarget:gioAlvo];
			}
			if (acao) {
				[item setTarget:gioAlvo];
				[item setRepresentedObject:@(acao)];
			}
			[gioMenuAtual addItem:item];
			[item release];
		});
	}
}

// ponte_menu_termina instala a raiz como barra do app. Só aqui o menu aparece na tela.
void ponte_menu_termina(void) {
	@autoreleasepool {
		gioNaMain(^{
			[NSApp setMainMenu:gioMenuRaiz];
		});
	}
}

// ponte_janela_edita põe ou tira a bolinha de não salvo no título da janela da view.
// WHY o setDocumentEdited: é o indicador nativo do macOS; o app não desenha um próprio.
void ponte_janela_edita(uintptr_t view, int editado) {
	@autoreleasepool {
		NSView *v = (NSView *)(void *)view;
		gioNaMain(^{
			[[v window] setDocumentEdited:(editado != 0)];
		});
	}
}

// ponte_pergunta mostra um NSAlert com a mensagem e até três botões, e devolve o índice do botão
// escolhido (0 é o primeiro), ou -1 se o alerta não rodou. Chamada síncrona: quem chama espera a
// escolha, então o Go pode decidir o próximo passo logo depois.
// WHY runModal e não sheet: a pergunta bloqueia uma decisão de salvar ou fechar, e um sheet
// exigiria a view e um retorno assíncrono que o fluxo de fechar não tem como esperar.
// WHY dispatch_sync: o NSAlert só pode rodar na main thread; a chamada vem da goroutine do Go.
// WHY release do alerta: alloc sem release vazava um NSAlert a cada pergunta; o runModal não
// devolve posse, então o alerta é nosso do alloc ao fim do bloco.
long ponte_pergunta(const char *texto, const char *b1, const char *b2, const char *b3) {
	long saida = -1;
	@autoreleasepool {
		NSString *t = gioTexto(texto);
		NSString *s1 = b1 ? gioTexto(b1) : nil;
		NSString *s2 = b2 ? gioTexto(b2) : nil;
		NSString *s3 = b3 ? gioTexto(b3) : nil;
		__block NSModalResponse resposta = -1;
		void (^mostra)(void) = ^{
			NSAlert *alerta = [[NSAlert alloc] init];
			[alerta setMessageText:t];
			if (s1) [alerta addButtonWithTitle:s1];
			if (s2) [alerta addButtonWithTitle:s2];
			if (s3) [alerta addButtonWithTitle:s3];
			resposta = [alerta runModal];
			[alerta release];
		};
		if ([NSThread isMainThread]) {
			mostra();
		} else {
			dispatch_sync(dispatch_get_main_queue(), mostra);
		}
		// WHY 1000: NSAlertFirstButtonReturn é 1000 e os seguintes sobem de um em um. Qualquer outro
		// valor (alerta fechado por código) vira -1, para o Go tratar como "sem resposta".
		if (resposta >= NSAlertFirstButtonReturn && resposta <= NSAlertFirstButtonReturn + 2) {
			saida = resposta - NSAlertFirstButtonReturn;
		}
	}
	return saida;
}

// Alvo do botão vermelho depois da interceptação. WHY classe própria e não o GioAppDelegate: o
// delegate da janela é do Gio e o Gio o usa para o ciclo de vida; trocá-lo quebraria o app. Um
// alvo solto só recebe o clique do botão e repassa ao Go.
@interface GioFechaAlvo : NSObject
- (void)pedeFechar:(id)sender;
@end

@implementation GioFechaAlvo
- (void)pedeFechar:(id)sender {
	gioPonteFecha();
}
@end

static GioFechaAlvo *gioFechaAlvoUnico;

// ponte_fecha_intercepta troca o alvo do botão vermelho pelo nosso. WHY: sem isso o botão chama
// performClose:, que o Gio trata pelo delegate dele, e o app fecharia sem perguntar. Com o alvo
// nosso, o clique vira um pedido ao Go, que decide (pergunta ou fecha) e chama ponte_fecha_janela.
// WHY alvo estático: há uma janela só, e o alvo precisa viver enquanto o botão existir.
void ponte_fecha_intercepta(uintptr_t view) {
	@autoreleasepool {
		NSView *v = (NSView *)(void *)view;
		gioNaMain(^{
			NSButton *botao = [[v window] standardWindowButton:NSWindowCloseButton];
			if (botao == nil) {
				return;
			}
			if (gioFechaAlvoUnico == nil) {
				gioFechaAlvoUnico = [[GioFechaAlvo alloc] init];
			}
			[botao setTarget:gioFechaAlvoUnico];
			[botao setAction:@selector(pedeFechar:)];
		});
	}
}

// ponte_sai encerra o app depois que o Go decidiu que pode (sem pendência, salvo ou descartado).
void ponte_sai(void) {
	@autoreleasepool {
		gioNaMain(^{
			[NSApp terminate:nil];
		});
	}
}

// ponte_abre_url abre a URL no app padrão do esquema. WHY NSWorkspace e não NSTask/open: o
// NSWorkspace é a API do próprio AppKit para isso, respeita o navegador escolhido pela pessoa e
// não passa a URL por um shell. WHY o NSURL é montado aqui, na thread do Go, e não no bloco: a
// validação precisa devolver falha ao chamador, e o bloco roda depois, de forma assíncrona.
// URLWithString não exige a main thread, então montar antes é seguro. Devolve 1 se abriu o
// caminho, 0 se a string não é uma URL válida (nil), para o Go não contar sucesso à toa.
int ponte_abre_url(const char *url) {
	int ok = 0;
	@autoreleasepool {
		NSString *s = gioTexto(url);
		NSURL *u = [NSURL URLWithString:s];
		if (u != nil) {
			ok = 1;
			gioNaMain(^{
				[[NSWorkspace sharedWorkspace] openURL:u];
			});
		}
	}
	return ok;
}

// ponte_fecha_janela fecha a janela de verdade. WHY [window close] e não performClose: o botão
// vermelho já foi trocado para nosso alvo, e performClose passaria pelo botão de novo, abrindo a
// pergunta outra vez num laço. close fecha sem essa volta.
void ponte_fecha_janela(uintptr_t view) {
	@autoreleasepool {
		NSView *v = (NSView *)(void *)view;
		gioNaMain(^{
			[[v window] close];
		});
	}
}

// ponte_pede_texto mostra um NSAlert com um campo de texto e devolve o texto digitado, em uma
// cópia que o Go libera, ou NULL quando o usuário cancelou. Chamada síncrona, como ponte_pergunta.
// WHY strdup dentro do bloco: o NSString do campo só vive enquanto o alerta existe; copiar dentro
// do bloco evita que o ponteiro saia do escopo antes da leitura.
// WHY releases: alerta e campo têm +1 do alloc; o alerta retém o campo como accessory view, então
// soltamos o campo e depois o alerta, que o libera junto.
char *ponte_pede_texto(const char *titulo, const char *ok, const char *cancelar) {
	char *saida = NULL;
	@autoreleasepool {
		NSString *t = gioTexto(titulo);
		NSString *s1 = gioTexto(ok);
		NSString *s2 = gioTexto(cancelar);
		__block NSModalResponse resposta = -1;
		__block char *texto = NULL;
		void (^mostra)(void) = ^{
			NSAlert *alerta = [[NSAlert alloc] init];
			[alerta setMessageText:t];
			[alerta addButtonWithTitle:s1];
			[alerta addButtonWithTitle:s2];
			NSTextField *campo = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 0, 320, 24)];
			[alerta setAccessoryView:campo];
			// WHY o foco no campo: sem isso o usuário teria de clicar antes de digitar.
			[[alerta window] setInitialFirstResponder:campo];
			resposta = [alerta runModal];
			if (resposta == NSAlertFirstButtonReturn) {
				// WHY o nil check: UTF8String pode devolver NULL e o strdup(NULL) derrubaria o processo.
				const char *u = [[campo stringValue] UTF8String];
				texto = u ? strdup(u) : NULL;
			}
			[campo release];
			[alerta release];
		};
		if ([NSThread isMainThread]) {
			mostra();
		} else {
			dispatch_sync(dispatch_get_main_queue(), mostra);
		}
		saida = texto;
	}
	return saida;
}

// Helpers de teste: criam a janela e leem o estado de volta. Ficam no .m porque o cgo não
// filtra .m por tag de build; são inertes em produção (nada os chama fora do teste).
// WHY a janela não é liberada: devolvemos a view e ela só vive enquanto a janela a retém; soltar
// a janela aqui derrubaria a view que o teste ainda usa. A janela de teste fica até o fim do processo.
uintptr_t ponte_teste_janela(void) {
	uintptr_t saida = 0;
	@autoreleasepool {
		[NSApplication sharedApplication];
		NSWindow *w = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 100, 100)
		                                          styleMask:NSWindowStyleMaskTitled
		                                            backing:NSBackingStoreBuffered
		                                              defer:NO];
		NSView *v = [[NSView alloc] initWithFrame:NSMakeRect(0, 0, 100, 100)];
		[w setContentView:v];
		// WHY release da view: setContentView já a retém; o nosso +1 do alloc sai aqui.
		[v release];
		saida = (uintptr_t)v;
	}
	return saida;
}

int ponte_teste_editado(uintptr_t view) {
	int saida = 0;
	@autoreleasepool {
		saida = [[(NSView *)(void *)view window] isDocumentEdited] ? 1 : 0;
	}
	return saida;
}

// gioPonteSalvarComo mostra o diálogo de salvar do sistema (NSSavePanel) com o nome sugerido e devolve
// o caminho escolhido, em cópia que o Go libera, ou NULL quando a pessoa cancelou (AC11.7).
// WHY runModal e não sheet: mesmo motivo de ponte_pede_texto; o fluxo de exportar espera a escolha
// para decidir se grava, e um sheet exigiria um retorno assíncrono que esse fluxo não tem.
// WHY dispatch_sync: o NSSavePanel só roda na main thread, e a chamada vem da goroutine do Go.
// WHY strdup dentro do bloco: o UTF8String aponta para um NSString do pool interno; copiar antes de o
// pool drenar evita ponteiro pendurado. MRC: o painel vem de savePanel (autorelease), então não há release.
char *gioPonteSalvarComo(const char *nome) {
	char *saida = NULL;
	@autoreleasepool {
		NSString *n = gioTexto(nome);
		__block char *escolhido = NULL;
		void (^mostra)(void) = ^{
			@autoreleasepool {
				NSSavePanel *painel = [NSSavePanel savePanel];
				[painel setNameFieldStringValue:n];
				// WHY allowedContentTypes: sem ele o painel aceita qualquer extensão, e o Go só
				// corrige depois. Com o tipo .md o painel impõe a extensão e pergunta antes de
				// sobrescrever. WHY o nil check: se o sistema não reconhecer a extensão, o painel
				// fica como estava e a checagem do Go (finalizaExport) continua valendo.
				UTType *md = [UTType typeWithFilenameExtension:@"md"];
				if (md != nil) {
					[painel setAllowedContentTypes:@[md]];
				}
				if ([painel runModal] == NSModalResponseOK) {
					const char *c = [[[painel URL] path] UTF8String];
					escolhido = c ? strdup(c) : NULL;
				}
			}
		};
		if ([NSThread isMainThread]) {
			mostra();
		} else {
			dispatch_sync(dispatch_get_main_queue(), mostra);
		}
		saida = escolhido;
	}
	return saida;
}
