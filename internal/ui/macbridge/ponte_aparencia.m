// Aparência do sistema (AC9.2 e AC9.6). Leitura e registro de observador: nada aqui chama
// dispatch_sync, então pode rodar numa goroutine comum sem risco de deadlock com a main thread.
// Compilado SEM ARC (MRC): retain e release são manuais; o observador é um singleton que nunca sai.

#import <Cocoa/Cocoa.h>

// Definido em Go (aparencia_darwin.go, //export). Só protótipo aqui: definir neste arquivo
// duplicaria o símbolo na ligação.
extern void gioPonteAparenciaMudou(void);

// WHY singleton que nunca é liberado: os centros de notificação guardam o observador sem retain.
// Se ele fosse liberado, a próxima notificação mandaria mensagem para memória já devolvida.
@interface PonteAparenciaObservador : NSObject
- (void)mudou:(NSNotification *)nota;
@end

@implementation PonteAparenciaObservador
- (void)mudou:(NSNotification *)nota {
    // WHY @autoreleasepool: a notificação chega fora de qualquer pool do Go; sem ele o que o
    // AppKit autorelease ao entregar a mensagem fica pendurado até drenar algum pool externo.
    @autoreleasepool {
        gioPonteAparenciaMudou();
    }
}
@end

// ponte_aparencia_registra registra os dois observadores uma vez só. WHY dispatch_once: o Go pode
// chamar de novo (cada abertura de janela) e um segundo registro dobraria cada aviso.
void ponte_aparencia_registra(void) {
    static dispatch_once_t umaVez;
    dispatch_once(&umaVez, ^{
        // WHY alloc sem release: é o singleton descrito acima; o par retain/release aqui seria o erro.
        PonteAparenciaObservador *observador = [[PonteAparenciaObservador alloc] init];
        @autoreleasepool {
            // WHY NSDistributedNotificationCenter: é onde o macOS anuncia a troca claro/escuro
            // para todos os processos. Não garante entrega, por isso o Go mantém polling lento.
            [[NSDistributedNotificationCenter defaultCenter]
                addObserver:observador
                   selector:@selector(mudou:)
                       name:@"AppleInterfaceThemeChangedNotification"
                     object:nil];
            // WHY centro do NSWorkspace: a preferência "Reduzir movimento" sai por aqui, não pelo
            // centro distribuído.
            [[[NSWorkspace sharedWorkspace] notificationCenter]
                addObserver:observador
                   selector:@selector(mudou:)
                       name:NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification
                     object:nil];
        }
    });
}

// WHY NSUserDefaults e não NSApp.effectiveAppearance: effectiveAppearance é propriedade de
// AppKit que pede a main thread; AppleInterfaceStyle é a preferência global que o macOS escreve
// e vale "Dark" só no modo escuro. Lê-la de qualquer thread evita o dispatch_sync.
int ponte_escuro(void) {
    // WHY @autoreleasepool: a chamada vem de goroutine do Go, que não tem pool; sem ele o
    // NSString do stringForKey cairia num pool que nunca drena.
    int saida = 0;
    @autoreleasepool {
        NSString *estilo = [[NSUserDefaults standardUserDefaults] stringForKey:@"AppleInterfaceStyle"];
        saida = [estilo isEqualToString:@"Dark"] ? 1 : 0;
    }
    return saida;
}

// WHY accessibilityDisplayShouldReduceMotion: é o mesmo botão "Reduzir movimento" das
// Preferências do Sistema. Só leitura de uma propriedade do NSWorkspace, sem mudar estado.
int ponte_reduz_movimento(void) {
    int saida = 0;
    @autoreleasepool {
        saida = [[NSWorkspace sharedWorkspace] accessibilityDisplayShouldReduceMotion] ? 1 : 0;
    }
    return saida;
}
