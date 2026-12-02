// Aparência do sistema (AC9.2 e AC9.6). Só leitura: nada aqui chama dispatch_sync, então pode
// rodar numa goroutine comum sem risco de deadlock com a main thread.

#import <Cocoa/Cocoa.h>

// WHY NSUserDefaults e não NSApp.effectiveAppearance: effectiveAppearance é propriedade de
// AppKit que pede a main thread; AppleInterfaceStyle é a preferência global que o macOS escreve
// e vale "Dark" só no modo escuro. Lê-la de qualquer thread evita o dispatch_sync.
int ponte_escuro(void) {
    NSString *estilo = [[NSUserDefaults standardUserDefaults] stringForKey:@"AppleInterfaceStyle"];
    return [estilo isEqualToString:@"Dark"] ? 1 : 0;
}

// WHY accessibilityDisplayShouldReduceMotion: é o mesmo botão "Reduzir movimento" das
// Preferências do Sistema. Só leitura de uma propriedade do NSWorkspace, sem mudar estado.
int ponte_reduz_movimento(void) {
    return [[NSWorkspace sharedWorkspace] accessibilityDisplayShouldReduceMotion] ? 1 : 0;
}
