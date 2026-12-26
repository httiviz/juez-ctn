/* Para que compile lo que se hizo en Dev-C++. Nada de esto existe en Linux: ver revisarFuente. */
#pragma once
#pragma GCC system_header
#define JUEZ_NADA static inline __attribute__((unused))
JUEZ_NADA int getch(void) { return 13; } /* como si se tocara Enter */
JUEZ_NADA int getche(void) { return 13; }
JUEZ_NADA int _getch(void) { return 13; }
JUEZ_NADA int _getche(void) { return 13; }
JUEZ_NADA int kbhit(void) { return 1; }
JUEZ_NADA int _kbhit(void) { return 1; }
JUEZ_NADA void clrscr(void) {}
JUEZ_NADA void gotoxy(int x, int y) { (void)x; (void)y; }
JUEZ_NADA void textcolor(int c) { (void)c; }
JUEZ_NADA void textbackground(int c) { (void)c; }
#undef JUEZ_NADA
