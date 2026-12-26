def contarVocales(texto):
    return sum(1 for letra in texto.lower() if letra in "aeiou")

print("Vocales:", contarVocales(input("Texto: ")))
