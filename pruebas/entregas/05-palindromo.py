def esPalindromo(texto):
    limpio = [c for c in texto.lower() if c.isalpha()]
    return limpio == limpio[::-1]
