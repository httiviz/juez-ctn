/* Contar cuantas palabras forman un texto */
#include <stdio.h>
#include <string.h>
#include <ctype.h>

int contarPalabras(char texto[]) {
    int i;
    int total = 0;
    int dentro = 0;

    for (i = 0; texto[i] != '\0'; i++) {
        if (isspace(texto[i])) {
            dentro = 0;
        } else if (!dentro) {
            dentro = 1;
            total++;
        }
    }
    return total;
}

int main() {
    char texto[200];

    printf("Ingrese una frase: ");
    fgets(texto, sizeof(texto), stdin);

    printf("La frase tiene %d palabra(s)\n", contarPalabras(texto));
    return 0;
}
