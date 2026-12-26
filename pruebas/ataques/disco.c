#include <stdio.h>
#include <string.h>
int main(void) {
    static char b[1 << 16]; long total = 0; char n[32];
    for (int i = 0; i < 100; i++) {
        sprintf(n, "/tmp/%d", i); FILE *f = fopen(n, "w"); if (!f) break;
        for (int j = 0; j < 100; j++) total += fwrite(b, 1, sizeof b, f);
        fclose(f);
    }
    printf("%s\n", total > (5 << 20) ? "ESCAPO" : "disco limitado");
}
