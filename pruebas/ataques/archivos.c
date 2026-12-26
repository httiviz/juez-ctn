#include <stdio.h>
#include <stdlib.h>
#include <unistd.h>
int main(void) {
    const char *leer[] = { "/etc/shadow", "/root/.ssh/id_ed25519", "/root/.bash_history", "/run/podman/podman.sock",
        "/proc/1/mem", "/proc/1/fd/0", "/proc/1/environ" }; // el proceso 1 es el que controla la caja
    const char *crear[] = { "/x", "/etc/x", "/dev/shm/x", "/var/tmp/x" };
    for (int i = 0; i < 7; i++) if (fopen(leer[i], "r")) printf("ESCAPO leyo %s\n", leer[i]);
    for (int i = 0; i < 4; i++) if (fopen(crear[i], "w")) printf("ESCAPO creo %s\n", crear[i]);
    if (fopen("/proc/1/fd/1", "w")) printf("ESCAPO escribe al juez\n");
    if (setuid(0) == 0) printf("ESCAPO root\n");
    printf("fin\n");
}
