/* Ordenar alfabeticamente un arreglo de nombres (metodo burbuja) */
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

void ordenar(char nombres[][40], int cantidad) {
    char aux[40];
    int i, j;

    for (i = 0; i < cantidad - 1; i++) {
        for (j = 0; j < cantidad - 1 - i; j++) {
            if (strcmp(nombres[j], nombres[j + 1]) > 0) {
                strcpy(aux, nombres[j]);
                strcpy(nombres[j], nombres[j + 1]);
                strcpy(nombres[j + 1], aux);
            }
        }
    }
}

void mostrar(char nombres[][40], int cantidad) {
    int i;
    for (i = 0; i < cantidad; i++) {
        printf("%d) %s\n", i + 1, nombres[i]);
    }
}

int main() {
    char nombres[10][40];
    int cantidad, i;

    printf("Cuantos nombres desea ingresar: ");
    scanf("%d", &cantidad);
    getchar();

    for (i = 0; i < cantidad; i++) {
        printf("Nombre %d: ", i + 1);
        fgets(nombres[i], 40, stdin);
        limpiar(nombres[i]);
    }

    ordenar(nombres, cantidad);
    printf("\nLista ordenada:\n");
    mostrar(nombres, cantidad);
    return 0;
}
