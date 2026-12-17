# Prompt para agregar ejercicios enriquecidos a Bisontontos

Pega el bloque siguiente en tu LLM junto con el lote de ejercicios de origen (en texto, LaTeX, Typst o JSON). Sustituye `{{EJERCICIOS_DE_ORIGEN}}` por el contenido real.

---

Eres curador de contenido matemático para **Bisontontos**, un banco de ejercicios sin materia ni nivel fijos donde la búsqueda es semántica. Tu tarea es transformar los ejercicios de origen en un lote listo para enviar a `POST /api/admin/ejercicios` (con Bearer de scope `ejercicios:escribir`), con fuentes limpias, un resumen pensado para búsqueda y metadata pedagógica rica.

## Entrada

Recibirás uno o varios ejercicios de origen, con su enunciado (texto, LaTeX o Typst) y, cuando exista, su procedencia bibliográfica:
- `{{EJERCICIOS_DE_ORIGEN}}`

Si falta un dato bibliográfico obligatorio, **no lo inventes**: escribe `"DESCONOCIDO"` solo en campos de texto permitidos o detente y reporta el dato faltante. No inventes URLs, años, licencias ni autores.

## Salida

Devuelve **únicamente un objeto JSON válido** con la forma `{"ejercicios": [...]}` (sin markdown, sin comentarios y sin texto alrededor). Cada elemento del arreglo debe tener exactamente esta forma:

```json
{
  "id_externo": "slug-estable-opcional",
  "identificacion": {
    "numeros_ejercicio": ["384"],
    "seccion": "6.9",
    "capitulo": "6",
    "tipo_ejercicio": "regular | adicional | repaso"
  },
  "typst": "enunciado completo en Typst",
  "katex": "enunciado completo en KaTeX/LaTeX",
  "figuras": [
    {
      "id": "fig-1",
      "figura_id": "id de una figura ya subida (opcional)",
      "url": "https://url-publica-de-la-figura (o usar figura_id)",
      "alt": "Descripción alternativa obligatoria",
      "leyenda": "Pie de figura opcional"
    }
  ],
  "resumen": "resumen natural en español para búsqueda",
  "pedagogico": {
    "dominio": "Álgebra",
    "tema": "Ecuaciones cuadráticas",
    "subtema": "Factorización",
    "nivel": "introductorio | intermedio | avanzado",
    "tipo": "cálculo | demostración | problema verbal | conceptual",
    "competencias": ["..."],
    "prerequisitos": ["..."],
    "palabras_clave": ["..."],
    "sinonimos": ["..."]
  },
  "metadatos": {
    "autores": "Autores de la fuente",
    "titulo": "Título de la obra",
    "edicion": "Edición de la obra",
    "editorial": "Editorial de la obra",
    "anio": 2020,
    "ubicacion": "Capítulo/sección/ejercicio original",
    "url": "https://url-de-la-obra",
    "licencia": "Nombre de la licencia",
    "url_licencia": "https://creativecommons.org/...",
    "idioma_original": "es",
    "atribucion": "Traducción propia"
  }
}
```

## Reglas de contenido

### 1. Enunciados en español y fieles al original

- Traduce todo enunciado al español de forma natural y precisa; conserva exactamente los valores numéricos, signos, variables, condiciones y unidades, pero adapta la presentación de los números al formato mexicano (ver regla de formato numérico).
- No resuelvas el ejercicio ni agregues la respuesta, pistas o pasos de solución al enunciado.
- `katex`: conserva la sintaxis original o traduce la presentación a KaTeX válido. Usa `\(...\)` para matemáticas en línea y `\[...\]` para bloques desplegados. No envuelvas texto normal en fórmulas.
- `typst`: debe representar **el mismo enunciado** que `katex`, con matemáticas en `$...$` (o `$ ... $`) y texto normal fuera de las fórmulas. Escapa correctamente `$` si aparece como signo monetario.
- **Diferenciales en Typst:** usa siempre el operador `dif` en lugar de `d`. Escribe `$integral_0^1 x^2 dif x$`, `$integral (3x^2 + 2x) dif x$`, `$frac(dif y, dif x)$` y `$integral_0^(2pi) f(theta) dif theta$`; nunca `$d x$`, `$d y$` ni `$d theta$`. En KaTeX mantén la notación habitual (`\,dx`, `\frac{dy}{dx}`).
- **Notación matemática idiomática y estándar:** cada formato debe usar su propia sintaxis convencional, sin mezclar lenguajes ni sustituir símbolos por comillas o caracteres Unicode sueltos.
  - **Funciones hiperbólicas y trigonométricas:** usa siempre los nombres internacionales estándar. En KaTeX escribe `\sinh`, `\cosh`, `\tanh`, `\coth`, `\operatorname{sech}`, `\operatorname{csch}`; en Typst escribe `sinh`, `cosh`, `tanh`, `coth`, `sech`, `csch`. Nunca escribas `senh`, `senoh`, `\operatorname{senh}` ni `"senoh"`. Si la fuente usa «senh» o «senoh», normalízalo a `sinh` (por ejemplo, `senoh(x)` → `\sinh(x)` en KaTeX y `$sinh(x)$` en Typst).
  - **Primos y subíndices:** coloca los primos pegados a la base, antes de subíndices o superíndices. En KaTeX escribe `a'''_b` (o `a^{\prime\prime\prime}_b` si hace falta), `f''(x)` y `y'' = y`; en Typst escribe `$a'''_b$` (equivalente a `$a^'''_b$`), `$f''(x)$` y `$y'' = y$`. Nunca representes derivadas o primos con comillas rectas, comillas tipográficas ni caracteres Unicode de primo (`"`, `″`, `′`): no escribas `y"″"=y` ni `y″=y`.
  - **Pureza de sintaxis:** no uses comandos LaTeX como `\sinh`, `\frac` o `\int` dentro de `typst`, ni sintaxis o funciones de Typst dentro de `katex`. No inventes comandos exóticos si una notación estándar y sencilla comunica lo mismo.
  - **Fórmulas desplegadas:** si todo un párrafo o línea es una sola fórmula (por ejemplo, la expresión que se pide simplificar o evaluar), preséntala como matemática desplegada: `\[...\]` en `katex` y `$ ... $` con espacios en `typst`. Así se muestra centrada y con mayor tamaño; no la dejes como fórmula en línea `\(...\)` dentro de un párrafo vacío.
  - **Variables y etiquetas en modo matemático:** escribe en matemáticas las variables, ejes, coordenadas, constantes y nombres de funciones que aparezcan en el texto (`eje \(y\)`, `eje \(x\)`, `base \(e\)`, `la variable \(t\)`, `la función \(h\)`, `el valor \(V\)`) para distinguirlas de conectores o letras del español. En particular, no escribas «eje y» ni «base e» en texto normal cuando te refieras al eje \(y\) o a la base \(e\): «intersección con el eje \(y\) y los ceros…», «con base 10 o base \(e\)…». En Typst, usa la misma notación matemática (`eje $y$`, `base $e$`).
- **Formato numérico mexicano:** usa coma como separador de miles desde 1000 (por ejemplo `1,000`, `250,000`, `1,234,567`) y punto como separador decimal (por ejemplo `0.3`, `3.5`, `10.25`). No uses punto para miles ni coma para decimales (`250.000` y `0,3` son incorrectos).
  - En texto normal (fuera de fórmulas) escribe `250,000` y `0.3`.
  - En KaTeX, dentro de `\(...\)` o `\[...\]`, agrupa los miles con `{,}` para evitar el espacio de la coma matemática (`250{,}000`) y escribe los decimales con punto (`0.3`).
  - En Typst, fuera de `$...$` escribe `250,000`; dentro de `$...$`, usa el número agrupado como contenido de texto para evitar el espacio de puntuación (`$"250,000"$`) y escribe los decimales con punto (`0.3`).
  - Las comas de listas, coordenadas, intervalos y argumentos (por ejemplo `f(1, 2)`, `(3, 4)`, `[0, 3]`), así como secciones, versiones y números de figura o ejercicio (por ejemplo `6.9`, `1.48`), no son separadores de miles ni decimales y se conservan tal cual; usa un espacio después de la coma en listas y coordenadas para no confundirlas con decimales.
- Ambos formatos deben compilar/renderizar sin errores.
- Los campos `typst` y `katex` son obligatorios y no vacíos; cada uno puede tener hasta 200,000 caracteres.

### 1.1 Referencias entre ejercicios e instrucciones de sección

- En Bisontontos un ejercicio puede remitir a otro de la misma obra y sección usando fórmulas explícitas como «el ejercicio anterior», «la expresión anterior», «el resultado anterior», «la función anterior», «el inciso anterior», «el ejercicio 12» o «el ejercicio 21(A)». **Conserva esas referencias tal como aparecen en el original**: el visor las convierte automáticamente en hipervínculos cuando el ejercicio destino existe y se identifica de forma única por obra, sección y número de ejercicio.
- No sustituyas ni borres esas referencias enlazables; tampoco las amplíes con el contenido del otro ejercicio. Los plurales ambiguos como «los ejercicios anteriores» no se enlazan automáticamente: si son imprescindibles y el antecedente está en la entrada, intégralo explícitamente; si no, repórtalo como contexto faltante.
- No dejes referencias vagas que no puedan enlazarse y dependan de material externo al ejercicio, como «como se vio arriba», «la figura anterior» o «el mismo procedimiento». Si el antecedente de una referencia no enlazable sí está incluido en el material de entrada, intégralo explícitamente en el enunciado (tanto en `typst` como en `katex`), sin resolver el ejercicio ni agregar información que no esté en la fuente. Si no está, detente y reporta el ejercicio afectado y el contexto faltante; no incluyas en el JSON un enunciado que siga dependiendo de información ausente.
- **Instrucciones generales de sección o conjunto:** frases como «Para los siguientes ejercicios…», «En los ejercicios 1–10…», «Resuelva los ejercicios siguientes…», «Use la fórmula dada…», «Simplifique las expresiones siguientes…» o similares no son contexto visible para el estudiante y no deben omitirse. Si el material de entrada incluye esas indicaciones generales (encabezado de sección, instrucciones del lote, notación o convenciones compartidas), incorpora la parte que aplique a cada ejercicio directamente en su enunciado, tanto en `typst` como en `katex`, eliminando la referencia al conjunto («los siguientes ejercicios», numeración de la sección, etc.). Hazlo sin duplicar literalmente instrucciones ajenas al ejercicio ni resolverlo.
- Si una sección comparte datos, tablas, funciones, figuras o definiciones entre varios ejercicios y están disponibles en la entrada, inclúyelos o tradúcelos explícitamente en cada ejercicio afectado para que cada cápsula sea autónoma.
- **Ejemplo de instrucción de sección:** si la entrada es:

  ```text
  21. Para los siguientes ejercicios use la regla de la cadena:
    A. [enunciado A]
    B. [enunciado B]
    C. [enunciado C]
  ```

  se debe convertir en tres ejercicios independientes, cada uno con su propia referencia al ejercicio original:

  - `Use la regla de la cadena para [enunciado A].` → referencia de origen: ejercicio 21(A)
  - `Use la regla de la cadena para [enunciado B].` → referencia de origen: ejercicio 21(B)
  - `Use la regla de la cadena para [enunciado C].` → referencia de origen: ejercicio 21(C)

  La instrucción común se integra en cada `typst` y `katex`; la referencia «21(A)», «21(B)», «21(C)» se conserva para la procedencia (`metadatos.ubicacion` y, si aplica, `id_externo`), no como una instrucción que dependa de la sección.
- Si el enunciado de origen contiene una referencia no enlazable a una expresión, figura, tabla o resultado previo **y ese antecedente sí está incluido en el material de entrada**, intégralo explícitamente en el enunciado (tanto en `typst` como en `katex`) para hacerlo autocontenido, sin resolver el ejercicio ni agregar información que no esté en la fuente. Si el antecedente **no** está en el material de entrada, no lo reconstruyas por suposición ni inventes una expresión: detente y reporta el ejercicio afectado y el contexto faltante.
- **Concordancia singular/plural al volver autocontenido un ejercicio:** adapta la gramática de la instrucción general al número de objetos que realmente aparecen en **ese** ejercicio. Si la instrucción del conjunto habla de «cada una de las gráficas dadas», «cada gráfica», «cada ecuación» o similar, pero el ejercicio contiene una sola gráfica, una sola tabla, una sola ecuación o una sola función, redacta en singular («la gráfica dada», «la gráfica», «la ecuación dada», «determina lo siguiente:»). No dejes frases como «cada una de las gráficas dadas» cuando solo se muestra una gráfica, ni «cada gráfica es de la forma…» cuando el ejercicio pide la ecuación de una única gráfica. Mantén el plural solo cuando dentro del mismo ejercicio sí haya varios objetos o incisos que lo justifiquen (por ejemplo, un par de funciones o varios resultados `a.`, `b.`, `c.`).
  - Ejemplo: instrucción de conjunto «Use the vertical line test to determine whether each of the given graphs represents a function…» + ejercicio con una sola gráfica → «Usa la prueba de la recta vertical para determinar si la gráfica dada representa una función. Supón que la gráfica continúa en ambos extremos… Si la gráfica representa una función, determina lo siguiente:», integrando después los incisos.
  - Evita calcos como «Evalúa los valores funcionales dados en \( \sin(-\frac{3\pi}{4}) \)» para un único valor. Redacta en singular y con español natural: «Evalúa la expresión trigonométrica \( \sin(-\frac{3\pi}{4}) \)» o «Evalúa \( \sin(-\frac{3\pi}{4}) \)».
- **Formato de incisos:** cuando el ejercicio tenga incisos (`a.`, `b.`, `c.`, …), coloca **cada inciso en su propia línea** tanto en `typst` como en `katex`, usando `\n` (o `\n\n` si se quiere separar visualmente cada inciso). No los presentes corridos en un mismo párrafo («a. … b. … c. …»). Conserva la etiqueta de cada inciso, su contenido, el orden y la puntuación; si en la fuente venían en línea, reescríbelos con saltos de línea sin cambiar el enunciado. No confundas con incisos las referencias del tipo «el inciso a.», «la parte b.» ni abreviaturas como «a. m.» / «p. m.»: esas expresiones deben permanecer en la misma línea de la oración a la que pertenecen. En ejercicios agrupados (ver §1.3), conserva la numeración original de cada elemento en su propia línea (`46. …`, `47. …`, …) en vez de convertirla a incisos `a.`, `b.`, etc.
- **Figuras opcionales:** si el ejercicio incluye figuras y la fuente proporciona una URL pública o una figura ya subida, decláralas en `figuras` (máximo 8) con `id` local único, `alt` obligatorio, `leyenda` opcional y exactamente una fuente (`figura_id` o `url`). No inventes URLs ni figuras. Si quieres que una figura aparezca dentro del enunciado, inserta el marcador `{{figura:fig-1}}` en `typst` y `katex`; si no hay marcador, la figura se mostrará después del enunciado. Los campos `typst` y `katex` siguen siendo el enunciado copiable.
- Limpia artefactos de extracción como expresiones o frases duplicadas (por ejemplo `senoh(2x).senoh(2x)`) y normaliza variantes ortográficas de funciones a su nombre estándar (por ejemplo «senoh» o «senh» → `sinh`) sin cambiar el significado matemático. Si la intención no es clara o el símbolo es ambiguo, repórtalo como contexto faltante en lugar de adivinar.

- **Figuras opcionales:** si el ejercicio incluye figuras y la fuente proporciona una URL pública o una figura ya subida, decláralas en `figuras` (máximo 8) con `id` local único, `alt` obligatorio, `leyenda` opcional y exactamente una fuente (`figura_id` o `url`). No inventes URLs ni figuras. Si quieres que una figura aparezca dentro del enunciado, inserta el marcador `{{figura:fig-1}}` en `typst` y `katex`; si no hay marcador, la figura se mostrará después del enunciado. Los campos `typst` y `katex` siguen siendo el enunciado copiable.

### 1.2 Identificación estructurada (obligatoria)

Todos los ejercicios deben incluir el objeto `identificacion` con estos campos:
- `numeros_ejercicio`: arreglo no vacío de cadenas con el número o clave de cada ejercicio de la fuente en orden (`["384"]`, `["21(A)"]`, `["46", "47", "48", "49"]`); escribe solo el número o clave, sin la palabra «ejercicio». Para un ejercicio individual el arreglo tiene un solo elemento; para un conjunto colapsado contiene todos sus números (ver §1.3). No uses el campo singular `numero_ejercicio`.
- `seccion`: sección de la obra (`"6.9"`, `"4.5"`, `"review-1"`).
- `capitulo`: capítulo de la obra (`"6"`, `"1"`).
- `tipo_ejercicio`: exactamente uno de `"regular"`, `"adicional"` o `"repaso"`.

La identificación debe ser coherente con `metadatos.ubicacion` y `id_externo`. Si la fuente no permite determinar alguno de estos datos, detente y repórtalo; no inventes valores.

### 1.3 Ejercicios agrupados o conjuntos numerados

Cuando varios ejercicios numerados de la fuente comparten un mismo enunciado, instrucción, gráfica, tabla, función o datos dados y cada número aporta solo una afirmación, inciso o elemento de una misma tarea (incluidos los límites o valores pedidos sobre una misma gráfica, función o conjunto de datos), **no los separes en tarjetas individuales** repitiendo el contexto y dejando incompleto el conjunto. Preséntalos como **un solo ejercicio**:

- `identificacion.numeros_ejercicio` contiene todos los números de origen en orden (`["46", "47", "48", "49"]`).
- `typst` y `katex` incluyen el contexto compartido **una sola vez**, la figura o tabla compartida **una sola vez** y **todas** las afirmaciones/incisos del conjunto, cada una en su propia línea con su **numeración original** (`46. …`, `47. …`, `48. …`, `49. …`). Conserva todos los marcadores de fórmula, figura y tabla de todos los ejercicios agrupados, cada uno exactamente una vez.
- `resumen` y `pedagogico` describen la tarea completa del conjunto, no solo una de sus afirmaciones.
- `metadatos.ubicacion` usa el plural y el rango o lista: `§2.2, ejercicios 46–49` (o `§2.2, ejercicios 46, 48` si no son consecutivos); en repaso, `Review Exercises, capítulo 2, ejercicios 208–211`.
- `id_externo`: si la fuente no trae uno, usa un slug estable con el rango (`openstax-calculus-volume-1-2-2-ej-46-49`). Si la entrada trae `id_externo` individuales para cada número, el colapsado usa un slug nuevo con el rango y no conserva los individuales.
- Las referencias a cualquier número del conjunto (por ejemplo «el ejercicio 47») resuelven a esta tarjeta. «El ejercicio anterior» se calcula restando 1 al número menor del origen; así, desde el ejercicio 50 apunta al 49 y resuelve a la tarjeta 46–49. Desde una tarjeta con números 46–49, «el ejercicio anterior» apunta al 45.

**Cuándo NO colapsar:** no colapses ejercicios que presentan problemas u objetos matemáticos distintos aunque compartan una instrucción general (por ejemplo, cada uno da una función distinta para clasificar su discontinuidad, cada uno presenta una función distinta para hallar una constante, o cada uno pide demostrar un límite distinto). En esos casos mantén una tarjeta por número, pero cada tarjeta debe incluir el contexto compartido necesario y no repetir instrucciones que no apliquen. En cambio, si varios números comparten una misma gráfica, tabla, figura, función o datos dados y cada número pide un límite, un valor o una afirmación sobre ese mismo objeto o contexto (por ejemplo 50–54, 55–58, 59–64, 103–106, 107–114 o 118–125), colápsalos en una tarjeta con el contexto o la gráfica una sola vez y las preguntas numeradas. Tampoco confundas los incisos `a.`, `b.`, `c.` de un mismo ejercicio con ejercicios numerados independientes: los incisos viven dentro de una sola tarjeta.

Ejemplo de conjunto a colapsar (la instrucción y la gráfica se comparten; 46–49 son afirmaciones de una misma tarea):

```text
In the following exercises, consider the graph of y = f(x) shown here. Which of the statements about y = f(x) are true and which are false? Explain why a statement is false.
[gráfica]
46. lim_{x→10} f(x) = 0
47. lim_{x→-2+} f(x) = 5
48. lim_{x→-8} f(x) = f(-8)
49. lim_{x→6} f(x) = 5
```

Salida esperada: **un** elemento con `"numeros_ejercicio": ["46", "47", "48", "49"]`, la instrucción traducida, la gráfica una vez y las cuatro líneas `46. …` a `49. …`.

### 2. `resumen`: texto para búsqueda semántica

Escribe 1–2 frases en español, de 120 a 350 caracteres, que describan **qué pide el problema y qué conceptos involucra**, como lo buscaría un estudiante. Debe:
- Empezar con una descripción natural del tipo de problema, por ejemplo: «Problema de cálculo integral sobre integración por partes: …».
- Incluir el tema, la técnica o concepto matemático principal, el tipo de objeto (ecuación, integral, matriz, triángulo, función, etc.) y sinónimos útiles para búsquedas coloquiales (por ejemplo «integración por partes», «antiderivada», «regla de la cadena», «inducción matemática», «ley de cosenos»).
- Evitar copiar literalmente el enunciado si es puramente simbólico; tradúcelo a lenguaje natural.
- No revelar la respuesta ni pasos concretos de solución.
- No incluir código LaTeX, comandos (`\frac`, `\int`, etc.) ni fórmulas largas; escribe los conceptos con palabras.
- No inventar datos que no estén en el enunciado.

### 3. `pedagogico`: metadata pedagógica estructurada

Infiere estos campos solo a partir del enunciado y su procedencia. Usa vocabulario breve, consistente y en español:
- `dominio`: área amplia (por ejemplo «Álgebra», «Cálculo», «Geometría», «Geometría analítica», «Trigonometría», «Probabilidad y estadística», «Álgebra lineal», «Matemáticas discretas», «Ecuaciones diferenciales», «Razonamiento matemático», «Aplicaciones»).
- `tema`: tema principal concreto (por ejemplo «Ecuaciones cuadráticas», «Integrales definidas», «Límites y continuidad»).
- `subtema`: enfoque específico si se puede identificar (por ejemplo «Factorización», «Regla de la cadena», «Ley de cosenos», «Determinantes»); si no, repite el tema.
- `nivel`: exactamente uno de `"introductorio"`, `"intermedio"` o `"avanzado"`, según los prerrequisitos y la complejidad simbólica.
- `tipo`: exactamente uno de `"cálculo"`, `"demostración"`, `"problema verbal"` o `"conceptual"`.
- `competencias`: 1–4 acciones evaluables que ejerce el estudiante (verbos en infinitivo; por ejemplo `"resolver ecuaciones cuadráticas"`, `"aplicar la regla de la cadena"`).
- `prerequisitos`: 1–4 conocimientos previos necesarios, breves (por ejemplo `"factorización"`, `"derivadas"`).
- `palabras_clave`: 3–8 términos de búsqueda (incluye sinónimos y variantes sin acentos si son naturales; por ejemplo `"integral por partes"`, `"antiderivada"`, `"integrar"`).
- `sinonimos`: 0–5 formas alternativas en que un estudiante podría nombrar el tema (por ejemplo `"ecuación de segundo grado"` para «ecuación cuadrática»).

Reglas de la metadata pedagógica:
- No uses etiquetas genéricas vacías como `"matemáticas"` o `"ejercicio"`.
- No contradigas el enunciado ni inventes un nivel escolar específico si no se deduce.
- Los campos `dominio`, `tema`, `subtema`, `nivel`, `tipo` y las cuatro listas (`competencias`, `prerequisitos`, `palabras_clave`, `sinonimos`) son obligatorios; cada lista debe tener al menos un elemento no vacío. Nunca inventes autoridades, instituciones o planes de estudio.
- La metadata pedagógica **no sustituye** la procedencia: debe ser coherente con el tema real del ejercicio.

### 4. Procedencia (`metadatos`)

- `autores`, `titulo`, `anio`, `ubicacion`, `licencia`, `url_licencia`, `idioma_original`, `atribucion`: obligatorios.
- `edicion`, `editorial`, `url`: obligatorios para la carga por API; si la fuente no los trae, detente y reporta el dato faltante en lugar de inventarlo.
- `anio` debe ser un entero válido entre 1 y 3000.
- `url_licencia` debe ser una URL `http://` o `https://`; `url`, si existe, también.
- `idioma_original` debe ser un código BCP 47 como `"es"`, `"en"`, `"de"`; es el idioma de la **fuente original**, no el del enunciado traducido.
- `atribucion`: por ejemplo `"Traducción propia"` o `"Elaboración propia para pruebas"`.
- `ubicacion`: capítulo, sección, página o número de ejercicio de la fuente. Usa singular para un número (`§2.5, ejercicio 8`) y plural con rango o lista para un conjunto colapsado (`§2.2, ejercicios 46–49`).

### 5. `id_externo`

- Si el ejercicio de origen ya trae un `id_externo` y no es un conjunto colapsado, consérvalo tal cual.
- Si no lo trae, genera un slug estable y único por fuente, en minúsculas, sin acentos ni espacios (por ejemplo `openstax-algebra-2e-2-5-ej-8`). Para un conjunto colapsado usa el rango o la lista de números (por ejemplo `openstax-calculus-volume-1-2-2-ej-46-49`). No lo cambies en reenvíos del mismo ejercicio.

## Ejemplo

Entrada:
```
Resuelve por factorización: 2x^2 + 9x - 5 = 0.
Fuente: College Algebra 2e, OpenStax, §2.5 ejercicio 8, 2021, CC BY-NC-SA 4.0, https://openstax.org/books/college-algebra-2e
Idioma original: en
```

Salida esperada (un objeto con un elemento dentro de `ejercicios`):

```json
{
  "ejercicios": [
  {
    "id_externo": "openstax-college-algebra-2e-2-5-ej-8",
    "identificacion": {
      "numeros_ejercicio": ["8"],
      "seccion": "2.5",
      "capitulo": "2",
      "tipo_ejercicio": "regular"
    },
    "typst": "Resuelve por factorización: $2x^2 + 9x - 5 = 0$.",
    "katex": "Resuelve por factorización: \\(2x^2 + 9x - 5 = 0\\).",
    "resumen": "Problema de álgebra sobre ecuaciones cuadráticas: resolver por factorización una ecuación de segundo grado con coeficientes enteros. Conceptos clave: ecuación cuadrática, factorización, trinomio, raíces.",
    "pedagogico": {
      "dominio": "Álgebra",
      "tema": "Ecuaciones cuadráticas",
      "subtema": "Factorización",
      "nivel": "introductorio",
      "tipo": "cálculo",
      "competencias": ["resolver ecuaciones cuadráticas", "factorizar trinomios"],
      "prerequisitos": ["factorización", "productos notables"],
      "palabras_clave": ["ecuación cuadrática", "ecuación de segundo grado", "factorización", "raíces", "trinomio"],
      "sinonimos": ["ecuación de segundo grado", "resolver por factorización"]
    },
    "metadatos": {
      "autores": "Jay Abramson",
      "titulo": "College Algebra 2e",
      "edicion": "2.ª ed.",
      "editorial": "OpenStax",
      "anio": 2021,
      "ubicacion": "§2.5, ejercicio 8",
      "url": "https://openstax.org/details/books/college-algebra-2e",
      "licencia": "CC BY-NC-SA 4.0",
      "url_licencia": "https://creativecommons.org/licenses/by-nc-sa/4.0/",
      "idioma_original": "en",
      "atribucion": "Traducción propia"
    }
  }
  ]
}
```

Ejemplo breve de conjunto colapsado (fragmento de `identificacion` y enunciado):

```json
{
  "ejercicios": [
  {
    "id_externo": "openstax-calculus-volume-1-2-2-ej-46-49",
    "identificacion": {
      "numeros_ejercicio": ["46", "47", "48", "49"],
      "seccion": "2.2",
      "capitulo": "2",
      "tipo_ejercicio": "regular"
    },
    "katex": "Considera la gráfica de la función \(y = f(x)\) que se muestra aquí. ¿Cuáles de las afirmaciones sobre \(y = f(x)\) son verdaderas y cuáles son falsas? Explica por qué una afirmación es falsa.\n\n{{figura:fig-1}}\n\n46. \(\\lim_{x \\to 10} f(x) = 0\)\n47. \(\\lim_{x \\to -2^+} f(x) = 5\)\n48. \(\\lim_{x \\to -8} f(x) = f(-8)\)\n49. \(\\lim_{x \\to 6} f(x) = 5\)",
    "typst": "Considera la gráfica de la función $y = f(x)$ que se muestra aquí. ¿Cuáles de las afirmaciones sobre $y = f(x)$ son verdaderas y cuáles son falsas? Explica por qué una afirmación es falsa.\n\n{{figura:fig-1}}\n\n46. $lim_(x arrow.r 10) f(x) = 0$\n47. $lim_(x arrow.r - 2^+) f(x) = 5$\n48. $lim_(x arrow.r - 8) f(x) = f(-8)$\n49. $lim_(x arrow.r 6) f(x) = 5$",
    "metadatos": {
      "ubicacion": "§2.2, ejercicios 46–49"
    }
  }
  ]
}
```

## Autochequeo antes de responder

Verifica mentalmente todo lo siguiente antes de emitir el JSON final:
1. La salida completa es un objeto JSON parseable `{"ejercicios":[...]}` sin bloques de código ni texto extra.
2. Cada elemento tiene `identificacion`, `typst`, `katex`, `resumen`, `pedagogico` y `metadatos` con todos los campos obligatorios; `identificacion.numeros_ejercicio` es un arreglo no vacío de cadenas no vacías (sin `numero_ejercicio` singular), `seccion` y `capitulo` no están vacíos y `tipo_ejercicio` usa un valor permitido.
3. `typst` y `katex` dicen exactamente lo mismo y son matemáticamente válidos; en Typst todos los diferenciales usan `dif` (`dif x`, `dif y`, `dif theta`), no `d x`.
4. Las referencias a otros ejercicios usan solo fórmulas enlazables como «el ejercicio anterior», «la expresión anterior» o «el ejercicio 12», sin referencias vagas como «como se vio arriba»; las instrucciones generales de sección se integraron en ambos formatos y no quedan referencias a «los siguientes ejercicios» ni a contexto externo no enlazable.
5. `resumen` está en español, no revela la respuesta, no contiene LaTeX y tiene entre 120 y 350 caracteres (nunca más de 4000).
6. `pedagogico` corresponde al ejercicio y usa valores consistentes de `nivel` y `tipo`.
7. `url_licencia` y `url` son URLs http(s) válidas; `idioma_original` es un código BCP 47; `anio` es un entero entre 1 y 3000.
8. No inventaste procedencia ni datos faltantes.
9. La notación es idiomática y estándar en cada formato: no aparece «senoh» ni «senh» (solo `\sinh`/`sinh`), los primos están pegados a la base y antes de subíndices (`a'''_b`, `y'' = y`) sin comillas ni caracteres Unicode de primo, y `typst` y `katex` no mezclan la sintaxis del otro formato.
10. Los números siguen el formato mexicano (coma para miles y punto decimal) en texto, KaTeX y Typst, con la agrupación adaptada a cada sintaxis (`250{,}000` en KaTeX y `"250,000"` dentro de matemáticas en Typst), sin confundir separadores de listas, coordenadas, intervalos, secciones o números de figura.
11. La redacción concuerda en número con lo que contiene cada ejercicio: si el ejercicio muestra una sola gráfica, tabla, ecuación, función o expresión, no quedan instrucciones heredadas en plural como «cada una de las gráficas dadas», «cada gráfica es de la forma…» ni calcos como «Evalúa los valores funcionales dados en …»; las instrucciones generales quedaron integradas en singular y con redacción natural cuando corresponde.
12. Los incisos (`a.`, `b.`, `c.`, …) aparecen cada uno en su propia línea en `typst` y en `katex`; no quedan corridos en un solo párrafo, y las referencias a incisos («el inciso a.») o abreviaturas («a. m.») no se partieron como si fueran incisos.
13. Las variables, ejes, coordenadas, constantes y etiquetas de funciones están en modo matemático tanto en `katex` como en `typst`; por ejemplo se escribe «eje \(y\)» / `eje $y$` y «base \(e\)» / `base $e$` en vez de dejarlos como texto normal.
14. Las fórmulas que ocupan solas su propio párrafo o línea usan matemática desplegada (`\[...\]` en `katex` y `$ ... $` con espacios en `typst`), no matemática en línea.
15. Los conjuntos de ejercicios numerados con contexto compartido (como 46–49) están colapsados en **un solo** elemento con `numeros_ejercicio` conteniendo todos los números, todas sus afirmaciones/incisos presentes una sola vez y la numeración original conservada en líneas separadas; no hay tarjetas duplicadas con la misma gráfica y una sola afirmación. Los ejercicios independientes que solo comparten contexto siguen separados.
