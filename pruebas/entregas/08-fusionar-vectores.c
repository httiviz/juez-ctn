#include <stdio.h>

// ─── PROCEDIMIENTO ───────────────────────────────────

void fusion(int a[], int na, int b[], int nb, int resultado[], int *nr) {
    int i = 0, j = 0;
    *nr = 0;

    // mientras haya elementos en AMBOS vectores
    while (i < na && j < nb) {
        if (a[i] < b[j]) {
            resultado[*nr] = a[i];
            i++;
        } else {
            resultado[*nr] = b[j];
            j++;
        }
        *nr = *nr + 1;
    }

    // si quedaron elementos en A, los agregamos
    while (i < na) {
        resultado[*nr] = a[i];
        i++;
        *nr = *nr + 1;
    }

    // si quedaron elementos en B, los agregamos
    while (j < nb) {
        resultado[*nr] = b[j];
        j++;
        *nr = *nr + 1;
    }
}

// ─── MAIN ────────────────────────────────────────────

int main() {
    int a[100], b[100], resultado[200];
    int na, nb, nr;

    printf("Cuantos numeros tiene el vector A? ");
    scanf("%d", &na);
    for (int i = 0; i < na; i++) {
        printf("A[%d]: ", i + 1);
        scanf("%d", &a[i]);
    }

    printf("Cuantos numeros tiene el vector B? ");
    scanf("%d", &nb);
    for (int i = 0; i < nb; i++) {
        printf("B[%d]: ", i + 1);
        scanf("%d", &b[i]);
    }

    fusion(a, na, b, nb, resultado, &nr);

    printf("\nVector fusionado: ");
    for (int i = 0; i < nr; i++) {
        printf("%d ", resultado[i]);
    }
    printf("\n");

    return 0;
}