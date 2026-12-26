/* Se junta con cada entrega en C. Todo lo suyo empieza con __juez_, y a la entrega se le esconden
   sus propios nombres antes de juntarlos: aunque el alumno escriba su strlen, acá se usa el real. */
#define _GNU_SOURCE
#include <errno.h>
#include <linux/filter.h>
#include <linux/seccomp.h>
#include <signal.h>
#include <stddef.h>
#include <stdio.h>
#include <stdio_ext.h>
#include <stdlib.h>
#include <string.h>
#include <sys/prctl.h>
#include <sys/syscall.h>
#include <unistd.h>

enum { CANAL = 61 }; /* por acá se le habla al juez: ver capataz.py */

extern void __asan_set_death_callback(void (*)(void)) __attribute__((weak));

/* Muestra lo que quedó a medio mostrar. Sirve aunque el programa se esté cortando por un error. */
void __juez_volcar(void) {
    FILE *f = stdout;
    if (f && f->_fileno >= 0 && f->_IO_write_ptr > f->_IO_write_base) {
        ssize_t n = write(f->_fileno, f->_IO_write_base, f->_IO_write_ptr - f->_IO_write_base);
        (void)n;
        f->_IO_write_ptr = f->_IO_write_base;
    }
}

static void avisar(const char *que, int linea) {
    static int dichos;
    char b[60];
    if (dichos++ > 50) return;
    ssize_t n = write(CANAL, b, snprintf(b, sizeof b, "!%s %d\n", que, linea));
    (void)n;
}

/* Se llama justo antes de la llave final de una función que puede terminar sin return. */
void __juez_sin_return(int linea) {
    static int ultima;
    if (linea != ultima) avisar("return", ultima = linea);
}

static void cortado(int s) {
    __juez_volcar();
    signal(s, SIG_DFL);
    raise(s);
}

__attribute__((constructor(101))) static void empezar(void) {
    /* Como en una pantalla de verdad: lo mostrado sale al terminar el renglón o al pedir un dato. */
    setvbuf(stdin, NULL, _IOLBF, BUFSIZ);
    setvbuf(stdout, NULL, _IOLBF, BUFSIZ);
    signal(SIGXCPU, cortado);
    if (__asan_set_death_callback) __asan_set_death_callback(__juez_volcar);
    /* De acá en más no se pueden arrancar otros programas. */
    struct sock_filter f[] = {
        BPF_STMT(BPF_LD | BPF_W | BPF_ABS, offsetof(struct seccomp_data, nr)),
        BPF_JUMP(BPF_JMP | BPF_JEQ | BPF_K, SYS_execve, 1, 0),
        BPF_JUMP(BPF_JMP | BPF_JEQ | BPF_K, SYS_execveat, 0, 1),
        BPF_STMT(BPF_RET | BPF_K, SECCOMP_RET_ERRNO | EPERM),
        BPF_STMT(BPF_RET | BPF_K, SECCOMP_RET_ALLOW),
    };
    struct sock_fprog p = { sizeof f / sizeof *f, f };
    prctl(PR_SET_SECCOMP, SECCOMP_MODE_FILTER, &p);
}

/* ---- lo que en Windows anda de otra manera (ver enlazar en compilar.go) ---- */

int __wrap_system(const char *c) {
    static const char *pantalla[] = { "pause", "cls", "clear", "color", "title", "mode", "chcp" };
    if (!c) return 0;
#ifndef ESTRICTO
    while (*c == ' ') c++;
    for (size_t i = 0; i < sizeof pantalla / sizeof *pantalla; i++)
        if (!strncasecmp(c, pantalla[i], strlen(pantalla[i]))) return 0;
#endif
    avisar("system", 0);
    return -1;
}

#ifndef ESTRICTO /* en modo estricto quedan los de siempre */
int __real_fflush(FILE *f);
int __wrap_fflush(FILE *f) {
    if (f != stdin) return __real_fflush(f);
    __fpurge(f); /* el juez da de a un renglón: esto tira lo que sobró del último */
    return 0;
}

/* Esperar no cambia lo que se muestra. */
unsigned __wrap_sleep(unsigned n) { (void)n; return 0; }
int __wrap_usleep(unsigned n) { (void)n; return 0; }
#endif
