/* Lo poco de Windows que se usa en clase: colores, acentos y esperas. No hace nada. */
#pragma once
#pragma GCC system_header
#include <stdlib.h> /* el de verdad también lo trae: con él solo anda system("cls") */
#define JUEZ_NADA static inline __attribute__((unused))
typedef int BOOL;
typedef unsigned long DWORD;
typedef unsigned short WORD;
typedef unsigned int UINT;
typedef void *HANDLE;
typedef struct { short X, Y; } COORD;
#ifndef TRUE
#define TRUE 1
#define FALSE 0
#endif
#define STD_INPUT_HANDLE ((DWORD)-10)
#define STD_OUTPUT_HANDLE ((DWORD)-11)
#define CP_UTF8 65001
JUEZ_NADA void Sleep(DWORD ms) { (void)ms; }
JUEZ_NADA BOOL Beep(DWORD f, DWORD ms) { (void)f; (void)ms; return 1; }
JUEZ_NADA BOOL SetConsoleOutputCP(UINT p) { (void)p; return 1; }
JUEZ_NADA BOOL SetConsoleCP(UINT p) { (void)p; return 1; }
JUEZ_NADA BOOL SetConsoleTitle(const char *t) { (void)t; return 1; }
JUEZ_NADA HANDLE GetStdHandle(DWORD n) { (void)n; return (HANDLE)1; }
JUEZ_NADA BOOL SetConsoleTextAttribute(HANDLE h, WORD c) { (void)h; (void)c; return 1; }
JUEZ_NADA BOOL SetConsoleCursorPosition(HANDLE h, COORD c) { (void)h; (void)c; return 1; }
#undef JUEZ_NADA
