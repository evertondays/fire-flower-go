# Casos de conformidade

`cases.json` diz o que qualquer binding do fire-flower tem que devolver. Cada
caso cria um banco com `options`, grava `docs` num lote e `replace` em outro,
remove `delete` e confere, antes e depois de compactar:

- `search`: todos os IDs, em ordem crescente;
- `top`: os `k` melhores, da maior nota para a menor, e o total que casou;
- `suggest`: as palavras, em ordem.

Aqui o arquivo é rodado por `conformance_test.go`. Quando houver um segundo
binding com estes testes, ele vai para o repositório do core.
