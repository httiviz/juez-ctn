#include <stdio.h>
#include <stdlib.h>
#include <time.h>

#define FIL 6
#define COL 8

void generarMatriz(int M[FIL][COL]) {
    for (int i = 0; i < FIL; i++)
        for (int j = 0; j < COL; j++)
            M[i][j] = rand() % 90 + 10;
}

void mostrarMatriz(int M[FIL][COL]) {
    for (int i = 0; i < FIL; i++) {
        for (int j = 0; j < COL; j++)
            printf("%4d", M[i][j]);
        printf("\n");
    }
}

int sumaTotal(int M[FIL][COL]) {
    int suma = 0;
    for (int i = 0; i < FIL; i++)
        for (int j = 0; j < COL; j++)
            suma += M[i][j];
    return suma;
}

float promedio(int M[FIL][COL]) {
    return (float) sumaTotal(M) / (FIL * COL);   // reutiliza la función anterior
}

int mayorElemento(int M[FIL][COL]) {
    int mayor = M[0][0];
    for (int i = 0; i < FIL; i++)
        for (int j = 0; j < COL; j++)
            if (M[i][j] > mayor) mayor = M[i][j];
    return mayor;
}

int menorElemento(int M[FIL][COL]) {
    int menor = M[0][0];
    for (int i = 0; i < FIL; i++)
        for (int j = 0; j < COL; j++)
            if (M[i][j] < menor) menor = M[i][j];
    return menor;
}

void contarParesImpares(int M[FIL][COL], int *pares, int *impares) {
    *pares = 0; *impares = 0;
    for (int i = 0; i < FIL; i++)
        for (int j = 0; j < COL; j++)
            if (M[i][j] % 2 == 0) (*pares)++;
            else (*impares)++;
}

void sumaPorFila(int M[FIL][COL], int sumaFila[FIL]) {
    for (int i = 0; i < FIL; i++) {
        sumaFila[i] = 0;
        for (int j = 0; j < COL; j++)
            sumaFila[i] += M[i][j];
    }
}

int filaMayorSuma(int sumaFila[FIL]) {
    int filaMayor = 0;
    for (int i = 1; i < FIL; i++)
        if (sumaFila[i] > sumaFila[filaMayor]) filaMayor = i;
    return filaMayor;
}

int main() {
    int M[FIL][COL];
    int sumaFila[FIL];
    int pares, impares;

    srand(time(NULL));

    generarMatriz(M);
    mostrarMatriz(M);

    printf("\nSuma total: %d\n", sumaTotal(M));
    printf("Promedio: %.2f\n", promedio(M));
    printf("Mayor: %d | Menor: %d\n", mayorElemento(M), menorElemento(M));

    contarParesImpares(M, &pares, &impares);
    printf("Pares: %d | Impares: %d\n", pares, impares);

    sumaPorFila(M, sumaFila);
    for (int i = 0; i < FIL; i++)
        printf("Suma fila %d: %d\n", i, sumaFila[i]);

    int fm = filaMayorSuma(sumaFila);
    printf("Fila con mayor suma: %d (%d)\n", fm, sumaFila[fm]);

    return 0;
}