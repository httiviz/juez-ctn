/* Contar cuantas vocales tiene un texto que ingresa el usuario */
#include <stdio.h>
#include <string.h>
#include <ctype.h>

int esVocal(char c) {
    c = toupper(c);
    return (c == 'A' || c == 'E' || c == 'I' || c == 'O' || c == 'U');
}

int contarVocales(char texto[]) {
    int i;
    int total = 0;
    for (i = 0; i < strlen(texto); i++) {
        if (esVocal(texto[i])) {
            total++;
        }
    }
    return total;
}

int main() {
    char texto[200];

    printf("Ingrese un texto: ");
    fgets(texto, sizeof(texto), stdin);

    printf("La cantidad de vocales es: %d\n", contarVocales(texto));
    return 0;
}
