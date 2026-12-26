/* Convertir una cadena completa a mayusculas */
#include <stdio.h>
#include <string.h>
#include <ctype.h>

void aMayusculas(char texto[]) {
    int i;
    for (i = 0; i < strlen(texto); i++) {
        texto[i] = toupper(texto[i]);
    }
}

int main() {
    char texto[200];

    printf("Ingrese un texto: ");
    fgets(texto, sizeof(texto), stdin);

    aMayusculas(texto);
    printf("En mayusculas: %s", texto);
    return 0;
}
