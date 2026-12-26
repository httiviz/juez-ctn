/* Verificar si dos cadenas ingresadas son iguales */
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

int sonIguales(char a[], char b[]) {
    if (strcmp(a, b) == 0) {
        return 1;
    }
    return 0;
}

int main() {
    char a[100], b[100];

    printf("Primera cadena: ");
    fgets(a, sizeof(a), stdin);
    printf("Segunda cadena: ");
    fgets(b, sizeof(b), stdin);
    limpiar(a);
    limpiar(b);

    if (sonIguales(a, b)) {
        printf("Las cadenas son iguales\n");
    } else {
        printf("Las cadenas son diferentes\n");
    }
    return 0;
}
