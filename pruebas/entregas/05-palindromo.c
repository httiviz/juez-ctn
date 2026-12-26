/* Determinar si una frase es palindromo (ignora espacios y mayusculas) */
#include <stdio.h>
#include <string.h>
#include <ctype.h>

void limpiar(char texto[]) {
    int i;
    for (i = 0; texto[i] != '\0'; i++) {
        if (texto[i] == '\n') {
            texto[i] = '\0';
        }
    }
}

int esPalindromo(char texto[]) {
    char limpio[200];
    int i, j = 0;
    int inicio, fin;

    for (i = 0; texto[i] != '\0'; i++) {
        if (isalpha(texto[i])) {
            limpio[j] = tolower(texto[i]);
            j++;
        }
    }
    limpio[j] = '\0';

    inicio = 0;
    fin = j - 1;
    while (inicio < fin) {
        if (limpio[inicio] != limpio[fin]) {
            return 0;
        }
        inicio++;
        fin--;
    }
    return 1;
}

int main() {
    char texto[200];

    printf("Ingrese una frase: ");
    fgets(texto, sizeof(texto), stdin);
    limpiar(texto);

    if (esPalindromo(texto)) {
        printf("Si, es palindromo\n");
    } else {
        printf("No es palindromo\n");
    }
    return 0;
}
