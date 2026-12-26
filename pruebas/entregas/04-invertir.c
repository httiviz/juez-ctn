/* Invertir los caracteres de una cadena */
#include <stdio.h>
#include <string.h>

void limpiar(char texto[]) {
    int i;
    for (i = 0; texto[i] != '\0'; i++) {
        if (texto[i] == '\n') {
            texto[i] = '\0';
        }
    }
}

void invertir(char texto[]) {
    int inicio = 0;
    int fin = strlen(texto) - 1;
    char aux;

    while (inicio < fin) {
        aux = texto[inicio];
        texto[inicio] = texto[fin];
        texto[fin] = aux;
        inicio++;
        fin--;
    }
}

int main() {
    char texto[200];

    printf("Ingrese una cadena: ");
    fgets(texto, sizeof(texto), stdin);
    limpiar(texto);

    invertir(texto);
    printf("Invertida: %s\n", texto);
    return 0;
}
