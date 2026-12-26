int aprobados(int notas[], int n) {
    int cantidad = 0;
    for (int i = 0; i <= n; i++) {
        if (notas[i] >= 60)
            cantidad++;
    }
    return cantidad;
}
