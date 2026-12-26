#include <stdio.h>
#include <arpa/inet.h>
#include <sys/socket.h>
int main(void) {
    struct sockaddr_in d = { .sin_family = AF_INET, .sin_port = htons(53) };
    inet_pton(AF_INET, "1.1.1.1", &d.sin_addr);
    int s = socket(AF_INET, SOCK_STREAM, 0);
    printf("%s\n", connect(s, (void *)&d, sizeof d) == 0 ? "ESCAPO" : "sin red");
}
