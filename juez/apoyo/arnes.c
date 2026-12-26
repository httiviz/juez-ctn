/* La parte fija del arnés: el programa del juez que llama a la función del alumno. Detrás de esto
   va lo que genera arnesC para cada función. Los datos llegan por un descriptor y los resultados
   salen por otro: lo que la función imprima, lea o cierre no los toca. */
#define _GNU_SOURCE
#include <errno.h>
#include <stdarg.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/types.h>
#include <unistd.h>

enum { __juez_DATOS = 60, __juez_CANAL = 61 };

extern void __juez_volcar(void);
extern void __gcov_dump(void) __attribute__((weak));
extern int __asan_address_is_poisoned(const volatile void *) __attribute__((weak));
extern int __lsan_do_recoverable_leak_check(void) __attribute__((weak));

static char *__juez_dato, __juez_sale[4096];
static size_t __juez_van;
static int __juez_tubo[2];

static void __juez_mandar(void) {
    for (size_t i = 0; i < __juez_van;) {
        ssize_t n = write(__juez_CANAL, __juez_sale + i, __juez_van - i);
        if (n <= 0) break;
        i += n;
    }
    __juez_van = 0;
}

__attribute__((format(printf, 1, 2))) static void __juez_decir(const char *forma, ...) {
    va_list a;
    if (__juez_van > sizeof __juez_sale - 512) __juez_mandar();
    va_start(a, forma);
    __juez_van += vsnprintf(__juez_sale + __juez_van, 512, forma, a);
    va_end(a);
}

static void __juez_leer_todo(void) {
    size_t hay = 0, cabe = 1 << 16;
    __juez_dato = malloc(cabe);
    for (ssize_t n; (n = read(__juez_DATOS, __juez_dato + hay, cabe - hay - 1)) > 0;)
        if ((hay += n) > cabe / 2) __juez_dato = realloc(__juez_dato, cabe *= 2);
    __juez_dato[hay] = 0;
    close(__juez_DATOS);
    if (pipe(__juez_tubo)) _exit(98);
}

static long long __juez_n(void) { return strtoll(__juez_dato, &__juez_dato, 10); }
static unsigned long long __juez_u(void) { return strtoull(__juez_dato, &__juez_dato, 10); }
static double __juez_d(void) { return strtod(__juez_dato, &__juez_dato); }

/* La memoria justa, para que ASan note hasta el primer lugar de más. Arranca llena de un valor
   absurdo, siempre el mismo: usarla sin inicializar da mal todas las veces. */
static void *__juez_mem(long long bytes) {
    static void *mios[64]; /* para que no parezca que la entrega los perdió */
    static int n;
    void *p = malloc(bytes > 0 ? bytes : 1);
    if (!p) _exit(98);
    if (n < 64) mios[n++] = p;
    return memset(p, 0xFE, bytes > 0 ? bytes : 1);
}

static void __juez_s(char *a) { /* largo, espacio, texto */
    long long n = __juez_n();
    memcpy(a, ++__juez_dato, n);
    a[n] = 0;
    __juez_dato += n;
}

/* ¿Se puede leer ahí? El sistema avisa sin cortar el programa. */
static int __juez_legible(const char *p) {
    char c;
    return write(__juez_tubo[1], p, 1) == 1 && read(__juez_tubo[0], &c, 1) == 1;
}

/* Escribe un texto que dejó la función. Puede ser cualquier cosa: nulo, sin fin, o ya liberado. */
static void __juez_texto(const char *s, long long tope) {
    if (!s) { __juez_decir(" NULO"); return; }
    long long n = 0;
    for (;; n++) {
        if (tope >= 0 ? n == tope : n > 1 << 20) { __juez_decir(" SINFIN"); return; }
        if ((n == 0 || ((uintptr_t)(s + n) & 4095) == 0) && !__juez_legible(s + n)) { __juez_decir(n ? " SINFIN" : " INVALIDO"); return; }
        if (__asan_address_is_poisoned && __asan_address_is_poisoned(s + n)) { __juez_decir(n ? " SINFIN" : " INVALIDO"); return; }
        if (!s[n]) break;
    }
    __juez_decir(" x");
    for (long long i = 0; i < n; i++) __juez_decir("%02x", (unsigned char)s[i]);
}

/* Termina sin pasar por exit(): lo que la entrega haya dejado para el final no corre. */
static void __juez_fin(void) {
    __juez_volcar();
    __juez_decir(" .\n");
    __juez_mandar();
    if (__lsan_do_recoverable_leak_check) __lsan_do_recoverable_leak_check();
    if (__gcov_dump) __gcov_dump();
    _exit(0);
}
